// Package security regroupe les primitives de sécurité : hachage des mots de
// passe (bcrypt), jetons de session signés (HMAC-SHA256), codes à usage
// unique et validation des cartes bancaires (Luhn, expiration, CVC).
package security

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// BcryptCost est le coût bcrypt (2^12 itérations, ~250 ms) : assez lent pour
// freiner une attaque par force brute, assez rapide pour une connexion.
const BcryptCost = 12

// HashPassword hache un mot de passe avec bcrypt (sel aléatoire inclus).
func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), BcryptCost)
	if err != nil {
		return "", fmt.Errorf("security: hachage impossible: %w", err)
	}
	return string(h), nil
}

// CheckPassword compare un mot de passe à son hash bcrypt (en temps constant).
func CheckPassword(hash, plain string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
	return err == nil
}

// dummyHash sert à CheckPasswordOrDummy : comparer contre un hash factice
// quand l'utilisateur n'existe pas garde un temps de réponse identique, ce
// qui empêche de deviner quels emails sont inscrits.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password"), BcryptCost)

// CheckPasswordOrDummy fait une comparaison bcrypt même si hash est vide.
func CheckPasswordOrDummy(hash, plain string) bool {
	if hash == "" {
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(plain))
		return false
	}
	return CheckPassword(hash, plain)
}
