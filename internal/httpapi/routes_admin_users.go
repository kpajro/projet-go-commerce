package httpapi

import (
	"errors"
	"net/http"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
)

// registerAdminUserRoutes : gestion des comptes (F7).
func (s *Server) registerAdminUserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/users", s.requireAdmin(s.handleAdminListUsers))
	mux.HandleFunc("POST /api/v1/admin/users", s.requireAdmin(s.handleAdminCreateUser))
	mux.HandleFunc("PATCH /api/v1/admin/users/{id}", s.requireAdmin(s.handleAdminUpdateUser))
	mux.HandleFunc("DELETE /api/v1/admin/users/{id}", s.requireAdmin(s.handleAdminDeleteUser))
	mux.HandleFunc("POST /api/v1/admin/users/{id}/confirm", s.requireAdmin(s.handleAdminConfirmUser))
}

// writeAdminUserError traite les erreurs propres à la gestion des comptes.
func (s *Server) writeAdminUserError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrUserHasOrders):
		writeError(w, http.StatusConflict, "USER_HAS_ORDERS", err.Error())
	case errors.Is(err, domain.ErrSelfAction):
		writeError(w, http.StatusUnprocessableEntity, "SELF_ACTION", err.Error())
	default:
		s.writeDomainError(w, r, err)
	}
}

// GET /api/v1/admin/users
func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.AdminUsers.ListUsers(r.Context())
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// POST /api/v1/admin/users {email, password, role, is_confirmed} → 201
func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string      `json:"email"`
		Password    string      `json:"password"`
		Role        domain.Role `json:"role"`
		IsConfirmed bool        `json:"is_confirmed"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)
	if in.Role == "" {
		in.Role = domain.RoleClient
	}
	for _, err := range []error{domain.ValidateEmail(email), domain.ValidatePassword(in.Password), validateRole(in.Role)} {
		if err != nil {
			s.writeDomainError(w, r, err)
			return
		}
	}
	hash, err := security.HashPassword(in.Password)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	u, err := s.AdminUsers.AdminCreateUser(r.Context(), email, hash, in.Role, in.IsConfirmed)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	s.Logger.Info("compte créé par un admin", "admin", currentUser(r).Email, "compte", u.Email, "rôle", u.Role)
	writeJSON(w, http.StatusCreated, u)
}

func validateRole(r domain.Role) error {
	if !r.Valid() {
		return domain.Invalid("role", "client ou admin")
	}
	return nil
}

// PATCH /api/v1/admin/users/{id} {email?, role?}
func (s *Server) handleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	var in struct {
		Email *string      `json:"email"`
		Role  *domain.Role `json:"role"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if in.Email != nil {
		e := domain.NormalizeEmail(*in.Email)
		if err := domain.ValidateEmail(e); err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		in.Email = &e
	}
	if in.Role != nil {
		if err := validateRole(*in.Role); err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		// Un admin ne peut pas retirer son propre rôle (il se bloquerait dehors).
		if id == currentUser(r).ID && *in.Role != domain.RoleAdmin {
			s.writeAdminUserError(w, r, domain.ErrSelfAction)
			return
		}
	}
	u, err := s.AdminUsers.UpdateUser(r.Context(), id, in.Email, in.Role)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

// DELETE /api/v1/admin/users/{id} → 204 ; 409 si le compte a des commandes.
func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if id == currentUser(r).ID {
		s.writeAdminUserError(w, r, domain.ErrSelfAction)
		return
	}
	if err := s.AdminUsers.DeleteUser(r.Context(), id); err != nil {
		s.writeAdminUserError(w, r, err)
		return
	}
	s.Logger.Info("compte supprimé", "admin", currentUser(r).Email, "id", id)
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/v1/admin/users/{id}/confirm — confirmation sans code.
func (s *Server) handleAdminConfirmUser(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	u, err := s.AdminUsers.ForceConfirmUser(r.Context(), id)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}
