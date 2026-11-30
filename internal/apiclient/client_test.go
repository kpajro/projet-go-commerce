package apiclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoDecodesAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"error":{"code":"CART_EMPTY","message":"le panier est vide"}}`))
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.SetToken("tok")
	err := c.do(context.Background(), "GET", "/x", nil, nil, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 422 || apiErr.Message != "le panier est vide" {
		t.Fatalf("erreur = %#v", err)
	}
	if !IsCode(err, "CART_EMPTY") {
		t.Error("IsCode devrait reconnaître CART_EMPTY")
	}
}

func TestHealthAndUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	c := New(srv.URL + "/")
	status, err := c.Health(context.Background())
	if err != nil || status != "ok" {
		t.Fatalf("Health = %q, %v", status, err)
	}
	srv.Close()
	if _, err := c.Health(context.Background()); !errors.Is(err, ErrUnreachable) {
		t.Errorf("serveur arrêté : attendu ErrUnreachable, obtenu %v", err)
	}
}
