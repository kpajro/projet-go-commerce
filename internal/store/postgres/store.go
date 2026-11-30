package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pajro/pgo/internal/bizid"
)

// Store implémente les interfaces de internal/store sur PostgreSQL.
// Les méthodes sont réparties par domaine dans users.go, products.go,
// carts.go et orders.go.
type Store struct {
	db *sql.DB
}

// NewStore construit le store à partir d'un pool ouvert par Open.
func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// codeUniqueViolation est le code SQLSTATE d'une violation de contrainte UNIQUE.
const codeUniqueViolation = "23505"

// isUniqueViolation indique si err est une violation d'unicité, et sur quelle contrainte.
func isUniqueViolation(err error) (constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == codeUniqueViolation {
		return pgErr.ConstraintName, true
	}
	return "", false
}

// maxIDAttempts : nombre d'essais si un identifiant métier généré existe déjà.
const maxIDAttempts = 5

// withBusinessID appelle insert avec un nouvel identifiant métier tant que
// l'insertion échoue sur une collision de business_id (cas très rare).
func withBusinessID(prefix string, insert func(id string) error) error {
	for range maxIDAttempts {
		id, err := bizid.New(prefix)
		if err != nil {
			return err
		}
		err = insert(id)
		if c, dup := isUniqueViolation(err); dup && c != "" && strings.Contains(c, "business_id") {
			continue
		}
		return err
	}
	return fmt.Errorf("postgres: impossible de générer un identifiant %s unique", prefix)
}

// refQuery renvoie la clause et l'argument pour retrouver une ligne par son
// identifiant métier (PDT-…, CMD-…) ou son identifiant numérique.
func refQuery(ref, prefix string) (column string, arg any, ok bool) {
	if bizid.Valid(ref, prefix) {
		return "business_id", ref, true
	}
	if id, err := strconv.ParseInt(ref, 10, 64); err == nil && id > 0 {
		return "id", id, true
	}
	return "", nil, false
}

// inTx exécute fn dans une transaction, validée si fn ne renvoie pas d'erreur.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("postgres: début de transaction impossible: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("postgres: validation de la transaction impossible: %w", err)
	}
	return nil
}
