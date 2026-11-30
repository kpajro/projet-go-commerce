package sshserver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/pajro/pgo/internal/apiclient"
	"github.com/pajro/pgo/internal/domain"
)

// startServer démarre un serveur SSH de test dont l'authentification
// accepte client@test.fr / admin@test.fr avec le mot de passe « secret ».
func startServer(t *testing.T) string {
	t.Helper()
	srv, err := New(Config{
		Addr:        "127.0.0.1:0",
		HostKeyPath: filepath.Join(t.TempDir(), "host_key"),
		APIURL:      "http://127.0.0.1:1", // injoignable : les TUI affichent une erreur, c'est suffisant
		Logger:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.auth = func(_ context.Context, email, password string) (apiclient.LoginResult, error) {
		if password != "secret" {
			return apiclient.LoginResult{}, errors.New("refusé")
		}
		role := domain.RoleClient
		if strings.HasPrefix(email, "admin") {
			role = domain.RoleAdmin
		}
		return apiclient.LoginResult{Token: "tok", User: domain.User{ID: 1, Email: email, Role: role, IsConfirmed: true}}, nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = srv.Serve(ctx, ln); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return ln.Addr().String()
}

func dial(t *testing.T, addr, user, password string) (*ssh.Client, error) {
	t.Helper()
	return ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            user,
		Auth:            []ssh.AuthMethod{ssh.Password(password)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // test uniquement
		Timeout:         5 * time.Second,
	})
}

// syncBuffer est un bytes.Buffer sûr en concurrence.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func waitFor(t *testing.T, buf *syncBuffer, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(buf.String(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%q introuvable dans la sortie :\n%q", want, buf.String())
}

func TestWrongPasswordRefused(t *testing.T) {
	addr := startServer(t)
	if _, err := dial(t, addr, "client@test.fr", "mauvais"); err == nil {
		t.Fatal("un mauvais mot de passe doit être refusé")
	}
}

func TestShellRequiresPty(t *testing.T) {
	addr := startServer(t)
	c, err := dial(t, addr, "client@test.fr", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sess, _ := c.NewSession()
	defer sess.Close()
	expectRefusal(t, sess, "", "terminal est nécessaire")
}

// expectRefusal lance command (shell si vide) et vérifie que la session se
// termine avec le code 1 et que le motif du refus est affiché au client.
func expectRefusal(t *testing.T, sess *ssh.Session, command, want string) {
	t.Helper()
	stderr := &syncBuffer{}
	sess.Stderr = stderr
	var err error
	if command == "" {
		err = sess.Shell()
	} else {
		err = sess.Start(command)
	}
	if err != nil {
		t.Fatalf("la requête doit être acceptée pour pouvoir afficher le motif : %v", err)
	}
	var exitErr *ssh.ExitError
	if err := sess.Wait(); !errors.As(err, &exitErr) || exitErr.ExitStatus() != 1 {
		t.Errorf("fin de session = %v, attendu le code de sortie 1", err)
	}
	if !strings.Contains(stderr.String(), want) {
		t.Errorf("message affiché = %q, attendu %q", stderr.String(), want)
	}
}

// runTUI ouvre une session avec terminal, attend want puis quitte par Ctrl+C.
func runTUI(t *testing.T, user, command, want string) {
	t.Helper()
	addr := startServer(t)
	c, err := dial(t, addr, user, "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sess, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	if err := sess.RequestPty("xterm-256color", 30, 100, ssh.TerminalModes{}); err != nil {
		t.Fatal(err)
	}
	out := &syncBuffer{}
	sess.Stdout = out
	stdin, _ := sess.StdinPipe()
	if command == "" {
		err = sess.Shell()
	} else {
		err = sess.Start(command)
	}
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, out, want)
	_ = sess.WindowChange(40, 120)
	_, _ = stdin.Write([]byte{0x03}) // Ctrl+C

	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("fin de session : %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("la TUI ne s'est pas arrêtée après Ctrl+C")
	}
}

func TestClientGetsClientTUI(t *testing.T) {
	runTUI(t, "client@test.fr", "", "Accueil")
}

func TestAdminGetsAdminTUI(t *testing.T) {
	runTUI(t, "admin@test.fr", "", "E-Go admin")
}

func TestAdminCanOpenClientTUI(t *testing.T) {
	runTUI(t, "admin@test.fr", "client", "Accueil")
}

func TestClientCannotOpenAdminTUI(t *testing.T) {
	addr := startServer(t)
	c, err := dial(t, addr, "client@test.fr", "secret")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	sess, _ := c.NewSession()
	defer sess.Close()
	_ = sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{})
	expectRefusal(t, sess, "admin", "réservée aux administrateurs")
}

func TestCRLFWriter(t *testing.T) {
	var buf bytes.Buffer
	w := newCRLFWriter(&buf)
	_, _ = w.Write([]byte("a\nb\r\nc\n"))
	_, _ = w.Write([]byte("\nd"))
	if got := buf.String(); got != "a\r\nb\r\nc\r\n\r\nd" {
		t.Errorf("crlf = %q", got)
	}
}
