package httpapi

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store"
)

// memOrders est un store.Orders en mémoire, branché sur memCarts.
type memOrders struct {
	store.Orders // méthodes admin non utilisées ici
	carts        *memCarts
	orders       []*domain.Order
	payments     []domain.Payment
}

func (m *memOrders) CreateOrderFromCart(_ context.Context, userID int64) (domain.Order, error) {
	cart := m.carts.cart(userID)
	if len(cart.Items) == 0 {
		return domain.Order{}, domain.ErrCartEmpty
	}
	o := &domain.Order{
		ID: int64(len(m.orders) + 1), BusinessID: fmt.Sprintf("CMD-TEST%02d", len(m.orders)+1),
		UserID: userID, Status: domain.StatusPending, TotalHTC: cart.TotalHTC, TotalTTC: cart.TotalTTC,
	}
	m.orders = append(m.orders, o)
	delete(m.carts.items, userID)
	return *o, nil
}

func (m *memOrders) find(userID int64, ref string) (*domain.Order, error) {
	for _, o := range m.orders {
		if (o.BusinessID == ref || fmt.Sprint(o.ID) == ref) && (userID == 0 || o.UserID == userID) {
			return o, nil
		}
	}
	return nil, domain.ErrNotFound
}

func (m *memOrders) OrderForUser(_ context.Context, userID int64, ref string) (domain.Order, error) {
	o, err := m.find(userID, ref)
	if err != nil {
		return domain.Order{}, err
	}
	return *o, nil
}

func (m *memOrders) OrdersByUser(_ context.Context, userID int64) ([]domain.Order, error) {
	out := []domain.Order{}
	for _, o := range m.orders {
		if o.UserID == userID {
			out = append(out, *o)
		}
	}
	return out, nil
}

func (m *memOrders) UpdateOrderStatus(_ context.Context, id int64, to domain.OrderStatus, reason string) (domain.Order, error) {
	o, err := m.find(0, fmt.Sprint(id))
	if err != nil {
		return domain.Order{}, err
	}
	if err := domain.CheckTransition(o.Status, to, reason); err != nil {
		return domain.Order{}, err
	}
	o.Status, o.CancellationReason = to, reason
	return *o, nil
}

func (m *memOrders) RecordPayment(_ context.Context, id int64, p domain.Payment) (domain.Order, error) {
	o, err := m.find(0, fmt.Sprint(id))
	if err != nil {
		return domain.Order{}, err
	}
	if o.Status != domain.StatusPending {
		return domain.Order{}, domain.ErrInvalidTransition
	}
	p.AmountTTC = o.TotalTTC
	m.payments = append(m.payments, p)
	if p.Status == domain.PaymentCaptured {
		o.Status = domain.StatusPaid
		o.Payment = &p
	}
	return *o, nil
}

func ordersTestServer(t *testing.T) (http.Handler, *memOrders, string, string) {
	t.Helper()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	signer, _ := security.NewTokenSigner("secret-de-test-suffisamment-long", time.Hour)
	users := newMemUsers()
	alice, _ := users.CreateUser(context.Background(), "alice@test.fr", "", domain.RoleClient, "")
	bob, _ := users.CreateUser(context.Background(), "bob@test.fr", "", domain.RoleClient, "")
	ta, _, _ := signer.Sign(alice.ID, "client")
	tb, _, _ := signer.Sign(bob.ID, "client")
	carts := &memCarts{items: map[int64]map[int64]int{}}
	orders := &memOrders{carts: carts}
	h := New(Deps{
		Users: users, Products: &fakeProducts{}, Carts: carts, Orders: orders,
		Tokens: signer, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Now: func() time.Time { return now },
	})
	return h, orders, ta, tb
}

func TestCheckoutAndPay(t *testing.T) {
	h, orders, alice, bob := ordersTestServer(t)
	var e errorBody

	// Panier vide.
	if code := doJSON(t, h, "POST", "/api/v1/orders", alice, nil, &e); code != 422 || e.Error.Code != "CART_EMPTY" {
		t.Fatalf("commande sur panier vide = %d %s", code, e.Error.Code)
	}

	// Panier → commande : même total, panier vidé.
	var cart domain.Cart
	doJSON(t, h, "POST", "/api/v1/cart/items", alice, map[string]any{"product_id": "PDT-7D2K8N", "quantity": 3}, &cart)
	var order domain.Order
	if code := doJSON(t, h, "POST", "/api/v1/orders", alice, nil, &order); code != 201 {
		t.Fatalf("checkout = %d", code)
	}
	if order.TotalTTC != cart.TotalTTC || order.Status != domain.StatusPending {
		t.Errorf("commande %+v, total panier %v", order, cart.TotalTTC)
	}
	doJSON(t, h, "GET", "/api/v1/cart", alice, nil, &cart)
	if len(cart.Items) != 0 {
		t.Error("le panier doit être vidé après la commande")
	}

	payURL := "/api/v1/orders/" + order.BusinessID + "/pay"
	card := func(num string) map[string]string {
		return map[string]string{"card_number": num, "expiry": "12/28", "cvc": "123"}
	}

	// Un autre client ne voit pas la commande.
	if code := doJSON(t, h, "POST", payURL, bob, card("4242424242424242"), nil); code != 404 {
		t.Errorf("paiement par un autre client = %d, attendu 404", code)
	}
	// Carte invalide (Luhn) : 400, rien n'est enregistré.
	if code := doJSON(t, h, "POST", payURL, alice, card("4242424242424241"), &e); code != 400 || e.Error.Code != "VALIDATION_ERROR" {
		t.Errorf("carte invalide = %d %s", code, e.Error.Code)
	}
	// Cartes de démo refusées : 422, paiement tracé, commande toujours en attente.
	if code := doJSON(t, h, "POST", payURL, alice, card(cardRefused), &e); code != 422 || e.Error.Code != "PAYMENT_REFUSED" {
		t.Errorf("carte refusée = %d %s", code, e.Error.Code)
	}
	if code := doJSON(t, h, "POST", payURL, alice, card(cardInsufficientFunds), &e); code != 422 || e.Error.Code != "INSUFFICIENT_FUNDS" {
		t.Errorf("fonds insuffisants = %d %s", code, e.Error.Code)
	}
	// Paiement accepté.
	if code := doJSON(t, h, "POST", payURL, alice, card("4242 4242 4242 4242"), &order); code != 200 || order.Status != domain.StatusPaid {
		t.Fatalf("paiement = %d %+v", code, order)
	}
	if len(orders.payments) != 3 || orders.payments[2].CardLast4 != "4242" || orders.payments[0].Status != domain.PaymentRefused {
		t.Errorf("paiements enregistrés = %+v", orders.payments)
	}
	// On ne paie pas deux fois.
	if code := doJSON(t, h, "POST", payURL, alice, card("4242424242424242"), &e); code != 422 || e.Error.Code != "INVALID_TRANSITION" {
		t.Errorf("double paiement = %d %s", code, e.Error.Code)
	}

	// Historique.
	var list []domain.Order
	if code := doJSON(t, h, "GET", "/api/v1/orders", alice, nil, &list); code != 200 || len(list) != 1 {
		t.Errorf("historique = %d %d", code, len(list))
	}
	doJSON(t, h, "GET", "/api/v1/orders", bob, nil, &list)
	if len(list) != 0 {
		t.Error("bob ne doit pas voir les commandes d'alice")
	}
}

func TestCancelOrder(t *testing.T) {
	h, orders, alice, _ := ordersTestServer(t)
	doJSON(t, h, "POST", "/api/v1/cart/items", alice, map[string]any{"product_id": "7"}, nil)
	var order domain.Order
	doJSON(t, h, "POST", "/api/v1/orders", alice, nil, &order)
	url := "/api/v1/orders/" + order.BusinessID + "/cancel"

	var e errorBody
	if code := doJSON(t, h, "POST", url, alice, map[string]string{"reason": "  "}, &e); code != 400 || e.Error.Code != "REASON_REQUIRED" {
		t.Errorf("annulation sans raison = %d %s", code, e.Error.Code)
	}
	if code := doJSON(t, h, "POST", url, alice, map[string]string{"reason": "erreur de commande"}, &order); code != 200 ||
		order.Status != domain.StatusCancelled || order.CancellationReason != "erreur de commande" {
		t.Fatalf("annulation = %d %+v", code, order)
	}

	// Une commande expédiée ne peut plus être annulée.
	orders.orders[0].Status = domain.StatusShipped
	if code := doJSON(t, h, "POST", url, alice, map[string]string{"reason": "trop tard"}, &e); code != 422 || e.Error.Code != "INVALID_TRANSITION" {
		t.Errorf("annulation d'une commande expédiée = %d %s", code, e.Error.Code)
	}
}
