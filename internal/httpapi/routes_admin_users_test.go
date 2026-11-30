package httpapi

import (
	"context"
	"strconv"
	"testing"

	"github.com/pajro/pgo/internal/domain"
)

// memUsers implémente aussi store.AdminUsers pour les tests.

func (m *memUsers) ListUsers(context.Context) ([]domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []domain.User{}
	for _, r := range m.rows {
		out = append(out, r.user)
	}
	return out, nil
}

func (m *memUsers) AdminCreateUser(ctx context.Context, email, hash string, role domain.Role, confirmed bool) (domain.User, error) {
	u, err := m.CreateUser(ctx, email, hash, role, "")
	if err != nil {
		return u, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[email].user.IsConfirmed = confirmed
	return m.rows[email].user, nil
}

func (m *memUsers) byID(id int64) *memUser {
	for _, r := range m.rows {
		if r.user.ID == id {
			return r
		}
	}
	return nil
}

func (m *memUsers) UpdateUser(_ context.Context, id int64, email *string, role *domain.Role) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID(id)
	if r == nil {
		return domain.User{}, domain.ErrNotFound
	}
	if email != nil {
		delete(m.rows, r.user.Email)
		r.user.Email = *email
		m.rows[*email] = r
	}
	if role != nil {
		r.user.Role = *role
	}
	return r.user, nil
}

// hasOrders simule la contrainte de clé étrangère sur les commandes.
var hasOrders = map[string]bool{"client@test.fr": true}

func (m *memUsers) DeleteUser(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID(id)
	if r == nil {
		return domain.ErrNotFound
	}
	if hasOrders[r.user.Email] {
		return domain.ErrUserHasOrders
	}
	delete(m.rows, r.user.Email)
	return nil
}

func (m *memUsers) ForceConfirmUser(_ context.Context, id int64) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID(id)
	if r == nil {
		return domain.User{}, domain.ErrNotFound
	}
	r.user.IsConfirmed = true
	return r.user, nil
}

func init() {
	prev := extendAdminDeps
	extendAdminDeps = func(d *Deps, users *memUsers) {
		prev(d, users)
		d.AdminUsers = users
	}
}

func TestAdminUsers(t *testing.T) {
	f := newAdminFixture(t)
	var u domain.User
	var e errorBody

	if code := doJSON(t, f.h, "POST", "/api/v1/admin/users", f.admin,
		map[string]any{"email": "Nouveau@Test.fr", "password": "motdepasse", "role": "client"}, &u); code != 201 {
		t.Fatalf("création = %d", code)
	}
	if u.Email != "nouveau@test.fr" || u.IsConfirmed {
		t.Errorf("compte créé = %+v", u)
	}
	if code := doJSON(t, f.h, "POST", "/api/v1/admin/users", f.admin,
		map[string]any{"email": "x@test.fr", "password": "motdepasse", "role": "root"}, &e); code != 400 {
		t.Errorf("rôle inconnu = %d", code)
	}
	if code := doJSON(t, f.h, "POST", "/api/v1/admin/users", f.admin,
		map[string]any{"email": "nouveau@test.fr", "password": "motdepasse"}, &e); code != 409 {
		t.Errorf("email en double = %d", code)
	}

	id := formatInt(u.ID)
	if code := doJSON(t, f.h, "POST", "/api/v1/admin/users/"+id+"/confirm", f.admin, nil, &u); code != 200 || !u.IsConfirmed {
		t.Errorf("confirmation = %d %+v", code, u)
	}
	if code := doJSON(t, f.h, "PATCH", "/api/v1/admin/users/"+id, f.admin, map[string]any{"role": "admin"}, &u); code != 200 || u.Role != domain.RoleAdmin {
		t.Errorf("changement de rôle = %d %+v", code, u)
	}
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/users/"+id, f.admin, nil, nil); code != 204 {
		t.Errorf("suppression = %d", code)
	}

	var list []domain.User
	if code := doJSON(t, f.h, "GET", "/api/v1/admin/users", f.admin, nil, &list); code != 200 || len(list) != 2 {
		t.Errorf("liste = %d (%d comptes)", code, len(list))
	}
}

func TestAdminUserGuards(t *testing.T) {
	f := newAdminFixture(t)
	var e errorBody
	admin, _ := f.users.UserByEmail(context.Background(), "admin@test.fr")
	client, _ := f.users.UserByEmail(context.Background(), "client@test.fr")

	// Un admin ne peut ni se supprimer ni se retirer le rôle admin.
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/users/"+formatInt(admin.User.ID), f.admin, nil, &e); code != 422 || e.Error.Code != "SELF_ACTION" {
		t.Errorf("auto-suppression = %d %s", code, e.Error.Code)
	}
	if code := doJSON(t, f.h, "PATCH", "/api/v1/admin/users/"+formatInt(admin.User.ID), f.admin, map[string]any{"role": "client"}, &e); code != 422 {
		t.Errorf("auto-rétrogradation = %d", code)
	}
	// Un client avec des commandes ne peut pas être supprimé.
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/users/"+formatInt(client.User.ID), f.admin, nil, &e); code != 409 || e.Error.Code != "USER_HAS_ORDERS" {
		t.Errorf("suppression avec commandes = %d %s", code, e.Error.Code)
	}
	if code := doJSON(t, f.h, "DELETE", "/api/v1/admin/users/abc", f.admin, nil, nil); code != 400 {
		t.Errorf("id invalide = %d", code)
	}
}

func formatInt(v int64) string { return strconv.FormatInt(v, 10) }
