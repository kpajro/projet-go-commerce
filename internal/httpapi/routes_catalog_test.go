package httpapi

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"testing"

	"github.com/pajro/pgo/internal/domain"
)

// fakeProducts mémorise le dernier filtre reçu.
type fakeProducts struct {
	last domain.ProductFilter
}

func (f *fakeProducts) SearchProducts(_ context.Context, flt domain.ProductFilter) (domain.ProductPage, error) {
	f.last = flt
	return domain.ProductPage{Items: []domain.Product{{BusinessID: "PDT-7D2K8N"}}, Total: 1, Page: flt.Page, Limit: flt.Limit}, nil
}

func (f *fakeProducts) ProductByRef(_ context.Context, ref string) (domain.Product, error) {
	if ref == "PDT-7D2K8N" || ref == "7" {
		return domain.Product{ID: 7, BusinessID: "PDT-7D2K8N", PriceHTC: 10, PriceTTC: 12}, nil
	}
	return domain.Product{}, domain.ErrNotFound
}

func (f *fakeProducts) Categories(context.Context) ([]string, error) {
	return []string{"audio", "informatique"}, nil
}

func TestSearchProductsParsesFilter(t *testing.T) {
	fp := &fakeProducts{}
	h := New(Deps{Products: fp, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})

	var page domain.ProductPage
	code := doJSON(t, h, "GET", "/api/v1/products?q=clavier&category=Informatique&ttc_min=10&ttc_max=99.5&sort=-price&page=2&limit=5", "", nil, &page)
	if code != 200 || page.Total != 1 {
		t.Fatalf("recherche = %d %+v", code, page)
	}
	f := fp.last
	if f.Query != "clavier" || f.Category != "Informatique" || f.Sort != "-price" || f.Page != 2 || f.Limit != 5 {
		t.Errorf("filtre mal lu : %+v", f)
	}
	if f.TTCMin == nil || *f.TTCMin != 10 || f.TTCMax == nil || *f.TTCMax != 99.5 || f.PriceMin != nil {
		t.Errorf("bornes de prix mal lues : %+v", f)
	}

	for _, bad := range []string{"?ttc_min=abc", "?sort=random", "?page=x", "?price_min=-3"} {
		var e errorBody
		if code := doJSON(t, h, "GET", "/api/v1/products"+bad, "", nil, &e); code != 400 {
			t.Errorf("%s → %d, attendu 400", bad, code)
		}
	}
}

func TestGetProduct(t *testing.T) {
	h := New(Deps{Products: &fakeProducts{}, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/products/PDT-7D2K8N", nil))
	if rec.Code != 200 {
		t.Errorf("produit existant = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/products/PDT-AAAAAA", nil))
	if rec.Code != 404 {
		t.Errorf("produit inconnu = %d", rec.Code)
	}
}
