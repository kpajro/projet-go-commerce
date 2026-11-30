package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.AdminUsers = (*Store)(nil)

// ListUsers liste tous les comptes, du plus récent au plus ancien.
func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, fmt.Errorf("postgres: liste des utilisateurs: %w", err)
	}
	defer rows.Close()
	users := []domain.User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

// AdminCreateUser crée un compte avec le rôle et la confirmation choisis.
func (s *Store) AdminCreateUser(ctx context.Context, email, passwordHash string, role domain.Role, confirmed bool) (domain.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, role, is_confirmed)
		VALUES ($1, $2, $3, $4)
		RETURNING `+userColumns, email, passwordHash, string(role), confirmed))
	if c, dup := isUniqueViolation(err); dup && strings.Contains(c, "email") {
		return domain.User{}, domain.ErrEmailTaken
	}
	return u, err
}

// UpdateUser modifie l'email et/ou le rôle.
func (s *Store) UpdateUser(ctx context.Context, id int64, email *string, role *domain.Role) (domain.User, error) {
	var r *string
	if role != nil {
		v := string(*role)
		r = &v
	}
	u, err := scanUser(s.db.QueryRowContext(ctx, `
		UPDATE users
		SET email = COALESCE($2, email), role = COALESCE($3, role), updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns, id, email, r))
	if c, dup := isUniqueViolation(err); dup && strings.Contains(c, "email") {
		return domain.User{}, domain.ErrEmailTaken
	}
	return u, err
}

// DeleteUser supprime un compte. Son panier part avec lui (ON DELETE
// CASCADE) ; s'il a des commandes, la clé étrangère bloque la suppression.
func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, id)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == codeForeignKeyViolation {
		return domain.ErrUserHasOrders
	}
	return expectOneRow(res, err, domain.ErrNotFound)
}

// ForceConfirmUser confirme un compte sans code (action administrateur).
func (s *Store) ForceConfirmUser(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(s.db.QueryRowContext(ctx, `
		UPDATE users SET is_confirmed = TRUE, confirmation_code = NULL, updated_at = now()
		WHERE id = $1
		RETURNING `+userColumns, id))
}
