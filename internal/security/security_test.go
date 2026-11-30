package security

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("motdepasse123")
	if err != nil {
		t.Fatal(err)
	}
	if h == "motdepasse123" {
		t.Fatal("le hash ne doit jamais être égal au mot de passe")
	}
	if !CheckPassword(h, "motdepasse123") {
		t.Error("le bon mot de passe doit être accepté")
	}
	if CheckPassword(h, "mauvais") {
		t.Error("un mauvais mot de passe doit être refusé")
	}
	if CheckPasswordOrDummy("", "motdepasse123") {
		t.Error("un hash vide (utilisateur inconnu) doit toujours être refusé")
	}
}

func newSigner(t *testing.T, now time.Time) *TokenSigner {
	t.Helper()
	s, err := NewTokenSigner("un-secret-de-test-assez-long", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now }
	return s
}

func TestTokenRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	s := newSigner(t, now)
	tok, exp, err := s.Sign(42, "client")
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Equal(now.Add(time.Hour)) {
		t.Errorf("expiration = %v", exp)
	}
	c, err := s.Verify(tok)
	if err != nil {
		t.Fatal(err)
	}
	if c.UserID != 42 || c.Role != "client" {
		t.Errorf("claims = %+v", c)
	}
}

func TestTokenTampered(t *testing.T) {
	s := newSigner(t, time.Now())
	tok, _, _ := s.Sign(42, "client")
	// On forge un payload « admin » en gardant l'ancienne signature.
	forged, _, _ := s.Sign(42, "admin")
	payload, _, _ := strings.Cut(forged, ".")
	_, sig, _ := strings.Cut(tok, ".")
	if _, err := s.Verify(payload + "." + sig); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("jeton falsifié accepté : %v", err)
	}
	for _, bad := range []string{"", "abc", "abc.", ".abc", "a.b.c"} {
		if _, err := s.Verify(bad); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Verify(%q) = %v, attendu ErrInvalidToken", bad, err)
		}
	}
	other, _ := NewTokenSigner("un-autre-secret-tout-aussi-long", time.Hour)
	if _, err := other.Verify(tok); !errors.Is(err, ErrInvalidToken) {
		t.Error("un jeton signé avec un autre secret doit être refusé")
	}
}

func TestTokenExpired(t *testing.T) {
	now := time.Now()
	s := newSigner(t, now)
	tok, _, _ := s.Sign(1, "client")
	s.now = func() time.Time { return now.Add(2 * time.Hour) }
	if _, err := s.Verify(tok); !errors.Is(err, ErrExpiredToken) {
		t.Errorf("attendu ErrExpiredToken, obtenu %v", err)
	}
}

func TestShortSecretRefused(t *testing.T) {
	if _, err := NewTokenSigner("court", time.Hour); err == nil {
		t.Error("un secret trop court doit être refusé")
	}
}

func TestNewCode(t *testing.T) {
	c, err := NewCode()
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != CodeLength || !allDigits(c) {
		t.Errorf("code %q : 6 chiffres attendus", c)
	}
}

func TestValidateCard(t *testing.T) {
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	info, err := ValidateCard("4242 4242 4242 4242", "12/27", "123", now)
	if err != nil {
		t.Fatal(err)
	}
	if info.Brand != "Visa" || info.Last4 != "4242" || info.Expiry != "12/27" {
		t.Errorf("info = %+v", info)
	}
	if _, err := ValidateCard("5555555555554444", "12/2026", "123", now); err != nil {
		t.Errorf("Mastercard expirant ce mois-ci refusée : %v", err)
	}
	if _, err := ValidateCard("378282246310005", "01/30", "1234", now); err != nil {
		t.Errorf("Amex avec CVC à 4 chiffres refusée : %v", err)
	}

	bad := []struct{ num, exp, cvc string }{
		{"4242 4242 4242 4241", "12/27", "123"}, // Luhn
		{"4242", "12/27", "123"},                // trop court
		{"4242 4242 4242 424a", "12/27", "123"}, // lettre
		{"4242424242424242", "11/26", "123"},    // expirée
		{"4242424242424242", "13/27", "123"},    // mois invalide
		{"4242424242424242", "1227", "123"},     // format
		{"4242424242424242", "12/27", "12"},     // CVC court
		{"378282246310005", "01/30", "123"},     // Amex : 4 chiffres
	}
	for _, b := range bad {
		if _, err := ValidateCard(b.num, b.exp, b.cvc, now); err == nil {
			t.Errorf("carte %+v acceptée à tort", b)
		}
	}
}

func TestCardBrand(t *testing.T) {
	cases := map[string]string{
		"4242424242424242": "Visa",
		"5105105105105100": "Mastercard",
		"2223003122003222": "Mastercard",
		"371449635398431":  "American Express",
		"6011111111111117": "Carte",
	}
	for num, want := range cases {
		if got := CardBrand(num); got != want {
			t.Errorf("CardBrand(%s) = %s, attendu %s", num, got, want)
		}
	}
}
