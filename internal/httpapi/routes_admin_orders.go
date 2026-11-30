package httpapi

import (
	"net/http"

	"github.com/pajro/pgo/internal/domain"
)

// registerAdminOrderRoutes : gestion des commandes (F6) et tableau de bord.
func (s *Server) registerAdminOrderRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/stats", s.requireAdmin(s.handleAdminStats))
	mux.HandleFunc("GET /api/v1/admin/orders", s.requireAdmin(s.handleAdminListOrders))
	mux.HandleFunc("POST /api/v1/admin/orders", s.requireAdmin(s.handleAdminCreateOrder))
	mux.HandleFunc("GET /api/v1/admin/orders/{id}", s.requireAdmin(s.handleAdminGetOrder))
	mux.HandleFunc("PATCH /api/v1/admin/orders/{id}/status", s.requireAdmin(s.handleAdminOrderStatus))
}

// GET /api/v1/admin/stats → indicateurs du tableau de bord.
func (s *Server) handleAdminStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.AdminStats.Stats(r.Context())
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// GET /api/v1/admin/orders?status=… → toutes les commandes (filtre optionnel).
func (s *Server) handleAdminListOrders(w http.ResponseWriter, r *http.Request) {
	status := domain.OrderStatus(r.URL.Query().Get("status"))
	if status != "" && !status.Valid() {
		s.writeDomainError(w, r, domain.Invalid("status", "statut inconnu"))
		return
	}
	orders, err := s.Orders.AllOrders(r.Context())
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if status != "" {
		filtered := []domain.Order{}
		for _, o := range orders {
			if o.Status == status {
				filtered = append(filtered, o)
			}
		}
		orders = filtered
	}
	writeJSON(w, http.StatusOK, orders)
}

// GET /api/v1/admin/orders/{id} — CMD-… ou id.
func (s *Server) handleAdminGetOrder(w http.ResponseWriter, r *http.Request) {
	o, err := s.Orders.OrderByRef(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// POST /api/v1/admin/orders {user_id, items:[{product_id, quantity}]} → 201
// Crée une commande « en attente » pour un client (le client la paiera).
func (s *Server) handleAdminCreateOrder(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID int64             `json:"user_id"`
		Items  []cartLineRequest `json:"items"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if in.UserID <= 0 {
		s.writeDomainError(w, r, domain.Invalid("user_id", "obligatoire"))
		return
	}
	if len(in.Items) == 0 {
		s.writeDomainError(w, r, domain.Invalid("items", "au moins un produit"))
		return
	}
	if _, err := s.Users.UserByID(r.Context(), in.UserID); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	lines := make([]domain.OrderLine, 0, len(in.Items))
	for _, it := range in.Items {
		id, err := s.resolveProduct(r, string(it.ProductID))
		if err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		if it.Quantity == 0 {
			it.Quantity = 1
		}
		if err := domain.ValidateQuantity(it.Quantity); err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		lines = append(lines, domain.OrderLine{ProductID: id, Quantity: it.Quantity})
	}
	o, err := s.Orders.CreateOrder(r.Context(), in.UserID, lines)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	s.Logger.Info("commande créée par un admin", "admin", currentUser(r).Email, "commande", o.BusinessID, "client", o.UserEmail)
	writeJSON(w, http.StatusCreated, o)
}

// PATCH /api/v1/admin/orders/{id}/status {status, reason}
// Transitions contrôlées par la machine à statuts (422 si interdite,
// raison obligatoire pour « cancelled »).
func (s *Server) handleAdminOrderStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status domain.OrderStatus `json:"status"`
		Reason string             `json:"reason"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	o, err := s.Orders.OrderByRef(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	updated, err := s.Orders.UpdateOrderStatus(r.Context(), o.ID, in.Status, in.Reason)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	s.Logger.Info("statut de commande modifié", "admin", currentUser(r).Email,
		"commande", o.BusinessID, "de", o.Status, "vers", updated.Status)
	writeJSON(w, http.StatusOK, updated)
}
