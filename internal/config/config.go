package config

import (
	"os"
	"time"
)

type Config struct {
	// adresse d'ecoute du serveur
	HTTPAddr string
	// connection string de postgre
	DatabaseURL string
	// type d'environnement
	Env string
	// url API
	APIURL string
	// secret HMAC des jetons de session (au moins 16 caractères)
	TokenSecret string
	// durée de validité d'un jeton de session
	TokenTTL time.Duration
}

// DefaultTokenSecret n'est acceptable qu'en développement : le serveur refuse
// de démarrer avec ce secret quand PGO_ENV=prod.
const DefaultTokenSecret = "dev-secret-a-changer-en-production"

func Load() Config {
	return Config{
		HTTPAddr:    env("PGO_HTTP_ADDR", ":8080"),
		DatabaseURL: env("PGO_DATABASE_URL", "postgres://pgo:pgo@localhost:5433/pgo?sslmode=disable"),
		Env:         env("PGO_ENV", "dev"),
		APIURL:      env("PGO_API_URL", "http://localhost:8080"),
		TokenSecret: env("PGO_TOKEN_SECRET", DefaultTokenSecret),
		TokenTTL:    duration("PGO_TOKEN_TTL", 24*time.Hour),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func duration(key string, def time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return def
}
