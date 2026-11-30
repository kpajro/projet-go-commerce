package security

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// CodeLength est la longueur des codes de confirmation et de réinitialisation.
const CodeLength = 6

// NewCode génère un code numérique à 6 chiffres (crypto/rand), envoyé
// « par email » (simulé : journalisé par le serveur) à l'utilisateur.
func NewCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("security: génération du code impossible: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}
