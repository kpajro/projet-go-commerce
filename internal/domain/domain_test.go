package domain

import (
	"errors"
	"testing"
)

func TestTTC(t *testing.T) {
	cases := map[float64]float64{0: 0, 10: 12, 19.99: 23.99, 0.05: 0.06}
	for htc, want := range cases {
		if got := TTC(htc); got != want {
			t.Errorf("TTC(%v) = %v, attendu %v", htc, got, want)
		}
	}
}

func TestCartComputeTotals(t *testing.T) {
	c := Cart{Items: []CartItem{
		{UnitPriceHTC: 10, Quantity: 2},    // 12.00 × 2 = 24.00
		{UnitPriceHTC: 19.99, Quantity: 3}, // 23.99 × 3 = 71.97
	}}
	c.ComputeTotals()
	if c.TotalTTC != 95.97 {
		t.Errorf("TotalTTC = %v, attendu 95.97", c.TotalTTC)
	}
	if c.TotalHTC != 79.97 {
		t.Errorf("TotalHTC = %v, attendu 79.97", c.TotalHTC)
	}
	if c.ItemCount != 5 {
		t.Errorf("ItemCount = %d, attendu 5", c.ItemCount)
	}
	if c.Items[1].LineTTC != 71.97 {
		t.Errorf("LineTTC = %v, attendu 71.97", c.Items[1].LineTTC)
	}
}

func TestEmptyCartHasNonNilItems(t *testing.T) {
	var c Cart
	c.ComputeTotals()
	if c.Items == nil {
		t.Fatal("Items doit être une liste vide, pas nil (JSON [] au lieu de null)")
	}
}

func TestCheckTransition(t *testing.T) {
	cases := []struct {
		from, to OrderStatus
		reason   string
		want     error
	}{
		{StatusPending, StatusPaid, "", nil},
		{StatusPaid, StatusShipped, "", nil},
		{StatusShipped, StatusDelivered, "", nil},
		{StatusPending, StatusCancelled, "client absent", nil},
		{StatusPaid, StatusCancelled, "rupture", nil},
		{StatusPending, StatusCancelled, "  ", ErrReasonRequired},
		{StatusPending, StatusShipped, "", ErrInvalidTransition},
		{StatusDelivered, StatusCancelled, "x", ErrInvalidTransition},
		{StatusCancelled, StatusPaid, "", ErrInvalidTransition},
		{StatusShipped, StatusCancelled, "x", ErrInvalidTransition},
	}
	for _, c := range cases {
		if err := CheckTransition(c.from, c.to, c.reason); !errors.Is(err, c.want) {
			t.Errorf("%s → %s : erreur %v, attendu %v", c.from, c.to, err, c.want)
		}
	}
	var verr *ValidationError
	if err := CheckTransition(StatusPending, "lost", ""); !errors.As(err, &verr) {
		t.Errorf("statut inconnu : attendu une ValidationError, obtenu %v", err)
	}
}

func TestValidateEmail(t *testing.T) {
	for _, ok := range []string{"a@b.fr", "jean.dupont@exemple.com"} {
		if err := ValidateEmail(ok); err != nil {
			t.Errorf("%q devrait être valide : %v", ok, err)
		}
	}
	for _, ko := range []string{"", "abc", "a@b", "Jean <a@b.fr>"} {
		if err := ValidateEmail(ko); err == nil {
			t.Errorf("%q devrait être invalide", ko)
		}
	}
}

func TestProductFilterNormalize(t *testing.T) {
	f := ProductFilter{Limit: 1000}
	if err := f.Normalize(); err != nil {
		t.Fatal(err)
	}
	if f.Page != 1 || f.Limit != MaxPageSize || f.Sort != SortName {
		t.Errorf("valeurs par défaut incorrectes : %+v", f)
	}
	neg := -1.0
	bad := ProductFilter{PriceMin: &neg}
	if err := bad.Normalize(); err == nil {
		t.Error("un prix négatif doit être refusé")
	}
	if err := (&ProductFilter{Sort: "random"}).Normalize(); err == nil {
		t.Error("un tri inconnu doit être refusé")
	}
}
