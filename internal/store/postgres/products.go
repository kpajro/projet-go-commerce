package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/pajro/pgo/internal/bizid"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.Products = (*Store)(nil)

// productColumns : le prix NUMERIC est converti en float8 pour être lu
// directement dans un float64.
const productColumns = `id, business_id, name, description, category, price_htc::float8, stock, created_at`

// ttcExpr calcule le prix TTC en SQL, avec le même arrondi que domain.TTC.
var ttcExpr = fmt.Sprintf("ROUND(price_htc * %.2f, 2)", 1+domain.VATRate)

func scanProduct(row rowScanner) (domain.Product, error) {
	var p domain.Product
	err := row.Scan(&p.ID, &p.BusinessID, &p.Name, &p.Description, &p.Category, &p.PriceHTC, &p.Stock, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Product{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Product{}, fmt.Errorf("postgres: lecture produit: %w", err)
	}
	p.PriceTTC = domain.TTC(p.PriceHTC)
	return p, nil
}

// escapeLike neutralise les jokers de LIKE (% et _) saisis par l'utilisateur.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// whereBuilder assemble une clause WHERE paramétrée ($1, $2…) : les valeurs
// saisies par l'utilisateur ne sont jamais concaténées dans le SQL.
type whereBuilder struct {
	conds []string
	args  []any
}

func (w *whereBuilder) add(cond string, arg any) {
	w.args = append(w.args, arg)
	w.conds = append(w.conds, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(w.args))))
}

func (w *whereBuilder) sql() string {
	if len(w.conds) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conds, " AND ")
}

var productOrder = map[string]string{
	domain.SortName:      "lower(name) ASC, id ASC",
	domain.SortNameDesc:  "lower(name) DESC, id DESC",
	domain.SortPrice:     "price_htc ASC, id ASC",
	domain.SortPriceDesc: "price_htc DESC, id DESC",
	domain.SortNewest:    "created_at DESC, id DESC",
}

// SearchProducts filtre, trie et pagine le catalogue.
func (s *Store) SearchProducts(ctx context.Context, f domain.ProductFilter) (domain.ProductPage, error) {
	var w whereBuilder
	if q := strings.TrimSpace(f.Query); q != "" {
		w.add(`(name ILIKE '%' || ? || '%' OR description ILIKE '%' || ? || '%')`, escapeLike(q))
		// Les deux « ? » désignent le même paramètre.
	}
	if v := strings.TrimSpace(f.Name); v != "" {
		w.add(`name ILIKE '%' || ? || '%'`, escapeLike(v))
	}
	if v := strings.TrimSpace(f.Description); v != "" {
		w.add(`description ILIKE '%' || ? || '%'`, escapeLike(v))
	}
	if v := strings.TrimSpace(f.Category); v != "" {
		w.add(`lower(category) = lower(?)`, v)
	}
	if f.PriceMin != nil {
		w.add(`price_htc >= ?`, *f.PriceMin)
	}
	if f.PriceMax != nil {
		w.add(`price_htc <= ?`, *f.PriceMax)
	}
	if f.TTCMin != nil {
		w.add(ttcExpr+` >= ?`, *f.TTCMin)
	}
	if f.TTCMax != nil {
		w.add(ttcExpr+` <= ?`, *f.TTCMax)
	}
	where := w.sql()

	page := domain.ProductPage{Items: []domain.Product{}, Page: f.Page, Limit: f.Limit}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM products`+where, w.args...).Scan(&page.Total); err != nil {
		return page, fmt.Errorf("postgres: comptage des produits: %w", err)
	}
	if page.Total == 0 {
		return page, nil
	}

	order, ok := productOrder[f.Sort]
	if !ok {
		order = productOrder[domain.SortName]
	}
	n := len(w.args)
	query := fmt.Sprintf(`SELECT %s FROM products%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		productColumns, where, order, n+1, n+2)
	args := append(w.args, f.Limit, (f.Page-1)*f.Limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return page, fmt.Errorf("postgres: recherche de produits: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, p)
	}
	if err := rows.Err(); err != nil {
		return page, fmt.Errorf("postgres: recherche de produits: %w", err)
	}
	return page, nil
}

// ProductByRef renvoie un produit par ID métier (PDT-…) ou numérique.
func (s *Store) ProductByRef(ctx context.Context, ref string) (domain.Product, error) {
	col, arg, ok := refQuery(strings.TrimSpace(ref), bizid.Product)
	if !ok {
		return domain.Product{}, domain.ErrNotFound
	}
	return scanProduct(s.db.QueryRowContext(ctx,
		`SELECT `+productColumns+` FROM products WHERE `+col+` = $1`, arg))
}

// Categories liste les catégories distinctes.
func (s *Store) Categories(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT category FROM products ORDER BY category`)
	if err != nil {
		return nil, fmt.Errorf("postgres: lecture des catégories: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, fmt.Errorf("postgres: lecture des catégories: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
