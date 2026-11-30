package apiclient

import (
	"context"
	"net/http"
	"time"

	"github.com/pajro/pgo/internal/domain"
)

// Notice est la réponse des actions sans ressource. DemoCode contient le
// code « envoyé par email » quand le serveur tourne en mode démo.
type Notice struct {
	Message  string `json:"message"`
	DemoCode string `json:"demo_code,omitempty"`
}

// RegisterResult est la réponse de l'inscription.
type RegisterResult struct {
	User domain.User `json:"user"`
	Notice
}

// Register crée un compte (non confirmé).
func (c *Client) Register(ctx context.Context, email, password string) (RegisterResult, error) {
	var out RegisterResult
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/register", nil,
		map[string]string{"email": email, "password": password}, &out)
	return out, err
}

// Confirm valide un compte avec le code reçu.
func (c *Client) Confirm(ctx context.Context, email, code string) (Notice, error) {
	var out Notice
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/confirm", nil,
		map[string]string{"email": email, "code": code}, &out)
	return out, err
}

// LoginResult est la réponse de la connexion.
type LoginResult struct {
	Token     string      `json:"token"`
	ExpiresAt time.Time   `json:"expires_at"`
	User      domain.User `json:"user"`
}

// Login ouvre une session ; en cas de succès le jeton est mémorisé par le client.
func (c *Client) Login(ctx context.Context, email, password string) (LoginResult, error) {
	var out LoginResult
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/login", nil,
		map[string]string{"email": email, "password": password}, &out)
	if err == nil {
		c.SetToken(out.Token)
	}
	return out, err
}

// ForgotPassword demande un code de réinitialisation.
func (c *Client) ForgotPassword(ctx context.Context, email string) (Notice, error) {
	var out Notice
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/password/forgot", nil,
		map[string]string{"email": email}, &out)
	return out, err
}

// ResetPassword change le mot de passe avec le code reçu.
func (c *Client) ResetPassword(ctx context.Context, email, code, newPassword string) (Notice, error) {
	var out Notice
	err := c.do(ctx, http.MethodPost, "/api/v1/auth/password/reset", nil,
		map[string]string{"email": email, "code": code, "new_password": newPassword}, &out)
	return out, err
}

// Me renvoie l'utilisateur connecté.
func (c *Client) Me(ctx context.Context) (domain.User, error) {
	var out domain.User
	err := c.do(ctx, http.MethodGet, "/api/v1/me", nil, nil, &out)
	return out, err
}
