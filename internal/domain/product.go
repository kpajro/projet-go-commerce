package domain

import (
	"math"
	"time"
)

// VATRate est le taux de TVA appliqué à tous les produits (20 %).
const VATRate = 0.20

// Round2 arrondit un montant au centime.
func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// TTC calcule le prix toutes taxes comprises à partir du prix hors taxes.
func TTC(htc float64) float64 { return Round2(htc * (1 + VATRate)) }

// Product est un produit du catalogue. Le prix TTC n'est pas stocké en base :
// il est toujours calculé à partir du HT (voir TTC).
type Product struct {
	ID          int64     `json:"id"`
	BusinessID  string    `json:"business_id"` // PDT-XXXXXX
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	PriceHTC    float64   `json:"price_htc"`
	PriceTTC    float64   `json:"price_ttc"`
	Stock       int       `json:"stock"`
	CreatedAt   time.Time `json:"created_at"`
}

// Tris acceptés par la recherche produits.
const (
	SortName      = "name"
	SortNameDesc  = "-name"
	SortPrice     = "price"
	SortPriceDesc = "-price"
	SortNewest    = "newest"
)

// Bornes de pagination.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// ProductFilter regroupe les critères de recherche du catalogue.
// Les bornes de prix sont des pointeurs : nil = pas de filtre.
type ProductFilter struct {
	Query       string   // recherche plein texte (nom OU description)
	Name        string   // contient
	Description string   // contient
	Category    string   // égalité insensible à la casse
	PriceMin    *float64 // prix HT
	PriceMax    *float64
	TTCMin      *float64 // prix TTC
	TTCMax      *float64
	Sort        string
	Page        int
	Limit       int
}

// Normalize applique les valeurs par défaut et valide les bornes.
func (f *ProductFilter) Normalize() error {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.Limit < 1 {
		f.Limit = DefaultPageSize
	}
	if f.Limit > MaxPageSize {
		f.Limit = MaxPageSize
	}
	switch f.Sort {
	case "":
		f.Sort = SortName
	case SortName, SortNameDesc, SortPrice, SortPriceDesc, SortNewest:
	default:
		return Invalid("sort", "valeurs possibles : name, -name, price, -price, newest")
	}
	for _, p := range []*float64{f.PriceMin, f.PriceMax, f.TTCMin, f.TTCMax} {
		if p != nil && *p < 0 {
			return Invalid("price", "un prix ne peut pas être négatif")
		}
	}
	return nil
}

// ProductPage est une page de résultats de recherche.
type ProductPage struct {
	Items []Product `json:"items"`
	Total int       `json:"total"`
	Page  int       `json:"page"`
	Limit int       `json:"limit"`
}
