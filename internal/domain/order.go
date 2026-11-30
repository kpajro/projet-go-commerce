package domain

import (
	"strings"
	"time"
)

// OrderStatus est le statut d'une commande.
type OrderStatus string

const (
	StatusPending   OrderStatus = "pending"
	StatusPaid      OrderStatus = "paid"
	StatusShipped   OrderStatus = "shipped"
	StatusDelivered OrderStatus = "delivered"
	StatusCancelled OrderStatus = "cancelled"
)

// AllStatuses liste les statuts dans l'ordre du cycle de vie.
var AllStatuses = []OrderStatus{StatusPending, StatusPaid, StatusShipped, StatusDelivered, StatusCancelled}

// Machine à statuts :
//
//	pending ──pay──▶ paid ──ship──▶ shipped ──deliver──▶ delivered
//	   │               │
//	   └────cancel─────┴──▶ cancelled (raison obligatoire)
var transitions = map[OrderStatus][]OrderStatus{
	StatusPending: {StatusPaid, StatusCancelled},
	StatusPaid:    {StatusShipped, StatusCancelled},
	StatusShipped: {StatusDelivered},
}

// Valid indique si le statut est connu.
func (s OrderStatus) Valid() bool {
	for _, k := range AllStatuses {
		if s == k {
			return true
		}
	}
	return false
}

// CanTransitionTo indique si le passage de s à next est autorisé.
func (s OrderStatus) CanTransitionTo(next OrderStatus) bool {
	for _, t := range transitions[s] {
		if t == next {
			return true
		}
	}
	return false
}

// Label renvoie le libellé français du statut.
func (s OrderStatus) Label() string {
	switch s {
	case StatusPending:
		return "En attente"
	case StatusPaid:
		return "Payée"
	case StatusShipped:
		return "En cours de livraison"
	case StatusDelivered:
		return "Livrée"
	case StatusCancelled:
		return "Annulée"
	}
	return string(s)
}

// CheckTransition valide un changement de statut, y compris la raison
// obligatoire en cas d'annulation.
func CheckTransition(from, to OrderStatus, reason string) error {
	if !to.Valid() {
		return Invalid("status", "statut inconnu")
	}
	if !from.CanTransitionTo(to) {
		return ErrInvalidTransition
	}
	if to == StatusCancelled && strings.TrimSpace(reason) == "" {
		return ErrReasonRequired
	}
	return nil
}

// OrderLine est une demande de ligne (produit + quantité), utilisée pour
// ajouter au panier ou créer une commande.
type OrderLine struct {
	ProductID int64 `json:"product_id"`
	Quantity  int   `json:"quantity"`
}

// OrderItem est une ligne figée d'une commande : nom et prix sont copiés au
// moment de l'achat, la commande ne change pas si le produit change ensuite.
type OrderItem struct {
	ProductID    *int64  `json:"product_id,omitempty"` // nil si le produit a été supprimé
	BusinessID   string  `json:"business_id"`
	ProductName  string  `json:"product_name"`
	Quantity     int     `json:"quantity"`
	UnitPriceHTC float64 `json:"unit_price_htc"`
	UnitPriceTTC float64 `json:"unit_price_ttc"`
	LineTTC      float64 `json:"line_ttc"`
}

// Statuts d'un paiement.
const (
	PaymentCaptured = "captured"
	PaymentRefused  = "refused"
)

// Payment est un paiement par carte. Le numéro complet n'est jamais stocké.
type Payment struct {
	CardBrand string    `json:"card_brand"`
	CardLast4 string    `json:"card_last4"`
	Expiry    string    `json:"expiry"`
	AmountTTC float64   `json:"amount_ttc"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

// Order est une commande.
type Order struct {
	ID                 int64       `json:"id"`
	BusinessID         string      `json:"business_id"` // CMD-XXXXXX
	UserID             int64       `json:"user_id"`
	UserEmail          string      `json:"user_email,omitempty"`
	Status             OrderStatus `json:"status"`
	CancellationReason string      `json:"cancellation_reason,omitempty"`
	TotalHTC           float64     `json:"total_htc"`
	TotalTTC           float64     `json:"total_ttc"`
	Items              []OrderItem `json:"items"`
	Payment            *Payment    `json:"payment,omitempty"`
	CreatedAt          time.Time   `json:"created_at"`
	UpdatedAt          time.Time   `json:"updated_at"`
}
