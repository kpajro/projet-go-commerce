// Commande sshserver : sert les applications client et admin par SSH.
//
//	go run ./cmd/sshserver
//	ssh -t -p 2222 client@pgo.local@localhost   (ou : go run ./cmd/sshcli)
//
// Le serveur SSH est un binaire séparé du serveur HTTP : il ne touche pas à
// la base et passe par l'API (PGO_API_URL), comme les TUI locales.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/pajro/pgo/internal/config"
	"github.com/pajro/pgo/internal/sshserver"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()

	// La sortie du serveur n'est pas un terminal : on force un profil de
	// couleurs 256 couleurs et un fond sombre pour les terminaux distants,
	// sinon lipgloss désactiverait toutes les couleurs.
	lipgloss.SetColorProfile(termenv.ANSI256)
	lipgloss.SetHasDarkBackground(true)

	srv, err := sshserver.New(sshserver.Config{
		Addr:        cfg.SSHAddr,
		HostKeyPath: cfg.SSHHostKey,
		APIURL:      cfg.APIURL,
		Logger:      logger,
	})
	if err != nil {
		logger.Error("démarrage impossible", "erreur", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.ListenAndServe(ctx); err != nil {
		logger.Error("arrêt du serveur SSH", "erreur", err)
		os.Exit(1)
	}
}
