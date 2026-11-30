package sshserver

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
)

// loadOrCreateHostKey charge la clé d'hôte, ou en génère une (ed25519) au
// premier démarrage. La clé doit rester stable : sinon les clients verraient
// un avertissement « la clé de l'hôte a changé ».
func loadOrCreateHostKey(path string) (ssh.Signer, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			return nil, fmt.Errorf("sshserver: clé d'hôte %s illisible: %w", path, err)
		}
		return signer, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("sshserver: lecture de la clé d'hôte: %w", err)
	}

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("sshserver: génération de la clé d'hôte: %w", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "pgo host key")
	if err != nil {
		return nil, fmt.Errorf("sshserver: encodage de la clé d'hôte: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("sshserver: création du dossier de la clé: %w", err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		return nil, fmt.Errorf("sshserver: écriture de la clé d'hôte: %w", err)
	}
	return ssh.NewSignerFromKey(priv)
}
