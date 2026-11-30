package httpapi

import (
	"net/http"

	"github.com/pajro/pgo/internal/domain"
)

// registerCatalogRoutes enregistre les routes du catalogue (F2). Lecture
// publique : pas besoin d'être connecté pour parcourir les produits.
func (s *Server) registerCatalogRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/products", s.handleSearchProducts)
	mux.HandleFunc("GET /api/v1/products/{id}", s.handleGetProduct)
	mux.HandleFunc("GET /api/v1/categories", s.handleCategories)
}

// parseProductFilter lit les critères de recherche dans la query string :
// q, name, description, category, price_min, price_max, ttc_min, ttc_max,
// sort (name, -name, price, -price, newest), page, limit.
func parseProductFilter(r *http.Request) (domain.ProductFilter, error) {
	q := r.URL.Query()
	f := domain.ProductFilter{
		Query:       q.Get("q"),
		Name:        q.Get("name"),
		Description: q.Get("description"),
		Category:    q.Get("category"),
		Sort:        q.Get("sort"),
	}
	var err error
	floats := []struct {
		key string
		dst **float64
	}{
		{"price_min", &f.PriceMin}, {"price_max", &f.PriceMax},
		{"ttc_min", &f.TTCMin}, {"ttc_max", &f.TTCMax},
	}
	for _, p := range floats {
		if *p.dst, err = queryFloat(r, p.key); err != nil {
			return f, err
		}
	}
	if f.Page, err = queryInt(r, "page"); err != nil {
		return f, err
	}
	if f.Limit, err = queryInt(r, "limit"); err != nil {
		return f, err
	}
	return f, f.Normalize()
}

// GET /api/v1/products?… → {items, total, page, limit}
func (s *Server) handleSearchProducts(w http.ResponseWriter, r *http.Request) {
	f, err := parseProductFilter(r)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	page, err := s.Products.SearchProducts(r.Context(), f)
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// GET /api/v1/products/{id} — accepte PDT-XXXXXX ou l'identifiant numérique.
func (s *Server) handleGetProduct(w http.ResponseWriter, r *http.Request) {
	p, err := s.Products.ProductByRef(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// GET /api/v1/categories → ["informatique", …]
func (s *Server) handleCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := s.Products.Categories(r.Context())
	if err != nil {
		s.writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, cats)
}
