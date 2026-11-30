package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
	"github.com/pajro/pgo/internal/store"
)

// fakeUsers est un store.Users en mémoire pour les tests du socle.
type fakeUsers struct {
	store.Users
	byID map[int64]domain.User
}

func (f *fakeUsers) UserByID(_ context.Context, id int64) (domain.User, error) {
	u, ok := f.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

type fakePinger struct{ err error }

func (p fakePinger) PingContext(context.Context) error { return p.err }

func testServer(t *testing.T) (*Server, *security.TokenSigner) {
	t.Helper()
	signer, err := security.NewTokenSigner("secret-de-test-suffisamment-long", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Deps: Deps{
		DB:     fakePinger{},
		Tokens: signer,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Users: &fakeUsers{byID: map[int64]domain.User{
			1: {ID: 1, Email: "client@test.fr", Role: domain.RoleClient, IsConfirmed: true},
			2: {ID: 2, Email: "admin@test.fr", Role: domain.RoleAdmin, IsConfirmed: true},
		}},
		Now: time.Now,
	}}
	return s, signer
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) apiError {
	t.Helper()
	var body errorBody
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("corps d'erreur illisible : %v", err)
	}
	return body.Error
}

func TestHealthz(t *testing.T) {
	s, _ := testServer(t)
	h := New(s.Deps)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Errorf("healthz = %d %s", rec.Code, rec.Body)
	}

	s.DB = fakePinger{err: errors.New("down")}
	rec = httptest.NewRecorder()
	New(s.Deps).ServeHTTP(rec, httptest.NewRequest("GET", "/healthz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("healthz base HS = %d, attendu 503", rec.Code)
	}
}

func TestUnknownRouteIsJSON(t *testing.T) {
	s, _ := testServer(t)
	rec := httptest.NewRecorder()
	New(s.Deps).ServeHTTP(rec, httptest.NewRequest("GET", "/nope", nil))
	if rec.Code != http.StatusNotFound || decodeError(t, rec).Code != "NOT_FOUND" {
		t.Errorf("route inconnue = %d %s", rec.Code, rec.Body)
	}
}

func TestRequireAuthAndAdmin(t *testing.T) {
	s, signer := testServer(t)
	ok := func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, currentUser(r))
	}
	clientTok, _, _ := signer.Sign(1, "client")
	adminTok, _, _ := signer.Sign(2, "admin")
	ghostTok, _, _ := signer.Sign(99, "client")

	cases := []struct {
		name   string
		h      http.HandlerFunc
		header string
		want   int
	}{
		{"sans jeton", s.requireAuth(ok), "", 401},
		{"jeton mal formé", s.requireAuth(ok), "Bearer abc", 401},
		{"pas Bearer", s.requireAuth(ok), "Basic " + clientTok, 401},
		{"utilisateur supprimé", s.requireAuth(ok), "Bearer " + ghostTok, 401},
		{"client authentifié", s.requireAuth(ok), "Bearer " + clientTok, 200},
		{"client sur route admin", s.requireAdmin(ok), "Bearer " + clientTok, 403},
		{"admin sur route admin", s.requireAdmin(ok), "Bearer " + adminTok, 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest("GET", "/x", nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		rec := httptest.NewRecorder()
		c.h(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s : %d, attendu %d (%s)", c.name, rec.Code, c.want, rec.Body)
		}
	}
}

func TestWriteDomainError(t *testing.T) {
	s, _ := testServer(t)
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{domain.Invalid("email", "obligatoire"), 400, "VALIDATION_ERROR"},
		{domain.ErrNotFound, 404, "NOT_FOUND"},
		{domain.ErrEmailTaken, 409, "EMAIL_TAKEN"},
		{domain.ErrCartEmpty, 422, "CART_EMPTY"},
		{domain.ErrInvalidTransition, 422, "INVALID_TRANSITION"},
		{errors.New("boom sql"), 500, "INTERNAL"},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		s.writeDomainError(rec, httptest.NewRequest("GET", "/", nil), c.err)
		got := decodeError(t, rec)
		if rec.Code != c.status || got.Code != c.code {
			t.Errorf("%v → %d %s, attendu %d %s", c.err, rec.Code, got.Code, c.status, c.code)
		}
		if c.status == 500 && strings.Contains(got.Message, "boom") {
			t.Error("le détail d'une erreur interne ne doit pas fuiter au client")
		}
	}
}

func TestRecoverPanics(t *testing.T) {
	s, _ := testServer(t)
	h := s.recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("oups") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 {
		t.Errorf("panique → %d, attendu 500", rec.Code)
	}
}
