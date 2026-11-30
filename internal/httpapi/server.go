// Package httpapi expose l'API REST /api/v1 avec net/http uniquement
// (ServeMux de Go 1.22+ avec motifs « MÉTHODE /chemin/{param} »).
//
// Organisation (un fichier = un propriétaire, voir PLAN.md § 7.2) :
//   - server.go, router.go, middleware.go, json.go, errors.go : socle (RETR0)
//   - routes_auth.go, routes_catalog.go, routes_cart.go, routes_orders.go : RETR0
//   - routes_admin*.go : kpajro
//
// router.go appelle une fonction register…Routes par fichier : ajouter une
// route ne demande jamais de modifier router.go.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store"
)

// Version de l'API, renvoyée par GET /api/v1/version.
const Version = "0.2.0"

// Pinger est implémenté par *sql.DB ; sert à /healthz.
type Pinger interface {
	PingContext(ctx context.Context) error
}

// Deps regroupe les dépendances des handlers. Un store nil signifie que les
// routes correspondantes ne sont pas encore branchées.
type Deps struct {
	DB       Pinger
	Users    store.Users
	Products store.Products
	Carts    store.Carts
	Orders   store.Orders
	// Stores d'administration (kpajro).
	AdminProducts store.AdminProducts
	AdminUsers    store.AdminUsers
	AdminStats    store.AdminStats
	Tokens        *security.TokenSigner
	Logger        *slog.Logger
	// Env vaut "dev", "docker", "prod"… Hors "prod", les codes envoyés par
	// email (simulé) sont aussi renvoyés dans la réponse pour la démo.
	Env string
	// Now permet de figer l'heure dans les tests.
	Now func() time.Time
}

// Server porte les dépendances partagées par tous les handlers.
type Server struct {
	Deps
}

// New construit le handler HTTP complet : routes + middlewares globaux.
func New(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &Server{Deps: d}
	mux := http.NewServeMux()
	s.routes(mux)
	return s.recoverPanics(s.logRequests(mux))
}

// demoMode indique si les codes « envoyés par email » sont renvoyés au client.
func (s *Server) demoMode() bool { return s.Env != "prod" }
