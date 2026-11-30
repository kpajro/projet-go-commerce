package security

import (
	"strconv"
	"strings"
	"time"

	"github.com/pajro/pgo/internal/domain"
)

// CardInfo est ce que l'on garde d'une carte après validation : la marque,
// les 4 derniers chiffres et l'expiration. Jamais le numéro complet ni le CVC.
type CardInfo struct {
	Number string // numéro nettoyé (chiffres uniquement), à ne jamais stocker
	Brand  string
	Last4  string
	Expiry string // MM/AA
}

// ValidateCard vérifie un numéro de carte (Luhn), une date d'expiration
// (MM/AA ou MM/AAAA, non dépassée) et un CVC (3 chiffres, 4 pour Amex).
func ValidateCard(number, expiry, cvc string, now time.Time) (CardInfo, error) {
	num := strings.NewReplacer(" ", "", "-", "").Replace(number)
	if len(num) < 12 || len(num) > 19 || !allDigits(num) {
		return CardInfo{}, domain.Invalid("card_number", "12 à 19 chiffres attendus")
	}
	if !Luhn(num) {
		return CardInfo{}, domain.Invalid("card_number", "numéro de carte invalide")
	}

	month, year, err := parseExpiry(expiry)
	if err != nil {
		return CardInfo{}, err
	}
	// Une carte expirant en 12/27 est valable jusqu'au 31/12/2027 inclus.
	endOfMonth := time.Date(year, time.Month(month)+1, 1, 0, 0, 0, 0, time.UTC)
	if !now.UTC().Before(endOfMonth) {
		return CardInfo{}, domain.Invalid("expiry", "carte expirée")
	}

	brand := CardBrand(num)
	wantCVC := 3
	if brand == "American Express" {
		wantCVC = 4
	}
	cvc = strings.TrimSpace(cvc)
	if len(cvc) != wantCVC || !allDigits(cvc) {
		return CardInfo{}, domain.Invalid("cvc", strconv.Itoa(wantCVC)+" chiffres attendus")
	}

	return CardInfo{
		Number: num,
		Brand:  brand,
		Last4:  num[len(num)-4:],
		Expiry: twoDigits(month) + "/" + twoDigits(year%100),
	}, nil
}

// Luhn applique l'algorithme de Luhn (clé de contrôle des numéros de carte).
func Luhn(num string) bool {
	sum, double := 0, false
	for i := len(num) - 1; i >= 0; i-- {
		d := int(num[i] - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// CardBrand détecte la marque à partir des premiers chiffres (IIN).
func CardBrand(num string) string {
	prefix := func(n int) int {
		if len(num) < n {
			return -1
		}
		v, _ := strconv.Atoi(num[:n])
		return v
	}
	switch {
	case strings.HasPrefix(num, "4"):
		return "Visa"
	case prefix(2) >= 51 && prefix(2) <= 55, prefix(4) >= 2221 && prefix(4) <= 2720:
		return "Mastercard"
	case prefix(2) == 34 || prefix(2) == 37:
		return "American Express"
	}
	return "Carte"
}

func parseExpiry(s string) (month, year int, err error) {
	invalid := domain.Invalid("expiry", "format MM/AA attendu")
	m, y, ok := strings.Cut(strings.TrimSpace(s), "/")
	if !ok || len(m) != 2 || (len(y) != 2 && len(y) != 4) || !allDigits(m) || !allDigits(y) {
		return 0, 0, invalid
	}
	month, _ = strconv.Atoi(m)
	year, _ = strconv.Atoi(y)
	if month < 1 || month > 12 {
		return 0, 0, invalid
	}
	if len(y) == 2 {
		year += 2000
	}
	return month, year, nil
}

func allDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
