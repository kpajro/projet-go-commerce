package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/pajro/pgo/internal/bizid"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.Carts = (*Store)(nil)

// querier est implémenté par *sql.DB et *sql.Tx : les mêmes fonctions
// servent dans et hors transaction.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// activeCart renvoie l'id et l'ID métier du panier actif, en le créant au
// besoin. L'index unique partiel « un panier actif par utilisateur » rend
// l'opération sûre même si deux requêtes arrivent en même temps : l'une
// insère, l'autre ne fait rien (ON CONFLICT DO NOTHING) puis relit.
func activeCart(ctx context.Context, q querier, userID int64) (id int64, businessID string, err error) {
	const selectActive = `SELECT id, business_id FROM carts WHERE user_id = $1 AND status = 'active'`
	for range maxIDAttempts {
		err = q.QueryRowContext(ctx, selectActive, userID).Scan(&id, &businessID)
		if err == nil {
			return id, businessID, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, "", fmt.Errorf("postgres: lecture du panier: %w", err)
		}
		newID, err := bizid.New(bizid.Cart)
		if err != nil {
			return 0, "", err
		}
		if _, err := q.ExecContext(ctx,
			`INSERT INTO carts (business_id, user_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			newID, userID); err != nil {
			return 0, "", fmt.Errorf("postgres: création du panier: %w", err)
		}
		// On relit : soit notre panier, soit celui créé par une requête concurrente.
		// Si rien n'a été inséré à cause d'une collision d'ID métier, on réessaie.
	}
	return 0, "", fmt.Errorf("postgres: impossible de créer le panier")
}

// loadCart charge les lignes d'un panier et calcule les totaux.
func loadCart(ctx context.Context, q querier, userID, cartID int64, businessID string) (domain.Cart, error) {
	cart := domain.Cart{ID: cartID, BusinessID: businessID, UserID: userID}
	rows, err := q.QueryContext(ctx, `
		SELECT p.id, p.business_id, p.name, ci.quantity, ci.unit_price_htc::float8
		FROM cart_items ci
		JOIN products p ON p.id = ci.product_id
		WHERE ci.cart_id = $1
		ORDER BY ci.id`, cartID)
	if err != nil {
		return cart, fmt.Errorf("postgres: lecture du panier: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var it domain.CartItem
		if err := rows.Scan(&it.ProductID, &it.BusinessID, &it.Name, &it.Quantity, &it.UnitPriceHTC); err != nil {
			return cart, fmt.Errorf("postgres: lecture du panier: %w", err)
		}
		cart.Items = append(cart.Items, it)
	}
	if err := rows.Err(); err != nil {
		return cart, fmt.Errorf("postgres: lecture du panier: %w", err)
	}
	cart.ComputeTotals()
	return cart, nil
}

// cartTx exécute fn sur le panier actif dans une transaction, puis renvoie
// le panier à jour.
func (s *Store) cartTx(ctx context.Context, userID int64, fn func(tx *sql.Tx, cartID int64) error) (domain.Cart, error) {
	var cart domain.Cart
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		id, bid, err := activeCart(ctx, tx, userID)
		if err != nil {
			return err
		}
		if fn != nil {
			if err := fn(tx, id); err != nil {
				return err
			}
		}
		cart, err = loadCart(ctx, tx, userID, id, bid)
		return err
	})
	return cart, err
}

// ActiveCart renvoie le panier actif (créé à la volée).
func (s *Store) ActiveCart(ctx context.Context, userID int64) (domain.Cart, error) {
	return s.cartTx(ctx, userID, nil)
}

// AddCartItems ajoute des lignes ; un produit déjà présent voit sa quantité
// cumulée (et son prix mis à jour). Une quantité finale > 99 est refusée.
func (s *Store) AddCartItems(ctx context.Context, userID int64, lines []domain.OrderLine) (domain.Cart, error) {
	return s.cartTx(ctx, userID, func(tx *sql.Tx, cartID int64) error {
		for _, l := range lines {
			if err := domain.ValidateQuantity(l.Quantity); err != nil {
				return err
			}
			var total int
			err := tx.QueryRowContext(ctx, `
				INSERT INTO cart_items (cart_id, product_id, quantity, unit_price_htc)
				SELECT $1, p.id, $3, p.price_htc FROM products p WHERE p.id = $2
				ON CONFLICT (cart_id, product_id) DO UPDATE
				SET quantity = cart_items.quantity + EXCLUDED.quantity,
				    unit_price_htc = EXCLUDED.unit_price_htc
				RETURNING quantity`,
				cartID, l.ProductID, l.Quantity).Scan(&total)
			if errors.Is(err, sql.ErrNoRows) {
				return domain.ErrNotFound // produit inexistant
			}
			if err != nil {
				return fmt.Errorf("postgres: ajout au panier: %w", err)
			}
			if total > domain.MaxQuantity {
				return domain.Invalid("quantity", fmt.Sprintf("%d maximum par produit dans le panier", domain.MaxQuantity))
			}
		}
		return touchCart(ctx, tx, cartID)
	})
}

// SetCartItemQuantity fixe la quantité d'une ligne ; 0 supprime la ligne.
func (s *Store) SetCartItemQuantity(ctx context.Context, userID, productID int64, quantity int) (domain.Cart, error) {
	if quantity == 0 {
		return s.RemoveCartItem(ctx, userID, productID)
	}
	if err := domain.ValidateQuantity(quantity); err != nil {
		return domain.Cart{}, err
	}
	return s.cartTx(ctx, userID, func(tx *sql.Tx, cartID int64) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE cart_items SET quantity = $3 WHERE cart_id = $1 AND product_id = $2`,
			cartID, productID, quantity)
		if err := expectOneRow(res, err, domain.ErrNotFound); err != nil {
			return err
		}
		return touchCart(ctx, tx, cartID)
	})
}

// RemoveCartItem supprime une ligne du panier.
func (s *Store) RemoveCartItem(ctx context.Context, userID, productID int64) (domain.Cart, error) {
	return s.cartTx(ctx, userID, func(tx *sql.Tx, cartID int64) error {
		res, err := tx.ExecContext(ctx,
			`DELETE FROM cart_items WHERE cart_id = $1 AND product_id = $2`, cartID, productID)
		if err := expectOneRow(res, err, domain.ErrNotFound); err != nil {
			return err
		}
		return touchCart(ctx, tx, cartID)
	})
}

func touchCart(ctx context.Context, q querier, cartID int64) error {
	if _, err := q.ExecContext(ctx, `UPDATE carts SET updated_at = now() WHERE id = $1`, cartID); err != nil {
		return fmt.Errorf("postgres: mise à jour du panier: %w", err)
	}
	return nil
}
