package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
)

// memCarts est un store.Carts en mémoire (un panier par utilisateur).
type memCarts struct {
	items map[int64]map[int64]int // userID → productID → quantité
}

func (m *memCarts) cart(userID int64) domain.Cart {
	c := domain.Cart{BusinessID: "BSK-TEST22", UserID: userID}
	for pid, q := range m.items[userID] {
		c.Items = append(c.Items, domain.CartItem{ProductID: pid, Quantity: q, UnitPriceHTC: 10})
	}
	c.ComputeTotals()
	return c
}

func (m *memCarts) ActiveCart(_ context.Context, userID int64) (domain.Cart, error) {
	return m.cart(userID), nil
}

func (m *memCarts) AddCartItems(_ context.Context, userID int64, lines []domain.OrderLine) (domain.Cart, error) {
	if m.items[userID] == nil {
		m.items[userID] = map[int64]int{}
	}
	for _, l := range lines {
		m.items[userID][l.ProductID] += l.Quantity
		if m.items[userID][l.ProductID] > domain.MaxQuantity {
			return domain.Cart{}, domain.Invalid("quantity", "trop")
		}
	}
	return m.cart(userID), nil
}

func (m *memCarts) SetCartItemQuantity(ctx context.Context, userID, productID int64, q int) (domain.Cart, error) {
	if q == 0 {
		return m.RemoveCartItem(ctx, userID, productID)
	}
	if _, ok := m.items[userID][productID]; !ok {
		return domain.Cart{}, domain.ErrNotFound
	}
	m.items[userID][productID] = q
	return m.cart(userID), nil
}

func (m *memCarts) RemoveCartItem(_ context.Context, userID, productID int64) (domain.Cart, error) {
	if _, ok := m.items[userID][productID]; !ok {
		return domain.Cart{}, domain.ErrNotFound
	}
	delete(m.items[userID], productID)
	return m.cart(userID), nil
}

func cartTestServer(t *testing.T) (http.Handler, string) {
	t.Helper()
	signer, _ := security.NewTokenSigner("secret-de-test-suffisamment-long", time.Hour)
	users := newMemUsers()
	u, _ := users.CreateUser(context.Background(), "c@test.fr", "", domain.RoleClient, "")
	tok, _, _ := signer.Sign(u.ID, "client")
	h := New(Deps{
		Users:    users,
		Products: &fakeProducts{},
		Carts:    &memCarts{items: map[int64]map[int64]int{}},
		Tokens:   signer,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return h, tok
}

func TestCartFlow(t *testing.T) {
	h, tok := cartTestServer(t)
	var cart domain.Cart

	if code := doJSON(t, h, "GET", "/api/v1/cart", "", nil, nil); code != 401 {
		t.Errorf("panier sans connexion = %d, attendu 401", code)
	}

	// Ajout par ID métier, puis par id numérique (JSON nombre) : les lignes fusionnent.
	if code := doJSON(t, h, "POST", "/api/v1/cart/items", tok, map[string]any{"product_id": "PDT-7D2K8N", "quantity": 2}, &cart); code != 200 {
		t.Fatalf("ajout = %d", code)
	}
	if code := doJSON(t, h, "POST", "/api/v1/cart/items", tok, []map[string]any{{"product_id": 7}}, &cart); code != 200 {
		t.Fatalf("ajout multiple = %d", code)
	}
	if len(cart.Items) != 1 || cart.Items[0].Quantity != 3 || cart.TotalTTC != 36 {
		t.Fatalf("panier = %+v", cart)
	}

	// Modification de quantité, bornes.
	if code := doJSON(t, h, "PATCH", "/api/v1/cart/items/PDT-7D2K8N", tok, map[string]int{"quantity": 5}, &cart); code != 200 || cart.Items[0].Quantity != 5 {
		t.Errorf("modif quantité = %d %+v", code, cart)
	}
	if code := doJSON(t, h, "PATCH", "/api/v1/cart/items/PDT-7D2K8N", tok, map[string]int{"quantity": 100}, nil); code != 400 {
		t.Errorf("quantité 100 = %d, attendu 400", code)
	}
	if code := doJSON(t, h, "POST", "/api/v1/cart/items", tok, map[string]any{"product_id": "PDT-AAAAAA"}, nil); code != 404 {
		t.Errorf("produit inconnu = %d, attendu 404", code)
	}

	// Suppression (quantité 0 puis DELETE d'une ligne absente).
	if code := doJSON(t, h, "PATCH", "/api/v1/cart/items/7", tok, map[string]int{"quantity": 0}, &cart); code != 200 || len(cart.Items) != 0 {
		t.Errorf("quantité 0 = %d %+v", code, cart)
	}
	if code := doJSON(t, h, "DELETE", "/api/v1/cart/items/7", tok, nil, nil); code != 404 {
		t.Errorf("suppression d'une ligne absente = %d, attendu 404", code)
	}
}
