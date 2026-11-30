package httpapi

import (
	"net/http"
	"strconv"

	"github.com/pajro/pgo/internal/domain"
)

// registerAdminRoutes enregistre les routes /api/v1/admin/* (F6, F7, F8).
// Propriétaire : kpajro. Toutes les routes passent par s.requireAdmin
// (401 sans jeton, 403 pour un compte client).
func (s *Server) registerAdminRoutes(mux *http.ServeMux) {
	s.registerAdminProductRoutes(mux) // routes_admin_products.go — F8
	s.registerAdminUserRoutes(mux)    // routes_admin_users.go    — F7
	s.registerAdminOrderRoutes(mux)   // routes_admin_orders.go   — F6 + tableau de bord
}

// pathID lit un identifiant numérique dans le chemin.
func pathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.Invalid(name, "identifiant numérique attendu")
	}
	return id, nil
}
