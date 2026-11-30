package apiclient

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/pajro/pgo/internal/domain"
)

// SearchProducts interroge le catalogue avec les critères donnés.
func (c *Client) SearchProducts(ctx context.Context, f domain.ProductFilter) (domain.ProductPage, error) {
	q := url.Values{}
	set := func(k, v string) {
		if v != "" {
			q.Set(k, v)
		}
	}
	setFloat := func(k string, v *float64) {
		if v != nil {
			q.Set(k, strconv.FormatFloat(*v, 'f', -1, 64))
		}
	}
	setInt := func(k string, v int) {
		if v > 0 {
			q.Set(k, strconv.Itoa(v))
		}
	}
	set("q", f.Query)
	set("name", f.Name)
	set("description", f.Description)
	set("category", f.Category)
	set("sort", f.Sort)
	setFloat("price_min", f.PriceMin)
	setFloat("price_max", f.PriceMax)
	setFloat("ttc_min", f.TTCMin)
	setFloat("ttc_max", f.TTCMax)
	setInt("page", f.Page)
	setInt("limit", f.Limit)

	var out domain.ProductPage
	err := c.do(ctx, http.MethodGet, "/api/v1/products", q, nil, &out)
	return out, err
}

// Product renvoie un produit par ID métier (PDT-…) ou numérique.
func (c *Client) Product(ctx context.Context, ref string) (domain.Product, error) {
	var out domain.Product
	err := c.do(ctx, http.MethodGet, "/api/v1/products/"+url.PathEscape(ref), nil, nil, &out)
	return out, err
}

// Categories liste les catégories du catalogue.
func (c *Client) Categories(ctx context.Context) ([]string, error) {
	var out []string
	err := c.do(ctx, http.MethodGet, "/api/v1/categories", nil, nil, &out)
	return out, err
}
