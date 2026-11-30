// Commande sshcli (pgo-ssh) : client SSH pour piloter les applications à distance.
//
//	go run ./cmd/sshcli connect --host localhost --port 2222 --user client@pgo.local
//	go run ./cmd/sshcli connect --user admin@pgo.local --mode client
//
// --mode vaut client ou admin ; sans --mode, le serveur choisit selon le rôle.
// La clé de l'hôte est vérifiée (fichier ~/.pgo/known_hosts) : à la première
// connexion, son empreinte est affichée et doit être acceptée.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pgo-ssh :", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "connect" {
		args = args[1:]
	}
	fs := flag.NewFlagSet("pgo-ssh connect", flag.ContinueOnError)
	host := fs.String("host", "localhost", "adresse du serveur SSH")
	port := fs.Int("port", 2222, "port du serveur SSH")
	user := fs.String("user", "", "email du compte")
	mode := fs.String("mode", "", "application à lancer : client ou admin (défaut : selon le rôle)")
	known := fs.String("known-hosts", defaultKnownHosts(), "fichier des clés d'hôte connues")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *mode != "" && *mode != "client" && *mode != "admin" {
		return fmt.Errorf("--mode doit valoir client ou admin")
	}

	stdin, stdout := os.Stdin.Fd(), os.Stdout.Fd()
	if !term.IsTerminal(stdin) || !term.IsTerminal(stdout) {
		return errors.New("pgo-ssh doit être lancé dans un terminal interactif")
	}

	reader := bufio.NewReader(os.Stdin)
	if *user == "" {
		fmt.Print("Email : ")
		line, _ := reader.ReadString('\n')
		*user = strings.TrimSpace(line)
	}
	fmt.Print("Mot de passe : ")
	pw, err := term.ReadPassword(stdin)
	fmt.Println()
	if err != nil {
		return fmt.Errorf("lecture du mot de passe: %w", err)
	}

	addr := net.JoinHostPort(*host, strconv.Itoa(*port))
	hostKeyCallback, err := trustOnFirstUse(*known, reader)
	if err != nil {
		return err
	}
	client, err := ssh.Dial("tcp", addr, &ssh.ClientConfig{
		User:            *user,
		Auth:            []ssh.AuthMethod{ssh.Password(string(pw))},
		HostKeyCallback: hostKeyCallback,
		Timeout:         10 * time.Second,
	})
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return errors.New("email ou mot de passe incorrect (ou compte non confirmé)")
		}
		return fmt.Errorf("connexion à %s impossible: %w", addr, err)
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("ouverture de session: %w", err)
	}
	defer session.Close()

	w, h, err := term.GetSize(stdout)
	if err != nil {
		w, h = 80, 24
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 14400, ssh.TTY_OP_OSPEED: 14400}
	if err := session.RequestPty("xterm-256color", h, w, modes); err != nil {
		return fmt.Errorf("demande de terminal: %w", err)
	}

	restoreVT := enableVirtualTerminal()
	defer restoreVT()
	state, err := term.MakeRaw(stdin)
	if err != nil {
		return fmt.Errorf("passage du terminal en mode brut: %w", err)
	}
	defer func() { _ = term.Restore(stdin, state) }()

	session.Stdin, session.Stdout, session.Stderr = os.Stdin, os.Stdout, os.Stderr
	if *mode != "" {
		err = session.Start(*mode)
	} else {
		err = session.Shell()
	}
	if err != nil {
		return fmt.Errorf("lancement de l'application: %w", err)
	}

	stop := make(chan struct{})
	defer close(stop)
	go followResize(session, stdout, w, h, stop)

	if err := session.Wait(); err != nil {
		var exitErr *ssh.ExitError
		if errors.As(err, &exitErr) {
			return fmt.Errorf("l'application s'est terminée avec le code %d", exitErr.ExitStatus())
		}
		var missing *ssh.ExitMissingError
		if !errors.As(err, &missing) {
			return err
		}
	}
	return nil
}

// followResize transmet les changements de taille du terminal. Windows n'a pas
// de signal SIGWINCH : on interroge la taille régulièrement, partout.
func followResize(session *ssh.Session, fd uintptr, w, h int, stop <-chan struct{}) {
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			nw, nh, err := term.GetSize(fd)
			if err == nil && (nw != w || nh != h) {
				w, h = nw, nh
				_ = session.WindowChange(h, w)
			}
		}
	}
}

func defaultKnownHosts() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ".pgo_known_hosts"
	}
	return filepath.Join(home, ".pgo", "known_hosts")
}

// trustOnFirstUse vérifie la clé de l'hôte avec le fichier known_hosts.
// Hôte inconnu : l'empreinte est affichée et l'utilisateur décide. Clé
// différente de celle enregistrée : connexion refusée (attaque possible).
func trustOnFirstUse(path string, reader *bufio.Reader) (ssh.HostKeyCallback, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		return nil, err
	}
	_ = f.Close()
	check, err := knownhosts.New(path)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s: %w", path, err)
	}

	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		err := check(hostname, remote, key)
		var keyErr *knownhosts.KeyError
		if err == nil || !errors.As(err, &keyErr) {
			return err
		}
		if len(keyErr.Want) > 0 {
			return fmt.Errorf("ATTENTION : la clé de %s a changé depuis la dernière connexion ; "+
				"connexion refusée (vérifiez le serveur, puis retirez sa ligne de %s si le changement est normal)", hostname, path)
		}
		fmt.Printf("Hôte inconnu : %s\nEmpreinte de sa clé : %s\nFaire confiance à cet hôte ? (oui/non) : ",
			hostname, ssh.FingerprintSHA256(key))
		answer, _ := reader.ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "oui" && a != "o" && a != "yes" && a != "y" {
			return errors.New("hôte non approuvé")
		}
		line := knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key)
		out, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = fmt.Fprintln(out, line)
		return err
	}, nil
}
