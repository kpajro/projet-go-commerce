package client

import "testing"

func TestEuro(t *testing.T) {
	cases := map[float64]string{
		0:       "0,00 €",
		12:      "12,00 €",
		1234.5:  "1 234,50 €",
		1000000: "1 000 000,00 €",
		-3.2:    "-3,20 €",
	}
	for v, want := range cases {
		if got := euro(v); got != want {
			t.Errorf("euro(%v) = %q, attendu %q", v, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	if got := truncate("Clavier mécanique", 8); got != "Clavier…" {
		t.Errorf("truncate = %q", got)
	}
	if got := truncate("court", 10); got != "court" {
		t.Errorf("truncate = %q", got)
	}
}
