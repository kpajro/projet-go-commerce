package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"github.com/pajro/pgo/internal/domain"
)

// AdminCreateProduct crée un produit (l'identifiant PDT-… est généré par le serveur).
func (c *Client) AdminCreateProduct(ctx context.Context, p domain.ProductPatch) (domain.Product, error) {
	var out domain.Product
	err := c.do(ctx, http.MethodPost, "/api/v1/admin/products", nil, p, &out)
	return out, err
}

// AdminUpdateProduct modifie les champs non nil d'un produit (PDT-… ou id).
func (c *Client) AdminUpdateProduct(ctx context.Context, ref string, p domain.ProductPatch) (domain.Product, error) {
	var out domain.Product
	err := c.do(ctx, http.MethodPatch, "/api/v1/admin/products/"+url.PathEscape(ref), nil, p, &out)
	return out, err
}

// AdminDeleteProduct supprime un produit.
func (c *Client) AdminDeleteProduct(ctx context.Context, ref string) error {
	return c.do(ctx, http.MethodDelete, "/api/v1/admin/products/"+url.PathEscape(ref), nil, nil, nil)
}
