package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.Users = (*Store)(nil)

// Les codes de confirmation et de réinitialisation sont stockés sous forme
// d'empreinte SHA-256 (security.HashCode) : les paramètres « code » reçus
// ici sont déjà hachés par l'appelant.

const userColumns = `id, email, role, is_confirmed, created_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanUser(row rowScanner, extra ...any) (domain.User, error) {
	var u domain.User
	var role string
	dest := append([]any{&u.ID, &u.Email, &role, &u.IsConfirmed, &u.CreatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return domain.User{}, domain.ErrNotFound
		}
		return domain.User{}, fmt.Errorf("postgres: lecture utilisateur: %w", err)
	}
	u.Role = domain.Role(role)
	return u, nil
}

// CreateUser crée un compte non confirmé.
func (s *Store) CreateUser(ctx context.Context, email, passwordHash string, role domain.Role, confirmationCode string) (domain.User, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, role, confirmation_code)
		VALUES ($1, $2, $3, $4)
		RETURNING `+userColumns,
		email, passwordHash, string(role), confirmationCode)
	u, err := scanUser(row)
	if err != nil {
		if c, dup := isUniqueViolation(err); dup && strings.Contains(c, "email") {
			return domain.User{}, domain.ErrEmailTaken
		}
		return domain.User{}, err
	}
	return u, nil
}

// UserByEmail renvoie le compte et son hash de mot de passe.
func (s *Store) UserByEmail(ctx context.Context, email string) (store.UserCredentials, error) {
	var hash string
	row := s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+`, password_hash FROM users WHERE email = $1`, email)
	u, err := scanUser(row, &hash)
	if err != nil {
		return store.UserCredentials{}, err
	}
	return store.UserCredentials{User: u, PasswordHash: hash}, nil
}

// UserByID renvoie un compte par son identifiant.
func (s *Store) UserByID(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1`, id))
}

// ConfirmUser confirme le compte si le code correspond.
func (s *Store) ConfirmUser(ctx context.Context, email, code string) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET is_confirmed = TRUE, confirmation_code = NULL, updated_at = now()
		WHERE email = $1 AND confirmation_code = $2 AND NOT is_confirmed`,
		email, code)
	return expectOneRow(res, err, domain.ErrInvalidCode)
}

// SetResetCode enregistre un code de réinitialisation et son expiration.
func (s *Store) SetResetCode(ctx context.Context, email, code string, expiresAt time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users SET reset_code = $2, reset_expires_at = $3, updated_at = now()
		WHERE email = $1`,
		email, code, expiresAt)
	return expectOneRow(res, err, domain.ErrNotFound)
}

// ResetPassword remplace le mot de passe si le code est bon et non expiré.
// Le code est à usage unique : il est effacé dans la même requête.
func (s *Store) ResetPassword(ctx context.Context, email, code, passwordHash string, now time.Time) error {
	res, err := s.db.ExecContext(ctx, `
		UPDATE users
		SET password_hash = $3, reset_code = NULL, reset_expires_at = NULL, updated_at = now()
		WHERE email = $1 AND reset_code = $2 AND reset_expires_at > $4`,
		email, code, passwordHash, now)
	return expectOneRow(res, err, domain.ErrInvalidCode)
}

// expectOneRow renvoie notFound si l'UPDATE n'a touché aucune ligne.
func expectOneRow(res sql.Result, err error, notFound error) error {
	if err != nil {
		return fmt.Errorf("postgres: mise à jour impossible: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("postgres: mise à jour impossible: %w", err)
	}
	if n == 0 {
		return notFound
	}
	return nil
}
