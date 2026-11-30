package client

import (
	"strconv"
	"strings"
)

// euro formate un montant à la française : 1234.5 → « 1 234,50 € ».
func euro(v float64) string {
	s := strconv.FormatFloat(v, 'f', 2, 64)
	intPart, dec, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(intPart, "-")
	intPart = strings.TrimPrefix(intPart, "-")

	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteRune(' ') // espace fine insécable
		}
		b.WriteRune(r)
	}
	out := b.String() + "," + dec + " €"
	if neg {
		out = "-" + out
	}
	return out
}

// truncate coupe s à n caractères visibles en ajoutant « … ».
func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(r[:n-1]) + "…"
}
