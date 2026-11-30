package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/pajro/pgo/internal/domain"
)

// AdminStats renvoie les indicateurs du tableau de bord.
func (c *Client) AdminStats(ctx context.Context) (domain.Stats, error) {
	var out domain.Stats
	err := c.do(ctx, http.MethodGet, "/api/v1/admin/stats", nil, nil, &out)
	return out, err
}

// AdminOrders liste toutes les commandes (status vide = toutes).
func (c *Client) AdminOrders(ctx context.Context, status domain.OrderStatus) ([]domain.Order, error) {
	var q url.Values
	if status != "" {
		q = url.Values{"status": {string(status)}}
	}
	var out []domain.Order
	err := c.do(ctx, http.MethodGet, "/api/v1/admin/orders", q, nil, &out)
	return out, err
}

// AdminOrder renvoie une commande (CMD-… ou id).
func (c *Client) AdminOrder(ctx context.Context, ref string) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodGet, "/api/v1/admin/orders/"+url.PathEscape(ref), nil, nil, &out)
	return out, err
}

// AdminOrderLine est une ligne de commande créée par un admin.
type AdminOrderLine struct {
	ProductID string `json:"product_id"` // PDT-… ou id
	Quantity  int    `json:"quantity"`
}

// AdminCreateOrder crée une commande « en attente » pour un client.
func (c *Client) AdminCreateOrder(ctx context.Context, userID int64, lines []AdminOrderLine) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodPost, "/api/v1/admin/orders", nil,
		map[string]any{"user_id": userID, "items": lines}, &out)
	return out, err
}

// AdminSetOrderStatus change le statut (raison obligatoire pour « cancelled »).
func (c *Client) AdminSetOrderStatus(ctx context.Context, ref string, status domain.OrderStatus, reason string) (domain.Order, error) {
	var out domain.Order
	err := c.do(ctx, http.MethodPatch, "/api/v1/admin/orders/"+url.PathEscape(ref)+"/status", nil,
		map[string]string{"status": string(status), "reason": reason}, &out)
	return out, err
}
