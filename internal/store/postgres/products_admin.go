package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/pajro/pgo/internal/bizid"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.AdminProducts = (*Store)(nil)

// CreateProduct crée un produit avec un identifiant PDT-XXXXXX unique.
func (s *Store) CreateProduct(ctx context.Context, p domain.ProductPatch) (domain.Product, error) {
	desc, cat, stock := "", "général", 0
	if p.Description != nil {
		desc = *p.Description
	}
	if p.Category != nil {
		cat = *p.Category
	}
	if p.Stock != nil {
		stock = *p.Stock
	}
	var out domain.Product
	err := withBusinessID(bizid.Product, func(id string) error {
		var err error
		out, err = scanProduct(s.db.QueryRowContext(ctx, `
			INSERT INTO products (business_id, name, description, category, price_htc, stock)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING `+productColumns,
			id, *p.Name, desc, cat, *p.PriceHTC, stock))
		return err
	})
	return out, err
}

// UpdateProduct modifie uniquement les champs fournis.
func (s *Store) UpdateProduct(ctx context.Context, id int64, p domain.ProductPatch) (domain.Product, error) {
	sets := []string{"updated_at = now()"}
	args := []any{id}
	add := func(col string, v any) {
		args = append(args, v)
		sets = append(sets, fmt.Sprintf("%s = $%d", col, len(args)))
	}
	if p.Name != nil {
		add("name", *p.Name)
	}
	if p.Description != nil {
		add("description", *p.Description)
	}
	if p.Category != nil {
		add("category", *p.Category)
	}
	if p.PriceHTC != nil {
		add("price_htc", *p.PriceHTC)
	}
	if p.Stock != nil {
		add("stock", *p.Stock)
	}
	return scanProduct(s.db.QueryRowContext(ctx,
		`UPDATE products SET `+strings.Join(sets, ", ")+` WHERE id = $1 RETURNING `+productColumns, args...))
}

// DeleteProduct supprime le produit. Les lignes de panier qui le contiennent
// sont retirées dans la même transaction ; les lignes de commande gardent
// leur snapshot (product_id passe à NULL via ON DELETE SET NULL).
func (s *Store) DeleteProduct(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM cart_items WHERE product_id = $1`, id); err != nil {
			return fmt.Errorf("postgres: suppression des lignes de panier: %w", err)
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM products WHERE id = $1`, id)
		return expectOneRow(res, err, domain.ErrNotFound)
	})
}
