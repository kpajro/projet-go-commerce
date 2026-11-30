package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/pajro/pgo/internal/bizid"
	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/store"
)

var _ store.Orders = (*Store)(nil)

// codeForeignKeyViolation : référence vers une ligne inexistante (ex. user_id inconnu).
const codeForeignKeyViolation = "23503"

const orderColumns = `o.id, o.business_id, o.user_id, u.email, o.status,
	COALESCE(o.cancellation_reason, ''), o.total_htc::float8, o.total_ttc::float8,
	o.created_at, o.updated_at`

const orderFrom = ` FROM orders o JOIN users u ON u.id = o.user_id `

func scanOrder(row rowScanner) (domain.Order, error) {
	var o domain.Order
	var status string
	err := row.Scan(&o.ID, &o.BusinessID, &o.UserID, &o.UserEmail, &status,
		&o.CancellationReason, &o.TotalHTC, &o.TotalTTC, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Order{}, domain.ErrNotFound
	}
	if err != nil {
		return domain.Order{}, fmt.Errorf("postgres: lecture commande: %w", err)
	}
	o.Status = domain.OrderStatus(status)
	o.Items = []domain.OrderItem{}
	return o, nil
}

// ---------- création ----------

// insertOrderRow insère l'en-tête de commande avec un ID métier unique.
// Dans une transaction, une violation de contrainte annule toute la
// transaction : on pose donc un SAVEPOINT avant chaque essai pour pouvoir
// réessayer après une (très improbable) collision de CMD-XXXXXX.
func insertOrderRow(ctx context.Context, tx *sql.Tx, userID int64) (id int64, businessID string, err error) {
	for range maxIDAttempts {
		businessID, err = bizid.New(bizid.Order)
		if err != nil {
			return 0, "", err
		}
		if _, err = tx.ExecContext(ctx, `SAVEPOINT new_order`); err != nil {
			return 0, "", fmt.Errorf("postgres: savepoint: %w", err)
		}
		err = tx.QueryRowContext(ctx,
			`INSERT INTO orders (business_id, user_id) VALUES ($1, $2) RETURNING id`,
			businessID, userID).Scan(&id)
		if err == nil {
			_, err = tx.ExecContext(ctx, `RELEASE SAVEPOINT new_order`)
			return id, businessID, err
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == codeForeignKeyViolation {
			return 0, "", domain.ErrNotFound // utilisateur inexistant
		}
		if c, dup := isUniqueViolation(err); !dup || !strings.Contains(c, "business_id") {
			return 0, "", fmt.Errorf("postgres: création de commande: %w", err)
		}
		if _, err = tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT new_order`); err != nil {
			return 0, "", fmt.Errorf("postgres: savepoint: %w", err)
		}
	}
	return 0, "", fmt.Errorf("postgres: impossible de générer un identifiant de commande unique")
}

// mergeLines regroupe les lignes d'un même produit et valide les quantités.
func mergeLines(lines []domain.OrderLine) ([]domain.OrderLine, error) {
	qty := map[int64]int{}
	for _, l := range lines {
		if err := domain.ValidateQuantity(l.Quantity); err != nil {
			return nil, err
		}
		qty[l.ProductID] += l.Quantity
	}
	out := make([]domain.OrderLine, 0, len(qty))
	for id, q := range qty {
		if q > domain.MaxQuantity {
			return nil, domain.Invalid("quantity", fmt.Sprintf("%d maximum par produit", domain.MaxQuantity))
		}
		out = append(out, domain.OrderLine{ProductID: id, Quantity: q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID < out[j].ProductID })
	return out, nil
}

// createOrderTx crée une commande « pending » dans la transaction tx.
// Le nom et le prix de chaque produit sont copiés (snapshot) : la commande
// ne change plus si le catalogue change ensuite.
func createOrderTx(ctx context.Context, tx *sql.Tx, userID int64, lines []domain.OrderLine) (int64, error) {
	lines, err := mergeLines(lines)
	if err != nil {
		return 0, err
	}
	if len(lines) == 0 {
		return 0, domain.ErrCartEmpty
	}

	orderID, _, err := insertOrderRow(ctx, tx, userID)
	if err != nil {
		return 0, err
	}

	var totalHTC, totalTTC float64
	for _, l := range lines {
		var bid, name string
		var priceHTC float64
		err := tx.QueryRowContext(ctx,
			`SELECT business_id, name, price_htc::float8 FROM products WHERE id = $1`, l.ProductID).
			Scan(&bid, &name, &priceHTC)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, domain.ErrNotFound
		}
		if err != nil {
			return 0, fmt.Errorf("postgres: lecture produit: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO order_items (order_id, product_id, business_id, product_name, quantity, unit_price_htc)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			orderID, l.ProductID, bid, name, l.Quantity, priceHTC); err != nil {
			return 0, fmt.Errorf("postgres: ligne de commande: %w", err)
		}
		totalHTC += priceHTC * float64(l.Quantity)
		totalTTC += domain.Round2(domain.TTC(priceHTC) * float64(l.Quantity))
	}

	if _, err := tx.ExecContext(ctx,
		`UPDATE orders SET total_htc = $2, total_ttc = $3 WHERE id = $1`,
		orderID, domain.Round2(totalHTC), domain.Round2(totalTTC)); err != nil {
		return 0, fmt.Errorf("postgres: totaux de commande: %w", err)
	}
	return orderID, nil
}

// CreateOrder crée une commande « pending » pour un utilisateur (usage admin).
func (s *Store) CreateOrder(ctx context.Context, userID int64, lines []domain.OrderLine) (domain.Order, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = createOrderTx(ctx, tx, userID, lines)
		return err
	})
	if err != nil {
		return domain.Order{}, err
	}
	return s.orderByID(ctx, s.db, id)
}

// CreateOrderFromCart convertit le panier actif en commande, en une seule
// transaction : lecture du panier (verrouillé), création de la commande,
// passage du panier à « converted ». Le prochain ajout créera un nouveau panier.
func (s *Store) CreateOrderFromCart(ctx context.Context, userID int64) (domain.Order, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var cartID int64
		// FOR UPDATE : deux validations simultanées du même panier ne
		// peuvent pas créer deux commandes.
		err := tx.QueryRowContext(ctx,
			`SELECT id FROM carts WHERE user_id = $1 AND status = 'active' FOR UPDATE`, userID).Scan(&cartID)
		if errors.Is(err, sql.ErrNoRows) {
			return domain.ErrCartEmpty
		}
		if err != nil {
			return fmt.Errorf("postgres: lecture du panier: %w", err)
		}

		rows, err := tx.QueryContext(ctx,
			`SELECT product_id, quantity FROM cart_items WHERE cart_id = $1`, cartID)
		if err != nil {
			return fmt.Errorf("postgres: lecture du panier: %w", err)
		}
		var lines []domain.OrderLine
		for rows.Next() {
			var l domain.OrderLine
			if err := rows.Scan(&l.ProductID, &l.Quantity); err != nil {
				rows.Close()
				return fmt.Errorf("postgres: lecture du panier: %w", err)
			}
			lines = append(lines, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("postgres: lecture du panier: %w", err)
		}
		if len(lines) == 0 {
			return domain.ErrCartEmpty
		}

		if id, err = createOrderTx(ctx, tx, userID, lines); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE carts SET status = 'converted', updated_at = now() WHERE id = $1`, cartID)
		return err
	})
	if err != nil {
		return domain.Order{}, err
	}
	return s.orderByID(ctx, s.db, id)
}

// ---------- lecture ----------

// orderByID charge une commande complète (lignes + dernier paiement).
func (s *Store) orderByID(ctx context.Context, q querier, id int64) (domain.Order, error) {
	o, err := scanOrder(q.QueryRowContext(ctx, `SELECT `+orderColumns+orderFrom+`WHERE o.id = $1`, id))
	if err != nil {
		return o, err
	}
	return o, fillOrder(ctx, q, &o)
}

// fillOrder ajoute les lignes et le dernier paiement à une commande.
func fillOrder(ctx context.Context, q querier, o *domain.Order) error {
	rows, err := q.QueryContext(ctx, `
		SELECT product_id, business_id, product_name, quantity, unit_price_htc::float8
		FROM order_items WHERE order_id = $1 ORDER BY id`, o.ID)
	if err != nil {
		return fmt.Errorf("postgres: lignes de commande: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var it domain.OrderItem
		var pid sql.NullInt64
		if err := rows.Scan(&pid, &it.BusinessID, &it.ProductName, &it.Quantity, &it.UnitPriceHTC); err != nil {
			return fmt.Errorf("postgres: lignes de commande: %w", err)
		}
		if pid.Valid {
			it.ProductID = &pid.Int64
		}
		it.UnitPriceTTC = domain.TTC(it.UnitPriceHTC)
		it.LineTTC = domain.Round2(it.UnitPriceTTC * float64(it.Quantity))
		o.Items = append(o.Items, it)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("postgres: lignes de commande: %w", err)
	}

	var p domain.Payment
	var brand sql.NullString
	err = q.QueryRowContext(ctx, `
		SELECT card_brand, card_last4, expiry, amount_ttc::float8, status, created_at
		FROM payments WHERE order_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, o.ID).
		Scan(&brand, &p.CardLast4, &p.Expiry, &p.AmountTTC, &p.Status, &p.CreatedAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return fmt.Errorf("postgres: paiement: %w", err)
	default:
		p.CardBrand = brand.String
		o.Payment = &p
	}
	return nil
}

// listOrders charge plusieurs commandes complètes.
func (s *Store) listOrders(ctx context.Context, where string, args ...any) ([]domain.Order, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+orderColumns+orderFrom+where+` ORDER BY o.created_at DESC, o.id DESC`, args...)
	if err != nil {
		return nil, fmt.Errorf("postgres: liste des commandes: %w", err)
	}
	orders := []domain.Order{}
	for rows.Next() {
		o, err := scanOrder(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		orders = append(orders, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("postgres: liste des commandes: %w", err)
	}
	for i := range orders {
		if err := fillOrder(ctx, s.db, &orders[i]); err != nil {
			return nil, err
		}
	}
	return orders, nil
}

// OrderForUser renvoie une commande (CMD-… ou id) appartenant à l'utilisateur.
// Une commande d'un autre client répond ErrNotFound, comme si elle n'existait pas.
func (s *Store) OrderForUser(ctx context.Context, userID int64, ref string) (domain.Order, error) {
	col, arg, ok := refQuery(strings.TrimSpace(ref), bizid.Order)
	if !ok {
		return domain.Order{}, domain.ErrNotFound
	}
	o, err := scanOrder(s.db.QueryRowContext(ctx,
		`SELECT `+orderColumns+orderFrom+`WHERE o.`+col+` = $1 AND o.user_id = $2`, arg, userID))
	if err != nil {
		return o, err
	}
	return o, fillOrder(ctx, s.db, &o)
}

// OrderByRef renvoie n'importe quelle commande (usage admin).
func (s *Store) OrderByRef(ctx context.Context, ref string) (domain.Order, error) {
	col, arg, ok := refQuery(strings.TrimSpace(ref), bizid.Order)
	if !ok {
		return domain.Order{}, domain.ErrNotFound
	}
	o, err := scanOrder(s.db.QueryRowContext(ctx, `SELECT `+orderColumns+orderFrom+`WHERE o.`+col+` = $1`, arg))
	if err != nil {
		return o, err
	}
	return o, fillOrder(ctx, s.db, &o)
}

// OrdersByUser liste les commandes d'un utilisateur.
func (s *Store) OrdersByUser(ctx context.Context, userID int64) ([]domain.Order, error) {
	return s.listOrders(ctx, `WHERE o.user_id = $1`, userID)
}

// AllOrders liste toutes les commandes (usage admin).
func (s *Store) AllOrders(ctx context.Context) ([]domain.Order, error) {
	return s.listOrders(ctx, ``)
}

// ---------- statut et paiement ----------

// lockOrder verrouille la commande jusqu'à la fin de la transaction et
// renvoie son statut et son total TTC.
func lockOrder(ctx context.Context, tx *sql.Tx, orderID int64) (domain.OrderStatus, float64, error) {
	var status string
	var total float64
	err := tx.QueryRowContext(ctx,
		`SELECT status, total_ttc::float8 FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&status, &total)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, domain.ErrNotFound
	}
	if err != nil {
		return "", 0, fmt.Errorf("postgres: lecture commande: %w", err)
	}
	return domain.OrderStatus(status), total, nil
}

// UpdateOrderStatus applique une transition de statut validée par la machine à statuts.
func (s *Store) UpdateOrderStatus(ctx context.Context, orderID int64, to domain.OrderStatus, reason string) (domain.Order, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		from, _, err := lockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if err := domain.CheckTransition(from, to, reason); err != nil {
			return err
		}
		var cancel any // NULL sauf en cas d'annulation
		if to == domain.StatusCancelled {
			cancel = strings.TrimSpace(reason)
		}
		_, err = tx.ExecContext(ctx, `
			UPDATE orders SET status = $2, cancellation_reason = $3, updated_at = now()
			WHERE id = $1`, orderID, string(to), cancel)
		if err != nil {
			return fmt.Errorf("postgres: changement de statut: %w", err)
		}
		return nil
	})
	if err != nil {
		return domain.Order{}, err
	}
	return s.orderByID(ctx, s.db, orderID)
}

// RecordPayment enregistre une tentative de paiement sur une commande en
// attente. Le montant est toujours le total de la commande (jamais une
// valeur envoyée par le client). Si le paiement est capturé, la commande
// passe à « paid » dans la même transaction.
func (s *Store) RecordPayment(ctx context.Context, orderID int64, p domain.Payment) (domain.Order, error) {
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		status, total, err := lockOrder(ctx, tx, orderID)
		if err != nil {
			return err
		}
		if status != domain.StatusPending {
			return domain.ErrInvalidTransition
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO payments (order_id, card_brand, card_last4, expiry, amount_ttc, status)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			orderID, p.CardBrand, p.CardLast4, p.Expiry, total, p.Status); err != nil {
			return fmt.Errorf("postgres: enregistrement du paiement: %w", err)
		}
		if p.Status != domain.PaymentCaptured {
			return nil
		}
		_, err = tx.ExecContext(ctx,
			`UPDATE orders SET status = 'paid', updated_at = now() WHERE id = $1`, orderID)
		return err
	})
	if err != nil {
		return domain.Order{}, err
	}
	return s.orderByID(ctx, s.db, orderID)
}
