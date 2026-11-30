package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/pajro/pgo/internal/domain"
	"github.com/pajro/pgo/internal/security"
)

// registerOrderRoutes enregistre les routes commandes et paiement (F4, F5).
func (s *Server) registerOrderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/orders", s.requireAuth(s.handleCheckout))
	mux.HandleFunc("GET /api/v1/orders", s.requireAuth(s.handleMyOrders))
	mux.HandleFunc("GET /api/v1/orders/{id}", s.requireAuth(s.handleMyOrder))
	mux.HandleFunc("POST /api/v1/orders/{id}/pay", s.requireAuth(s.handlePayOrder))
	mux.HandleFunc("POST /api/v1/orders/{id}/cancel", s.requireAuth(s.handleCancelOrder))
}

// Cartes de démonstration du paiement simulé (aucun prestataire réel).
const (
	cardRefused           = "4000000000000002" // refusée par la banque
	cardInsufficientFunds = "4000000000009995" // fonds insuffisants
)

// simulateCharge décide du sort d'un paiement. Toute carte valide est
// acceptée, sauf les deux numéros de démonstration ci-dessus.
func simulateCharge(card security.CardInfo) error {
	switch card.Number {
	case cardRefused:
		return domain.ErrPaymentRefused
	case cardInsufficientFunds:
		return domain.ErrInsufficientFunds
	}
	return nil
}

// POST /api/v1/orders → crée la commande (CMD-…, « pending ») depuis le
// panier, qui est vidé. 422 CART_EMPTY si le panier est vide.
func (s *Server) handleCheckout(w http.ResponseWriter, r *http.Request) {
	order, err := s.Orders.CreateOrderFromCart(r.Context(), currentUser(r).ID)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, order)
}

// GET /api/v1/orders → commandes de l'utilisateur, la plus récente d'abord.
func (s *Server) handleMyOrders(w http.ResponseWriter, r *http.Request) {
	orders, err := s.Orders.OrdersByUser(r.Context(), currentUser(r).ID)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, orders)
}

// GET /api/v1/orders/{id} — CMD-XXXXXX ou id ; 404 si la commande est à un autre client.
func (s *Server) handleMyOrder(w http.ResponseWriter, r *http.Request) {
	order, err := s.Orders.OrderForUser(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// POST /api/v1/orders/{id}/pay {card_number, expiry, cvc}
//
// Seuls la marque, les 4 derniers chiffres et l'expiration sont enregistrés ;
// le numéro complet et le CVC ne quittent jamais ce handler. Un paiement
// refusé est tout de même tracé (statut « refused »), la commande reste en
// attente et peut être repayée.
func (s *Server) handlePayOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CardNumber string `json:"card_number"`
		Expiry     string `json:"expiry"`
		CVC        string `json:"cvc"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	card, err := security.ValidateCard(in.CardNumber, in.Expiry, in.CVC, s.Now())
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}

	order, err := s.Orders.OrderForUser(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if order.Status != domain.StatusPending {
		s.writeDomainError(w, r, domain.ErrInvalidTransition)
		return
	}

	chargeErr := simulateCharge(card)
	payment := domain.Payment{
		CardBrand: card.Brand,
		CardLast4: card.Last4,
		Expiry:    card.Expiry,
		Status:    domain.PaymentCaptured,
	}
	if chargeErr != nil {
		payment.Status = domain.PaymentRefused
	}

	order, err = s.Orders.RecordPayment(r.Context(), order.ID, payment)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if chargeErr != nil {
		s.writeDomainError(w, r, chargeErr)
		return
	}
	writeJSON(w, http.StatusOK, order)
}

// POST /api/v1/orders/{id}/cancel {reason} — raison obligatoire ; seules les
// commandes en attente ou payées (pas encore expédiées) peuvent être annulées.
func (s *Server) handleCancelOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if strings.TrimSpace(in.Reason) == "" {
		s.writeDomainError(w, r, domain.ErrReasonRequired)
		return
	}
	order, err := s.Orders.OrderForUser(r.Context(), currentUser(r).ID, r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	updated, err := s.Orders.UpdateOrderStatus(r.Context(), order.ID, domain.StatusCancelled, in.Reason)
	if errors.Is(err, domain.ErrInvalidTransition) {
		writeError(w, http.StatusUnprocessableEntity, "INVALID_TRANSITION",
			"cette commande ne peut plus être annulée (statut : "+order.Status.Label()+")")
		return
	}
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}
