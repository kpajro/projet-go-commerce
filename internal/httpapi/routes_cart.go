package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"

	"github.com/pajro/pgo/internal/domain"
)

// registerCartRoutes enregistre les routes du panier (F3). Toutes exigent
// d'être connecté : le panier est lié au compte et persisté en base.
func (s *Server) registerCartRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/cart", s.requireAuth(s.handleGetCart))
	mux.HandleFunc("POST /api/v1/cart/items", s.requireAuth(s.handleAddCartItems))
	mux.HandleFunc("PATCH /api/v1/cart/items/{productId}", s.requireAuth(s.handleSetCartItem))
	mux.HandleFunc("DELETE /api/v1/cart/items/{productId}", s.requireAuth(s.handleRemoveCartItem))
}

// productRef accepte en JSON une référence produit sous forme de chaîne
// ("PDT-7D2K8N" ou "12") ou de nombre (12).
type productRef string

func (p *productRef) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*p = productRef(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*p = productRef(n.String())
	return nil
}

type cartLineRequest struct {
	ProductID productRef `json:"product_id"`
	Quantity  int        `json:"quantity"`
}

// resolveProduct traduit une référence produit en identifiant numérique.
func (s *Server) resolveProduct(r *http.Request, ref string) (int64, error) {
	if ref == "" {
		return 0, domain.Invalid("product_id", "obligatoire")
	}
	p, err := s.Products.ProductByRef(r.Context(), ref)
	if err != nil {
		return 0, err
	}
	return p.ID, nil
}

// GET /api/v1/cart → panier actif avec totaux HT / TVA / TTC.
func (s *Server) handleGetCart(w http.ResponseWriter, r *http.Request) {
	cart, err := s.Carts.ActiveCart(r.Context(), currentUser(r).ID)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cart)
}

// POST /api/v1/cart/items — un objet {product_id, quantity} ou un tableau
// d'objets pour l'ajout multiple. La quantité par défaut est 1.
func (s *Server) handleAddCartItems(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if err := decodeJSON(w, r, &raw); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	var reqs []cartLineRequest
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &reqs); err != nil {
			s.writeDomainError(w, r, domain.Invalid("", "tableau de lignes invalide"))
			return
		}
	} else {
		var one cartLineRequest
		if err := json.Unmarshal(trimmed, &one); err != nil {
			s.writeDomainError(w, r, domain.Invalid("", "ligne invalide"))
			return
		}
		reqs = []cartLineRequest{one}
	}
	if len(reqs) == 0 {
		s.writeDomainError(w, r, domain.Invalid("", "au moins une ligne attendue"))
		return
	}

	lines := make([]domain.OrderLine, 0, len(reqs))
	for _, req := range reqs {
		id, err := s.resolveProduct(r, string(req.ProductID))
		if err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		if req.Quantity == 0 {
			req.Quantity = 1
		}
		if err := domain.ValidateQuantity(req.Quantity); err != nil {
			s.writeDomainError(w, r, err)
			return
		}
		lines = append(lines, domain.OrderLine{ProductID: id, Quantity: req.Quantity})
	}

	cart, err := s.Carts.AddCartItems(r.Context(), currentUser(r).ID, lines)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cart)
}

// PATCH /api/v1/cart/items/{productId} {quantity} — 0 supprime la ligne.
func (s *Server) handleSetCartItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Quantity *int `json:"quantity"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if in.Quantity == nil {
		s.writeDomainError(w, r, domain.Invalid("quantity", "obligatoire"))
		return
	}
	if *in.Quantity != 0 {
		if err := domain.ValidateQuantity(*in.Quantity); err != nil {
			s.writeDomainError(w, r, err)
			return
		}
	}
	id, err := s.resolveProduct(r, r.PathValue("productId"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	cart, err := s.Carts.SetCartItemQuantity(r.Context(), currentUser(r).ID, id, *in.Quantity)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cart)
}

// DELETE /api/v1/cart/items/{productId}
func (s *Server) handleRemoveCartItem(w http.ResponseWriter, r *http.Request) {
	id, err := s.resolveProduct(r, r.PathValue("productId"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	cart, err := s.Carts.RemoveCartItem(r.Context(), currentUser(r).ID, id)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cart)
}
