package domain

import (
	"net/mail"
	"strings"
	"time"
)

// Role d'un utilisateur.
type Role string

const (
	RoleClient Role = "client"
	RoleAdmin  Role = "admin"
)

// Valid indique si le rôle fait partie des rôles connus.
func (r Role) Valid() bool { return r == RoleClient || r == RoleAdmin }

// User est la vue publique d'un compte : elle ne contient jamais le hash du
// mot de passe ni les codes de confirmation/réinitialisation.
type User struct {
	ID          int64     `json:"id"`
	Email       string    `json:"email"`
	Role        Role      `json:"role"`
	IsConfirmed bool      `json:"is_confirmed"`
	CreatedAt   time.Time `json:"created_at"`
}

// IsAdmin indique si l'utilisateur a le rôle administrateur.
func (u User) IsAdmin() bool { return u.Role == RoleAdmin }

// MinPasswordLength est la longueur minimale d'un mot de passe.
const MinPasswordLength = 8

// NormalizeEmail met un email en minuscules et retire les espaces.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// ValidateEmail vérifie le format d'un email (déjà normalisé).
func ValidateEmail(email string) error {
	if email == "" {
		return Invalid("email", "obligatoire")
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || !strings.Contains(email, ".") {
		return Invalid("email", "format invalide")
	}
	return nil
}

// ValidatePassword vérifie la robustesse minimale d'un mot de passe.
func ValidatePassword(password string) error {
	if len([]rune(password)) < MinPasswordLength {
		return Invalid("password", "8 caractères minimum")
	}
	// bcrypt ignore silencieusement tout ce qui dépasse 72 octets.
	if len(password) > 72 {
		return Invalid("password", "72 octets maximum")
	}
	return nil
}
