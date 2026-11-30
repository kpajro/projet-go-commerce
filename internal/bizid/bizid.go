// Package bizid génère les identifiants métier lisibles de la forme
// PREFIXE-XXXXXX (ex. BSK-7D2K8N), à partir de crypto/rand.
//
// L'alphabet exclut les caractères ambigus (0/O, 1/I) pour qu'un identifiant
// puisse être dicté ou recopié sans erreur. Avec 32 symboles et 6 caractères,
// il y a 32^6 ≈ 1 milliard de combinaisons par préfixe ; l'unicité finale est
// garantie par la contrainte UNIQUE en base (le store réessaie en cas de collision).
package bizid

import (
	"crypto/rand"
	"fmt"
	"strings"
)

// Alphabet sans caractères ambigus. Sa longueur (32) est une puissance de 2 :
// un octet aléatoire masqué par 31 donne un tirage parfaitement uniforme.
const Alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// Length est le nombre de caractères après le préfixe.
const Length = 6

// Préfixes métier.
const (
	Cart    = "BSK" // panier (basket)
	Order   = "CMD" // commande
	Product = "PDT" // produit
)

// New génère un identifiant pour le préfixe donné, ex. New(bizid.Order) → "CMD-1F2S8B".
func New(prefix string) (string, error) {
	buf := make([]byte, Length)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("bizid: génération aléatoire impossible: %w", err)
	}
	for i, b := range buf {
		buf[i] = Alphabet[b&31]
	}
	return prefix + "-" + string(buf), nil
}

// Valid indique si id a le format PREFIXE-XXXXXX attendu pour ce préfixe.
func Valid(id, prefix string) bool {
	rest, ok := strings.CutPrefix(id, prefix+"-")
	if !ok || len(rest) != Length {
		return false
	}
	for _, r := range rest {
		if !strings.ContainsRune(Alphabet, r) {
			return false
		}
	}
	return true
}
