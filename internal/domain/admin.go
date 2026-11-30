package domain

import (
	"errors"
	"strings"
)

// ProductPatch décrit une création ou une modification de produit par un
// administrateur. En modification, un champ nil n'est pas changé ; en
// création, Name et PriceHTC sont obligatoires.
type ProductPatch struct {
	Name        *string  `json:"name,omitempty"`
	Description *string  `json:"description,omitempty"`
	Category    *string  `json:"category,omitempty"`
	PriceHTC    *float64 `json:"price_htc,omitempty"`
	Stock       *int     `json:"stock,omitempty"`
}

// Validate vérifie les champs fournis ; creating exige les champs obligatoires.
func (p *ProductPatch) Validate(creating bool) error {
	if p.Name != nil {
		*p.Name = strings.TrimSpace(*p.Name)
		if *p.Name == "" {
			return Invalid("name", "obligatoire")
		}
		if len([]rune(*p.Name)) > 120 {
			return Invalid("name", "120 caractères maximum")
		}
	} else if creating {
		return Invalid("name", "obligatoire")
	}
	if p.Category != nil {
		*p.Category = strings.ToLower(strings.TrimSpace(*p.Category))
		if *p.Category == "" {
			return Invalid("category", "ne peut pas être vide")
		}
	}
	if p.Description != nil {
		*p.Description = strings.TrimSpace(*p.Description)
	}
	if p.PriceHTC != nil {
		if *p.PriceHTC < 0 || *p.PriceHTC > 99_999_999 {
			return Invalid("price_htc", "doit être compris entre 0 et 99 999 999")
		}
		v := Round2(*p.PriceHTC)
		p.PriceHTC = &v
	} else if creating {
		return Invalid("price_htc", "obligatoire")
	}
	if p.Stock != nil && *p.Stock < 0 {
		return Invalid("stock", "ne peut pas être négatif")
	}
	return nil
}

// ErrUserHasOrders : un compte qui a passé des commandes ne peut pas être
// supprimé (l'historique des commandes doit être conservé).
var ErrUserHasOrders = errors.New("impossible de supprimer un utilisateur qui a des commandes")

// ErrSelfAction : un administrateur ne peut pas se supprimer ni retirer son propre rôle admin.
var ErrSelfAction = errors.New("action impossible sur votre propre compte")

// Stats regroupe les indicateurs du tableau de bord administrateur.
type Stats struct {
	Users    int                 `json:"users"`
	Clients  int                 `json:"clients"`
	Products int                 `json:"products"`
	Orders   int                 `json:"orders"`
	ByStatus map[OrderStatus]int `json:"by_status"`
	// Revenue est le chiffre d'affaires TTC encaissé (commandes payées,
	// expédiées ou livrées).
	Revenue float64 `json:"revenue"`
}
