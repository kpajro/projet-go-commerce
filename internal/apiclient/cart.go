package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/pajro/pgo/internal/domain"
)

// Cart renvoie le panier actif de l'utilisateur connecté.
func (c *Client) Cart(ctx context.Context) (domain.Cart, error) {
	var out domain.Cart
	err := c.do(ctx, http.MethodGet, "/api/v1/cart", nil, nil, &out)
	return out, err
}

// AddToCart ajoute quantity exemplaires d'un produit (PDT-… ou id).
func (c *Client) AddToCart(ctx context.Context, productRef string, quantity int) (domain.Cart, error) {
	var out domain.Cart
	err := c.do(ctx, http.MethodPost, "/api/v1/cart/items", nil,
		map[string]any{"product_id": productRef, "quantity": quantity}, &out)
	return out, err
}

// SetCartQuantity fixe la quantité d'une ligne (0 = suppression).
func (c *Client) SetCartQuantity(ctx context.Context, productRef string, quantity int) (domain.Cart, error) {
	var out domain.Cart
	err := c.do(ctx, http.MethodPatch, "/api/v1/cart/items/"+url.PathEscape(productRef), nil,
		map[string]int{"quantity": quantity}, &out)
	return out, err
}

// RemoveFromCart supprime une ligne du panier.
func (c *Client) RemoveFromCart(ctx context.Context, productRef string) (domain.Cart, error) {
	var out domain.Cart
	err := c.do(ctx, http.MethodDelete, "/api/v1/cart/items/"+url.PathEscape(productRef), nil, nil, &out)
	return out, err
}
