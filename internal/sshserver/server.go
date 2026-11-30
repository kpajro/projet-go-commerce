// Package sshserver expose les applications TUI (client et admin) par SSH.
//
// Fonctionnement :
//   - authentification par mot de passe : l'identifiant SSH est l'email du
//     compte, vérifié via POST /api/v1/auth/login (le serveur SSH ne touche
//     jamais la base, il passe par l'API comme les TUI) ;
//   - l'application lancée dépend du rôle : admin → TUI admin, client → TUI
//     client. Un admin peut demander la TUI client avec la commande « client »
//     (ssh -t … client, ou pgo-ssh --mode client) ;
//   - la TUI tourne dans le processus du serveur (bubbletea) avec le canal
//     SSH comme entrée/sortie ; la taille du terminal suit les « window-change ».
package sshserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/crypto/ssh"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/tui/admin"
	"github.com/pajro/pgo/internal/tui/client"
)

// Config paramètre le serveur SSH.
type Config struct {
	Addr        string // ex. ":2222"
	HostKeyPath string // clé d'hôte ed25519, générée si absente
	APIURL      string // adresse de l'API (PGO_API_URL)
	Logger      *slog.Logger
}

// Server est un serveur SSH qui sert les TUI.
type Server struct {
	cfg  Config
	ssh  *ssh.ServerConfig
	log  *slog.Logger
	wg   sync.WaitGroup
	auth func(ctx context.Context, email, password string) (apiclient.LoginResult, error)
}

const authTimeout = 10 * time.Second

// New prépare le serveur (charge ou génère la clé d'hôte).
func New(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	signer, err := loadOrCreateHostKey(cfg.HostKeyPath)
	if err != nil {
		return nil, err
	}
	s := &Server{cfg: cfg, log: cfg.Logger}
	s.auth = func(ctx context.Context, email, password string) (apiclient.LoginResult, error) {
		return apiclient.New(cfg.APIURL).Login(ctx, email, password)
	}
	s.ssh = &ssh.ServerConfig{
		PasswordCallback: s.authenticate,
		MaxAuthTries:     3,
		ServerVersion:    "SSH-2.0-pgo",
	}
	s.ssh.AddHostKey(signer)
	return s, nil
}

// Extensions transmises de l'authentification à la session.
const (
	extToken = "pgo-token"
	extUser  = "pgo-user"
)

// authenticate vérifie email + mot de passe auprès de l'API.
func (s *Server) authenticate(meta ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
	ctx, cancel := context.WithTimeout(context.Background(), authTimeout)
	defer cancel()
	email := domain.NormalizeEmail(meta.User())
	res, err := s.auth(ctx, email, string(password))
	if err != nil {
		s.log.Warn("ssh : authentification refusée", "email", email, "adresse", meta.RemoteAddr().String(), "raison", err)
		return nil, errors.New("authentification refusée")
	}
	user, err := json.Marshal(res.User)
	if err != nil {
		return nil, err
	}
	return &ssh.Permissions{Extensions: map[string]string{extToken: res.Token, extUser: string(user)}}, nil
}

// ListenAndServe accepte les connexions jusqu'à l'annulation de ctx.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("sshserver: écoute sur %s impossible: %w", s.cfg.Addr, err)
	}
	return s.Serve(ctx, ln)
}

// Serve accepte les connexions sur ln jusqu'à l'annulation de ctx.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()
	s.log.Info("serveur SSH démarré", "adresse", ln.Addr().String())
	for {
		nc, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				s.wg.Wait()
				return nil
			}
			return fmt.Errorf("sshserver: accept: %w", err)
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.handleConn(ctx, nc)
		}()
	}
}

func (s *Server) handleConn(ctx context.Context, nc net.Conn) {
	_ = nc.SetDeadline(time.Now().Add(30 * time.Second)) // le temps de s'authentifier
	conn, chans, reqs, err := ssh.NewServerConn(nc, s.ssh)
	if err != nil {
		_ = nc.Close()
		return
	}
	_ = nc.SetDeadline(time.Time{})
	defer conn.Close()

	var user domain.User
	if err := json.Unmarshal([]byte(conn.Permissions.Extensions[extUser]), &user); err != nil {
		return
	}
	token := conn.Permissions.Extensions[extToken]
	s.log.Info("ssh : connexion", "email", user.Email, "rôle", user.Role, "adresse", conn.RemoteAddr().String())

	go ssh.DiscardRequests(reqs)
	for newCh := range chans {
		if newCh.ChannelType() != "session" {
			_ = newCh.Reject(ssh.UnknownChannelType, "seules les sessions sont acceptées")
			continue
		}
		ch, chReqs, err := newCh.Accept()
		if err != nil {
			continue
		}
		go s.handleSession(ctx, ch, chReqs, user, token)
	}
}

// ptyRequest est la charge utile d'une requête « pty-req » (RFC 4254 §6.2).
type ptyRequest struct {
	Term          string
	Cols, Rows    uint32
	Width, Height uint32
	Modes         string
}

// windowChange est la charge utile d'une requête « window-change » (RFC 4254 §6.7).
type windowChange struct {
	Cols, Rows    uint32
	Width, Height uint32
}

func (s *Server) handleSession(ctx context.Context, ch ssh.Channel, reqs <-chan *ssh.Request, user domain.User, token string) {
	defer ch.Close()
	var (
		pty     *ptyRequest
		prog    *tea.Program
		done    = make(chan struct{})
		started bool
	)

	start := func(mode string) error {
		if pty == nil {
			return errors.New("un terminal est nécessaire : utilisez « ssh -t » ou pgo-ssh")
		}
		model, err := s.appFor(user, token, mode)
		if err != nil {
			return err
		}
		prog = tea.NewProgram(model,
			tea.WithInput(ch),
			tea.WithOutput(newCRLFWriter(ch)),
			tea.WithAltScreen(),
			tea.WithoutSignalHandler(),
			tea.WithEnvironment([]string{"TERM=" + pty.Term}),
		)
		size := tea.WindowSizeMsg{Width: int(pty.Cols), Height: int(pty.Rows)}
		go func() { prog.Send(size) }()
		go func() {
			defer close(done)
			_, err := prog.Run()
			status := uint32(0)
			if err != nil && !errors.Is(err, tea.ErrProgramKilled) {
				s.log.Error("ssh : la TUI s'est arrêtée", "email", user.Email, "erreur", err)
				status = 1
			}
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			_ = ch.Close()
		}()
		return nil
	}

	for {
		select {
		case <-ctx.Done():
			if prog != nil {
				prog.Kill()
			}
			return
		case <-done:
			return
		case req, ok := <-reqs:
			if !ok { // le client a fermé le canal
				if prog != nil {
					prog.Kill()
				}
				return
			}
			switch req.Type {
			case "pty-req":
				var p ptyRequest
				if err := ssh.Unmarshal(req.Payload, &p); err != nil {
					_ = req.Reply(false, nil)
					continue
				}
				pty = &p
				_ = req.Reply(true, nil)
			case "window-change":
				var wc windowChange
				if err := ssh.Unmarshal(req.Payload, &wc); err == nil && prog != nil {
					go prog.Send(tea.WindowSizeMsg{Width: int(wc.Cols), Height: int(wc.Rows)})
				}
			case "shell", "exec":
				mode := ""
				if req.Type == "exec" {
					var cmd struct{ Command string }
					_ = ssh.Unmarshal(req.Payload, &cmd)
					mode = strings.TrimSpace(cmd.Command)
				}
				if started {
					_ = req.Reply(false, nil)
					continue
				}
				if err := start(mode); err != nil {
					// On accepte la requête avant d'écrire l'erreur : si on la
					// refusait, le client SSH abandonnerait la session sans
					// afficher la raison (« accès refusé… », « terminal requis »).
					_ = req.Reply(true, nil)
					_, _ = io.WriteString(ch.Stderr(), err.Error()+"\r\n")
					_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{1}))
					return
				}
				started = true
				_ = req.Reply(true, nil)
			default:
				// env, x11-req, agent… : non pris en charge.
				if req.WantReply {
					_ = req.Reply(req.Type == "env", nil)
				}
			}
		}
	}
}

// appFor choisit l'application selon le rôle et la commande demandée.
func (s *Server) appFor(user domain.User, token, mode string) (tea.Model, error) {
	switch mode {
	case "":
		if user.IsAdmin() {
			return admin.NewLoggedIn(s.cfg.APIURL, token, user), nil
		}
		return client.NewLoggedIn(s.cfg.APIURL, token, user), nil
	case "client":
		return client.NewLoggedIn(s.cfg.APIURL, token, user), nil
	case "admin":
		if !user.IsAdmin() {
			return nil, errors.New("accès refusé : l'application admin est réservée aux administrateurs")
		}
		return admin.NewLoggedIn(s.cfg.APIURL, token, user), nil
	}
	return nil, fmt.Errorf("commande inconnue %q (attendu : client ou admin)", mode)
}

// crlfWriter traduit « \n » en « \r\n » : sans pseudo-terminal côté serveur,
// personne d'autre ne fait cette conversion pour le terminal du client.
type crlfWriter struct {
	w    io.Writer
	last byte
}

func newCRLFWriter(w io.Writer) *crlfWriter { return &crlfWriter{w: w} }

func (c *crlfWriter) Write(p []byte) (int, error) {
	out := make([]byte, 0, len(p)+len(p)/8)
	prev := c.last
	for _, b := range p {
		if b == '\n' && prev != '\r' {
			out = append(out, '\r')
		}
		out = append(out, b)
		prev = b
	}
	if len(p) > 0 {
		c.last = p[len(p)-1]
	}
	if _, err := c.w.Write(out); err != nil {
		return 0, err
	}
	return len(p), nil
}
