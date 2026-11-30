// Package domain contient les structures métier partagées par le serveur
// (store, httpapi) et les clients (apiclient, TUI), ainsi que les règles
// métier pures (statuts de commande, calcul TTC). Il ne dépend d'aucun
// autre package du projet.
package domain

import "errors"

// Erreurs métier. Le store et les handlers HTTP les renvoient telles quelles ;
// httpapi les traduit en code HTTP + code d'erreur JSON.
var (
	ErrNotFound           = errors.New("ressource introuvable")
	ErrConflict           = errors.New("conflit avec une ressource existante")
	ErrEmailTaken         = errors.New("cet email est déjà utilisé")
	ErrInvalidCredentials = errors.New("email ou mot de passe incorrect")
	ErrNotConfirmed       = errors.New("compte non confirmé : saisissez le code reçu par email")
	ErrInvalidCode        = errors.New("code invalide ou expiré")
	ErrUnauthorized       = errors.New("authentification requise")
	ErrForbidden          = errors.New("accès refusé")
	ErrCartEmpty          = errors.New("le panier est vide")
	ErrInvalidTransition  = errors.New("changement de statut interdit")
	ErrReasonRequired     = errors.New("une raison est obligatoire pour annuler une commande")
	ErrPaymentRefused     = errors.New("paiement refusé par la banque")
	ErrInsufficientFunds  = errors.New("paiement refusé : fonds insuffisants")
)

// ValidationError signale une donnée d'entrée invalide (champ manquant,
// format incorrect…). Elle est traduite en 400 par l'API.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	if e.Field == "" {
		return e.Message
	}
	return e.Field + " : " + e.Message
}

// Invalid construit une ValidationError.
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
