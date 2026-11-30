package bizid

import "testing"

func TestNewFormat(t *testing.T) {
	for _, prefix := range []string{Cart, Order, Product} {
		id, err := New(prefix)
		if err != nil {
			t.Fatal(err)
		}
		if !Valid(id, prefix) {
			t.Errorf("%q n'a pas le format %s-XXXXXX", id, prefix)
		}
	}
}

func TestNewUnique(t *testing.T) {
	seen := make(map[string]bool, 10000)
	for range 10000 {
		id, err := New(Order)
		if err != nil {
			t.Fatal(err)
		}
		if seen[id] {
			t.Fatalf("collision sur %s", id)
		}
		seen[id] = true
	}
}

func TestValid(t *testing.T) {
	cases := map[string]bool{
		"PDT-7D2K8N":  true,
		"PDT-7D2K8":   false, // trop court
		"PDT-7D2K8NN": false, // trop long
		"PDT-0D2K8N":  false, // 0 exclu
		"PDT-ID2K8N":  false, // I exclu
		"CMD-7D2K8N":  false, // mauvais préfixe
		"pdt-7D2K8N":  false,
		"":            false,
	}
	for id, want := range cases {
		if got := Valid(id, Product); got != want {
			t.Errorf("Valid(%q) = %v, attendu %v", id, got, want)
		}
	}
}
