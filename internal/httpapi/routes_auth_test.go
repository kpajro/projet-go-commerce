package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store"
)

// memUsers est une implémentation en mémoire de store.Users.
type memUsers struct {
	mu     sync.Mutex
	nextID int64
	rows   map[string]*memUser
}

type memUser struct {
	user                 domain.User
	hash, confirm, reset string
	resetExpires         time.Time
}

func newMemUsers() *memUsers { return &memUsers{rows: map[string]*memUser{}} }

func (m *memUsers) CreateUser(_ context.Context, email, hash string, role domain.Role, code string) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.rows[email]; ok {
		return domain.User{}, domain.ErrEmailTaken
	}
	m.nextID++
	u := domain.User{ID: m.nextID, Email: email, Role: role}
	m.rows[email] = &memUser{user: u, hash: hash, confirm: code}
	return u, nil
}

func (m *memUsers) UserByEmail(_ context.Context, email string) (store.UserCredentials, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[email]
	if !ok {
		return store.UserCredentials{}, domain.ErrNotFound
	}
	return store.UserCredentials{User: r.user, PasswordHash: r.hash}, nil
}

func (m *memUsers) UserByID(_ context.Context, id int64) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.rows {
		if r.user.ID == id {
			return r.user, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}

func (m *memUsers) ConfirmUser(_ context.Context, email, code string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[email]
	if !ok || r.user.IsConfirmed || r.confirm != code {
		return domain.ErrInvalidCode
	}
	r.user.IsConfirmed, r.confirm = true, ""
	return nil
}

func (m *memUsers) SetResetCode(_ context.Context, email, code string, exp time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[email]
	if !ok {
		return domain.ErrNotFound
	}
	r.reset, r.resetExpires = code, exp
	return nil
}

func (m *memUsers) ResetPassword(_ context.Context, email, code, hash string, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[email]
	if !ok || r.reset == "" || r.reset != code || !now.Before(r.resetExpires) {
		return domain.ErrInvalidCode
	}
	r.hash, r.reset = hash, ""
	return nil
}

// authTestServer démarre l'API complète avec un store utilisateurs en mémoire.
func authTestServer(t *testing.T) (http.Handler, *memUsers) {
	t.Helper()
	signer, err := security.NewTokenSigner("secret-de-test-suffisamment-long", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	users := newMemUsers()
	h := New(Deps{
		Users:  users,
		Tokens: signer,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Env:    "test",
	})
	return h, users
}

// doJSON envoie une requête JSON et décode la réponse dans out.
func doJSON(t *testing.T, h http.Handler, method, path, token string, body, out any) int {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil {
		_ = json.Unmarshal(rec.Body.Bytes(), out)
	}
	return rec.Code
}

func TestAuthFullFlow(t *testing.T) {
	h, _ := authTestServer(t)
	creds := map[string]string{"email": " Jean@Exemple.fr ", "password": "motdepasse"}

	// Inscription.
	var reg struct {
		User     domain.User `json:"user"`
		DemoCode string      `json:"demo_code"`
	}
	if code := doJSON(t, h, "POST", "/api/v1/auth/register", "", creds, &reg); code != 201 {
		t.Fatalf("register = %d", code)
	}
	if reg.User.Email != "jean@exemple.fr" || reg.User.IsConfirmed || reg.DemoCode == "" {
		t.Fatalf("inscription inattendue : %+v", reg)
	}

	// Email déjà pris.
	var e errorBody
	if code := doJSON(t, h, "POST", "/api/v1/auth/register", "", creds, &e); code != 409 || e.Error.Code != "EMAIL_TAKEN" {
		t.Errorf("doublon = %d %s", code, e.Error.Code)
	}

	// Connexion refusée tant que le compte n'est pas confirmé.
	if code := doJSON(t, h, "POST", "/api/v1/auth/login", "", creds, &e); code != 403 || e.Error.Code != "ACCOUNT_NOT_CONFIRMED" {
		t.Errorf("login non confirmé = %d %s", code, e.Error.Code)
	}

	// Mauvais code puis bon code.
	if code := doJSON(t, h, "POST", "/api/v1/auth/confirm", "", map[string]string{"email": "jean@exemple.fr", "code": "000000x"}, nil); code != 400 {
		t.Errorf("mauvais code = %d", code)
	}
	if code := doJSON(t, h, "POST", "/api/v1/auth/confirm", "", map[string]string{"email": "jean@exemple.fr", "code": reg.DemoCode}, nil); code != 200 {
		t.Fatalf("confirm = %d", code)
	}

	// Mauvais mot de passe, puis connexion.
	bad := map[string]string{"email": "jean@exemple.fr", "password": "pas-le-bon"}
	if code := doJSON(t, h, "POST", "/api/v1/auth/login", "", bad, &e); code != 401 || e.Error.Code != "INVALID_CREDENTIALS" {
		t.Errorf("mauvais mot de passe = %d %s", code, e.Error.Code)
	}
	var login loginResponse
	if code := doJSON(t, h, "POST", "/api/v1/auth/login", "", creds, &login); code != 200 || login.Token == "" {
		t.Fatalf("login = %d", code)
	}

	// Route protégée.
	var me domain.User
	if code := doJSON(t, h, "GET", "/api/v1/me", login.Token, nil, &me); code != 200 || me.Email != "jean@exemple.fr" {
		t.Errorf("me = %d %+v", code, me)
	}
	if code := doJSON(t, h, "GET", "/api/v1/me", "", nil, nil); code != 401 {
		t.Errorf("me sans jeton = %d", code)
	}
}

func TestPasswordReset(t *testing.T) {
	h, users := authTestServer(t)
	hash, _ := security.HashPassword("ancienmotdepasse")
	_, _ = users.CreateUser(context.Background(), "a@b.fr", hash, domain.RoleClient, "")
	users.rows["a@b.fr"].user.IsConfirmed = true

	// Email inconnu : même réponse 200, sans code.
	var unknown messageResponse
	if code := doJSON(t, h, "POST", "/api/v1/auth/password/forgot", "", map[string]string{"email": "inconnu@b.fr"}, &unknown); code != 200 || unknown.DemoCode != "" {
		t.Errorf("forgot inconnu = %d %+v", code, unknown)
	}

	var forgot messageResponse
	if code := doJSON(t, h, "POST", "/api/v1/auth/password/forgot", "", map[string]string{"email": "a@b.fr"}, &forgot); code != 200 || forgot.DemoCode == "" {
		t.Fatalf("forgot = %d %+v", code, forgot)
	}

	reset := map[string]string{"email": "a@b.fr", "code": forgot.DemoCode, "new_password": "nouveaumotdepasse"}
	if code := doJSON(t, h, "POST", "/api/v1/auth/password/reset", "", reset, nil); code != 200 {
		t.Fatalf("reset = %d", code)
	}
	// Le code est à usage unique.
	if code := doJSON(t, h, "POST", "/api/v1/auth/password/reset", "", reset, nil); code != 400 {
		t.Errorf("réutilisation du code = %d, attendu 400", code)
	}
	if code := doJSON(t, h, "POST", "/api/v1/auth/login", "", map[string]string{"email": "a@b.fr", "password": "nouveaumotdepasse"}, nil); code != 200 {
		t.Errorf("login avec le nouveau mot de passe = %d", code)
	}
}

func TestRegisterValidation(t *testing.T) {
	h, _ := authTestServer(t)
	cases := []map[string]string{
		{"email": "pas-un-email", "password": "motdepasse"},
		{"email": "a@b.fr", "password": "court"},
		{},
	}
	for _, c := range cases {
		var e errorBody
		if code := doJSON(t, h, "POST", "/api/v1/auth/register", "", c, &e); code != 400 || e.Error.Code != "VALIDATION_ERROR" {
			t.Errorf("%v → %d %s", c, code, e.Error.Code)
		}
	}
}
