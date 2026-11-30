package httpapi

import (
	"net/http"

	"github.com/pajro/pgo/internal/domain"
)

// registerAdminProductRoutes : gestion du catalogue (F8).
func (s *Server) registerAdminProductRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/admin/products", s.requireAdmin(s.handleSearchProducts))
	mux.HandleFunc("POST /api/v1/admin/products", s.requireAdmin(s.handleAdminCreateProduct))
	mux.HandleFunc("PATCH /api/v1/admin/products/{id}", s.requireAdmin(s.handleAdminUpdateProduct))
	mux.HandleFunc("DELETE /api/v1/admin/products/{id}", s.requireAdmin(s.handleAdminDeleteProduct))
}

// productByPath résout {id} (PDT-… ou id numérique) en identifiant numérique.
func (s *Server) productByPath(r *http.Request) (int64, error) {
	p, err := s.Products.ProductByRef(r.Context(), r.PathValue("id"))
	if err != nil {
		return 0, err
	}
	return p.ID, nil
}

// POST /api/v1/admin/products {name, description, category, price_htc, stock}
// → 201 avec l'identifiant PDT-… généré.
func (s *Server) handleAdminCreateProduct(w http.ResponseWriter, r *http.Request) {
	var in domain.ProductPatch
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if err := in.Validate(true); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	p, err := s.AdminProducts.CreateProduct(r.Context(), in)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	s.Logger.Info("produit créé", "admin", currentUser(r).Email, "produit", p.BusinessID)
	writeJSON(w, http.StatusCreated, p)
}

// PATCH /api/v1/admin/products/{id} — seuls les champs envoyés changent.
func (s *Server) handleAdminUpdateProduct(w http.ResponseWriter, r *http.Request) {
	id, err := s.productByPath(r)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	var in domain.ProductPatch
	if err := decodeJSON(w, r, &in); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if err := in.Validate(false); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	p, err := s.AdminProducts.UpdateProduct(r.Context(), id, in)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// DELETE /api/v1/admin/products/{id} → 204
func (s *Server) handleAdminDeleteProduct(w http.ResponseWriter, r *http.Request) {
	id, err := s.productByPath(r)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	if err := s.AdminProducts.DeleteProduct(r.Context(), id); err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	s.Logger.Info("produit supprimé", "admin", currentUser(r).Email, "id", id)
	w.WriteHeader(http.StatusNoContent)
}
