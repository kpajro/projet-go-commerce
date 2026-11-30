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

// memAdminProducts est un store.AdminProducts en mémoire.
type memAdminProducts struct {
	products map[int64]domain.Product
}

func (m *memAdminProducts) CreateProduct(_ context.Context, p domain.ProductPatch) (domain.Product, error) {
	id := int64(len(m.products) + 100)
	out := domain.Product{ID: id, BusinessID: "PDT-NEW222", Name: *p.Name, PriceHTC: *p.PriceHTC, PriceTTC: domain.TTC(*p.PriceHTC)}
	if p.Category != nil {
		out.Category = *p.Category
	}
	m.products[id] = out
	return out, nil
}

func (m *memAdminProducts) UpdateProduct(_ context.Context, id int64, p domain.ProductPatch) (domain.Product, error) {
	out, ok := m.products[id]
	if !ok {
		return domain.Product{}, domain.ErrNotFound
	}
	if p.Name != nil {
		out.Name = *p.Name
	}
	if p.PriceHTC != nil {
		out.PriceHTC = *p.PriceHTC
	}
	m.products[id] = out
	return out, nil
}

func (m *memAdminProducts) DeleteProduct(_ context.Context, id int64) error {
	if _, ok := m.products[id]; !ok {
		return domain.ErrNotFound
	}
	delete(m.products, id)
	return nil
}

type adminFixture struct {
	h             http.Handler
	admin, client string
	users         *memUsers
	products      *memAdminProducts
}

func newAdminFixture(t *testing.T) adminFixture {
	t.Helper()
	signer, _ := security.NewTokenSigner("secret-de-test-suffisamment-long", time.Hour)
	users := newMemUsers()
	a, _ := users.CreateUser(context.Background(), "admin@test.fr", "", domain.RoleAdmin, "")
	c, _ := users.CreateUser(context.Background(), "client@test.fr", "", domain.RoleClient, "")
	ta, _, _ := signer.Sign(a.ID, "admin")
	tc, _, _ := signer.Sign(c.ID, "client")
	products := &memAdminProducts{products: map[int64]domain.Product{
		7: {ID: 7, BusinessID: "PDT-7D2K8N", Name: "Clavier", PriceHTC: 10},
	}}
	deps := Deps{
		Users: users, Products: &fakeProducts{}, AdminProducts: products,
		Tokens: signer, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	extendAdminDeps(&deps, users)
	return adminFixture{h: New(deps), admin: ta, client: tc, users: users, products: products}
}

// extendAdminDeps permet aux autres fichiers de test d'ajouter leurs faux stores.
var extendAdminDeps = func(*Deps, *memUsers) {}

func TestAdminRoutesRequireAdmin(t *testing.T) {
	f := newAdminFixture(t)
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/products", "", nil, nil); code != 401 {
		t.Errorf("sans jeton = %d, attendu 401", code)
	}
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/products", f.client, nil, nil); code != 403 {
		t.Errorf("compte client = %d, attendu 403", code)
	}
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/products", f.admin, nil, nil); code != 200 {
		t.Errorf("admin = %d, attendu 200", code)
	}
}

func TestAdminProducts(t *testing.T) {
	f := newAdminFixture(t)
	var p domain.Product

	if code := doJSON(t, f.h, "POST", "/api/v1/admin/products", f.admin,
		map[string]any{"name": "  Souris  ", "price_htc": 19.999, "category": " Informatique "}, &p); code != 201 {
		t.Fatalf("création = %d", code)
	}
	if p.Name != "Souris" || p.PriceHTC != 20 || p.Category != "informatique" {
		t.Errorf("produit créé = %+v", p)
	}

	var e errorBody
	for _, bad := range []map[string]any{
		{"price_htc": 10},              // nom manquant
		{"name": "X"},                  // prix manquant
		{"name": "X", "price_htc": -1}, // prix négatif
		{"name": "X", "price_htc": 1, "stock": -2},
	} {
		if code := doJSON(t, f.h, "POST", "/api/v1/admin/products", f.admin, bad, &e); code != 400 {
			t.Errorf("%v → %d, attendu 400", bad, code)
		}
	}

	if code := doJSON(t, f.h, "PATCH", "/api/v1/admin/products/PDT-7D2K8N", f.admin, map[string]any{"price_htc": 12.5}, &p); code != 200 || p.PriceHTC != 12.5 || p.Name != "Clavier" {
		t.Errorf("modification = %d %+v", code, p)
	}
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/products/7", f.admin, nil, nil); code != 204 {
		t.Errorf("suppression = %d", code)
	}
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/products/PDT-AAAAAA", f.admin, nil, nil); code != 404 {
		t.Errorf("suppression d'un produit inconnu = %d", code)
	}
}
