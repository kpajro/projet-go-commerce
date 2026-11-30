package httpapi

import (
	"context"
	"net/http"
	"time"
)

// routes enregistre toutes les routes. Ce fichier ne change plus après le
// socle : chaque domaine ajoute ses routes dans son propre routes_*.go.
func (s *Server) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/v1/version", s.handleVersion)

	s.registerAuthRoutes(mux)    // routes_auth.go    — F1
	s.registerCatalogRoutes(mux) // routes_catalog.go — F2
	s.registerCartRoutes(mux)    // routes_cart.go    — F3
	s.registerOrderRoutes(mux)   // routes_orders.go  — F4, F5
	s.registerAdminRoutes(mux)   // routes_admin.go   — F6, F7, F8 (kpajro)

	// Toute route inconnue renvoie une erreur JSON plutôt que le 404 texte par défaut.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "route inconnue : "+r.Method+" "+r.URL.Path)
	})
}

// handleHealth vérifie que le serveur et la base répondent.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if s.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := s.DB.PingContext(ctx); err != nil {
			s.Logger.Error("healthz: base injoignable", "erreur", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "database": "unreachable"})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"name": "pgo-api", "version": Version})
}
