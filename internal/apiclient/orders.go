package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/pajro/pgo/internal/domain"
)

// Checkout transforme le panier en commande « en attente ».
func (c *Client) Checkout(ctx context.Context) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodPost, "/api/v1/orders", nil, nil, &out)
	return out, err
}

// Orders liste les commandes de l'utilisateur connecté.
func (c *Client) Orders(ctx context.Context) ([]domain.Order, error) {
	var out []domain.Order
	err := c.do(ctx, http.MethodGet, "/api/v1/orders", nil, nil, &out)
	return out, err
}

// Order renvoie une commande (CMD-… ou id).
func (c *Client) Order(ctx context.Context, ref string) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodGet, "/api/v1/orders/"+url.PathEscape(ref), nil, nil, &out)
	return out, err
}

// PayOrder paie une commande en attente par carte.
func (c *Client) PayOrder(ctx context.Context, ref, cardNumber, expiry, cvc string) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodPost, "/api/v1/orders/"+url.PathEscape(ref)+"/pay", nil,
		map[string]string{"card_number": cardNumber, "expiry": expiry, "cvc": cvc}, &out)
	return out, err
}

// CancelOrder annule une commande ; la raison est obligatoire.
func (c *Client) CancelOrder(ctx context.Context, ref, reason string) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodPost, "/api/v1/orders/"+url.PathEscape(ref)+"/cancel", nil,
		map[string]string{"reason": reason}, &out)
	return out, err
}
