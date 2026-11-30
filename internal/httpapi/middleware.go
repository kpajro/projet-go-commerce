package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pajro/pgo/internal/domain"
)

// statusRecorder mémorise le code HTTP renvoyé, pour les logs.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// logRequests journalise chaque requête : méthode, chemin, statut, durée.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.Logger.Info("requête",
			"méthode", r.Method,
			"chemin", r.URL.Path,
			"statut", rec.status,
			"durée", time.Since(start).Round(time.Microsecond),
		)
	})
}

// recoverPanics transforme une panique dans un handler en 500 JSON au lieu
// de couper la connexion.
func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				s.Logger.Error("panique dans un handler", "chemin", r.URL.Path, "valeur", v)
				writeError(w, http.StatusInternalServerError, "INTERNAL", "erreur interne du serveur")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

type ctxKeyUser struct{}

// currentUser renvoie l'utilisateur authentifié (après requireAuth).
func currentUser(r *http.Request) domain.User {
	u, _ := r.Context().Value(ctxKeyUser{}).(domain.User)
	return u
}

// requireAuth vérifie le jeton « Authorization: Bearer <jeton> », recharge
// l'utilisateur en base (un compte supprimé perd immédiatement l'accès) et
// le place dans le contexte de la requête.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || strings.TrimSpace(raw) == "" {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "jeton manquant : connectez-vous")
			return
		}
		claims, err := s.Tokens.Verify(strings.TrimSpace(raw))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "session invalide ou expirée : reconnectez-vous")
			return
		}
		user, err := s.Users.UserByID(r.Context(), claims.UserID)
		if errors.Is(err, domain.ErrNotFound) {
			writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "compte introuvable : reconnectez-vous")
			return
		}
		if err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeyUser{}, user)
		next(w, r.WithContext(ctx))
	}
}

// requireAdmin enchaîne requireAuth puis exige le rôle admin (403 sinon).
func (s *Server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return s.requireAuth(func(w http.ResponseWriter, r *http.Request) {
		if !currentUser(r).IsAdmin() {
			writeError(w, http.StatusForbidden, "FORBIDDEN", "accès réservé aux administrateurs")
			return
		}
		next(w, r)
	})
}
