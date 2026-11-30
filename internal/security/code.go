package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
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

// HashCode renvoie l'empreinte SHA-256 (hex) d'un code lié à un email.
// On ne stocke que l'empreinte en base : une fuite de la table users ne
// révèle aucun code valide. Inclure l'email évite que deux comptes ayant tiré
// le même code à 6 chiffres heurtent la contrainte UNIQUE de confirmation_code.
func HashCode(email, code string) string {
	sum := sha256.Sum256([]byte(email + "|" + code))
	return hex.EncodeToString(sum[:])
}
