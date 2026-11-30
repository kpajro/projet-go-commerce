package postgres

import (
	"context"
	"fmt"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.AdminStats = (*Store)(nil)

// Stats calcule les indicateurs du tableau de bord en quelques agrégats SQL.
func (s *Store) Stats(ctx context.Context) (domain.Stats, error) {
	st := domain.Stats{ByStatus: map[domain.OrderStatus]int{}}
	for _, k := range domain.AllStatuses {
		st.ByStatus[k] = 0
	}

	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT count(*) FROM users),
			(SELECT count(*) FROM users WHERE role = 'client'),
			(SELECT count(*) FROM products),
			(SELECT COALESCE(SUM(total_ttc), 0)::float8 FROM orders
			 WHERE status IN ('paid', 'shipped', 'delivered'))`).
		Scan(&st.Users, &st.Clients, &st.Products, &st.Revenue)
	if err != nil {
		return st, fmt.Errorf("postgres: statistiques: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `SELECT status, count(*) FROM orders GROUP BY status`)
	if err != nil {
		return st, fmt.Errorf("postgres: statistiques: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return st, fmt.Errorf("postgres: statistiques: %w", err)
		}
		st.ByStatus[domain.OrderStatus(status)] = n
		st.Orders += n
	}
	return st, rows.Err()
}
