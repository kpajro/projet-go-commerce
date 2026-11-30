package httpapi

import (
	"context"
	"fmt"
	"testing"

	"github.com/pajro/pgo/internal/domain"
)

// Méthodes admin de memOrders (voir routes_orders_test.go).

func (m *memOrders) CreateOrder(_ context.Context, userID int64, lines []domain.OrderLine) (domain.Order, error) {
	if len(lines) == 0 {
		return domain.Order{}, domain.ErrCartEmpty
	}
	o := &domain.Order{
		ID: int64(len(m.orders) + 1), BusinessID: fmt.Sprintf("CMD-ADM%03d", len(m.orders)+1),
		UserID: userID, Status: domain.StatusPending,
	}
	for _, l := range lines {
		o.TotalHTC += 10 * float64(l.Quantity)
	}
	o.TotalTTC = domain.TTC(o.TotalHTC)
	m.orders = append(m.orders, o)
	return *o, nil
}

func (m *memOrders) OrderByRef(_ context.Context, ref string) (domain.Order, error) {
	o, err := m.find(0, ref)
	if err != nil {
		return domain.Order{}, err
	}
	return *o, nil
}

func (m *memOrders) AllOrders(context.Context) ([]domain.Order, error) {
	out := []domain.Order{}
	for _, o := range m.orders {
		out = append(out, *o)
	}
	return out, nil
}

type fakeStats struct{}

func (fakeStats) Stats(context.Context) (domain.Stats, error) {
	return domain.Stats{Users: 2, Orders: 1, Revenue: 42}, nil
}

var adminOrders *memOrders

func init() {
	prev := extendAdminDeps
	extendAdminDeps = func(d *Deps, users *memUsers) {
		prev(d, users)
		adminOrders = &memOrders{carts: &memCarts{items: map[int64]map[int64]int{}}}
		d.Orders = adminOrders
		d.AdminStats = fakeStats{}
	}
}

func TestAdminOrders(t *testing.T) {
	f := newAdminFixture(t)
	client, _ := f.users.UserByEmail(context.Background(), "client@test.fr")
	var o domain.Order
	var e errorBody

	// Création pour un client (produit par ID métier, quantité par défaut 1).
	body := map[string]any{"user_id": client.User.ID, "items": []map[string]any{{"product_id": "PDT-7D2K8N", "quantity": 2}, {"product_id": 7}}}
	if code := doJSON(t, f.h, "POST", "/api/v1/admin/orders", f.admin, body, &o); code != 201 || o.Status != domain.StatusPending {
		t.Fatalf("création = %d %+v", code, o)
	}
	for _, bad := range []map[string]any{
		{"user_id": 999, "items": []map[string]any{{"product_id": 7}}}, // client inconnu
		{"user_id": client.User.ID, "items": []map[string]any{{"product_id": "PDT-AAAAAA"}}},
	} {
		if code := doJSON(t, f.h, "POST", "/api/v1/admin/orders", f.admin, bad, &e); code != 404 {
			t.Errorf("%v → %d, attendu 404", bad, code)
		}
	}
	if code := doJSON(t, f.h, "POST", "/api/v1/admin/orders", f.admin, map[string]any{"user_id": client.User.ID}, &e); code != 400 {
		t.Errorf("sans produit = %d, attendu 400", code)
	}

	// Cycle de vie complet, transitions contrôlées.
	url := "/api/v1/admin/orders/" + o.BusinessID + "/status"
	if code := doJSON(t, f.h, "PATCH", url, f.admin, map[string]string{"status": "shipped"}, &e); code != 422 {
		t.Errorf("pending → shipped = %d, attendu 422", code)
	}
	for _, st := range []string{"paid", "shipped", "delivered"} {
		if code := doJSON(t, f.h, "PATCH", url, f.admin, map[string]string{"status": st}, &o); code != 200 || string(o.Status) != st {
			t.Errorf("→ %s = %d %+v", st, code, o)
		}
	}

	// Annulation : raison obligatoire.
	doJSON(t, f.h, "POST", "/api/v1/admin/orders", f.admin, body, &o)
	url = "/api/v1/admin/orders/" + o.BusinessID + "/status"
	if code := doJSON(t, f.h, "PATCH", url, f.admin, map[string]string{"status": "cancelled"}, &e); code != 400 || e.Error.Code != "REASON_REQUIRED" {
		t.Errorf("annulation sans raison = %d %s", code, e.Error.Code)
	}
	if code := doJSON(t, f.h, "PATCH", url, f.admin, map[string]string{"status": "cancelled", "reason": "rupture"}, &o); code != 200 || o.CancellationReason != "rupture" {
		t.Errorf("annulation = %d %+v", code, o)
	}

	var list []domain.Order
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/orders?status=cancelled", f.admin, nil, &list); code != 200 || len(list) != 1 {
		t.Errorf("filtre par statut = %d (%d commandes)", code, len(list))
	}
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/orders?status=perdu", f.admin, nil, nil); code != 400 {
		t.Errorf("statut inconnu = %d", code)
	}

	var st domain.Stats
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/stats", f.admin, nil, &st); code != 200 || st.Revenue != 42 {
		t.Errorf("stats = %d %+v", code, st)
	}
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/stats", f.client, nil, nil); code != 403 {
		t.Errorf("stats par un client = %d, attendu 403", code)
	}
}
