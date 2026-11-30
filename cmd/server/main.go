package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pajro/pgo/internal/config"
	"github.com/pajro/pgo/internal/httpapi"
	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store/postgres"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	if err := run(); err != nil {
		logger.Error("arrêt du serveur", "erreur", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	if err := postgres.Ping(ctx, db); err != nil {
		return err
	}
	if err := postgres.Migrate(ctx, db); err != nil {
		return err
	}
	slog.Info("base de données prête", "env", cfg.Env)

	tokens, err := security.NewTokenSigner(cfg.TokenSecret, cfg.TokenTTL)
	if err != nil {
		return err
	}
	if cfg.Env == "prod" && cfg.TokenSecret == config.DefaultTokenSecret {
		return errors.New("PGO_TOKEN_SECRET doit être défini en production")
	}

	st := postgres.NewStore(db)
	handler := httpapi.New(httpapi.Deps{
		DB:       db,
		Users:    st,
		Products: st,
		Carts:    st,
		Orders:   st,

		AdminProducts: st,
		AdminUsers:    st,
		AdminStats:    st,
		Tokens:        tokens,
		Logger:        slog.Default(),
		Env:           cfg.Env,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		slog.Info("arrêt demandé")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("arrêt non propre", "erreur", err)
		}
	}()

	slog.Info("serveur démarré", "adresse", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
