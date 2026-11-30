package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
)

// resetCodeTTL est la durée de validité d'un code de réinitialisation.
const resetCodeTTL = 15 * time.Minute

// registerAuthRoutes enregistre les routes d'authentification (F1).
func (s *Server) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /api/v1/auth/confirm", s.handleConfirm)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/password/forgot", s.handleForgotPassword)
	mux.HandleFunc("POST /api/v1/auth/password/reset", s.handleResetPassword)
	mux.HandleFunc("GET /api/v1/me", s.requireAuth(s.handleMe))
}

type credentialsRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// messageResponse est la réponse des actions sans ressource à renvoyer.
// DemoCode n'est rempli qu'en dehors de la production : l'envoi d'email
// est simulé, le code est journalisé et renvoyé pour la démonstration.
type messageResponse struct {
	Message  string `json:"message"`
	DemoCode string `json:"demo_code,omitempty"`
}

// sendCode simule l'envoi d'un email contenant un code.
func (s *Server) sendCode(kind, email, code string) string {
	s.Logger.Info("[EMAIL SIMULÉ] envoi d'un code", "type", kind, "destinataire", email, "code", code)
	if s.demoMode() {
		return code
	}
	return ""
}

// POST /api/v1/auth/register {email, password} → 201
func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var in credentialsRequest
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)
	if err := domain.ValidateEmail(email); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		s.writeDomainError(w, r, err)
		return
	}

	hash, err := security.HashPassword(in.Password)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	code, err := security.NewCode()
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	user, err := s.Users.CreateUser(r.Context(), email, hash, domain.RoleClient, security.HashCode(email, code))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, struct {
		User domain.User `json:"user"`
		messageResponse
	}{user, messageResponse{
		Message:  "Compte créé. Un code de confirmation a été envoyé à " + email + ".",
		DemoCode: s.sendCode("confirmation", email, code),
	}})
}

// POST /api/v1/auth/confirm {email, code} → 200
func (s *Server) handleConfirm(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)
	code := strings.TrimSpace(in.Code)
	if email == "" || code == "" {
		s.writeDomainError(w, r, domain.Invalid("", "email et code obligatoires"))
		return
	}
	if err := s.Users.ConfirmUser(r.Context(), email, security.HashCode(email, code)); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, messageResponse{Message: "Compte confirmé : vous pouvez vous connecter."})
}

type loginResponse struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      domain.User `json:"user"`
}

// POST /api/v1/auth/login {email, password} → 200 {token, expires_at, user}
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in credentialsRequest
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)

	creds, err := s.Users.UserByEmail(r.Context(), email)
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		s.writeDomainError(w, r, err)
		return
	}
	// Même coût bcrypt que l'email existe ou non : pas d'énumération par le temps de réponse.
	if !security.CheckPasswordOrDummy(creds.PasswordHash, in.Password) {
		s.writeDomainError(w, r, domain.ErrInvalidCredentials)
		return
	}
	if !creds.User.IsConfirmed {
		s.writeDomainError(w, r, domain.ErrNotConfirmed)
		return
	}

	token, exp, err := s.Tokens.Sign(creds.User.ID, string(creds.User.Role))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{Token: token, ExpiresAt: exp, User: creds.User})
}

// POST /api/v1/auth/password/forgot {email} → toujours 200, que l'email
// existe ou non, pour ne pas révéler quels comptes sont inscrits.
func (s *Server) handleForgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)
	if err := domain.ValidateEmail(email); err != nil {
		s.writeDomainError(w, r, err)
		return
	}

	resp := messageResponse{Message: "Si un compte existe pour " + email + ", un code de réinitialisation vient d'être envoyé."}
	code, err := security.NewCode()
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	err = s.Users.SetResetCode(r.Context(), email, security.HashCode(email, code), s.Now().Add(resetCodeTTL))
	switch {
	case err == nil:
		resp.DemoCode = s.sendCode("réinitialisation", email, code)
	case errors.Is(err, domain.ErrNotFound):
		// Compte inconnu : même réponse, aucun code envoyé.
	default:
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

// POST /api/v1/auth/password/reset {email, code, new_password} → 200
func (s *Server) handleResetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email       string `json:"email"`
		Code        string `json:"code"`
		NewPassword string `json:"new_password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	email := domain.NormalizeEmail(in.Email)
	code := strings.TrimSpace(in.Code)
	if email == "" || code == "" {
		s.writeDomainError(w, r, domain.Invalid("", "email et code obligatoires"))
		return
	}
	if err := domain.ValidatePassword(in.NewPassword); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	hash, err := security.HashPassword(in.NewPassword)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if err := s.Users.ResetPassword(r.Context(), email, security.HashCode(email, code), hash, s.Now()); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, messageResponse{Message: "Mot de passe modifié : vous pouvez vous connecter."})
}

// GET /api/v1/me → l'utilisateur connecté.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r))
}
