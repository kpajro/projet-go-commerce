package domain

// Bornes de quantité d'une ligne de panier.
const (
	MinQuantity = 1
	MaxQuantity = 99
)

// ValidateQuantity vérifie qu'une quantité est dans les bornes autorisées.
func ValidateQuantity(q int) error {
	if q < MinQuantity || q > MaxQuantity {
		return Invalid("quantity", "doit être comprise entre 1 et 99")
	}
	return nil
}

// CartItem est une ligne du panier.
type CartItem struct {
	ProductID    int64   `json:"product_id"`
	BusinessID   string  `json:"business_id"` // PDT-XXXXXX
	Name         string  `json:"name"`
	Quantity     int     `json:"quantity"`
	UnitPriceHTC float64 `json:"unit_price_htc"`
	UnitPriceTTC float64 `json:"unit_price_ttc"`
	LineTTC      float64 `json:"line_ttc"`
}

// Cart est le panier actif d'un utilisateur, persisté en base.
// La livraison est toujours gratuite : le total TTC est la somme des lignes.
type Cart struct {
	ID         int64      `json:"-"`
	BusinessID string     `json:"business_id"` // BSK-XXXXXX
	UserID     int64      `json:"-"`
	Items      []CartItem `json:"items"`
	ItemCount  int        `json:"item_count"`
	TotalHTC   float64    `json:"total_htc"`
	TotalVAT   float64    `json:"total_vat"`
	TotalTTC   float64    `json:"total_ttc"`
}

// ComputeTotals recalcule les prix TTC des lignes et les totaux du panier.
// Le total TTC est calculé ligne par ligne (prix unitaire TTC arrondi au
// centime × quantité) pour correspondre exactement à ce qu'affiche le client.
func (c *Cart) ComputeTotals() {
	c.ItemCount, c.TotalHTC, c.TotalTTC = 0, 0, 0
	if c.Items == nil {
		c.Items = []CartItem{}
	}
	for i := range c.Items {
		it := &c.Items[i]
		it.UnitPriceTTC = TTC(it.UnitPriceHTC)
		it.LineTTC = Round2(it.UnitPriceTTC * float64(it.Quantity))
		c.ItemCount += it.Quantity
		c.TotalHTC += it.UnitPriceHTC * float64(it.Quantity)
		c.TotalTTC += it.LineTTC
	}
	c.TotalHTC = Round2(c.TotalHTC)
	c.TotalTTC = Round2(c.TotalTTC)
	c.TotalVAT = Round2(c.TotalTTC - c.TotalHTC)
}
