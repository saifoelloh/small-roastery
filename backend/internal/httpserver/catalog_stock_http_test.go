package httpserver_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/catalog"
)

type stockProd struct {
	Slug       string `json:"slug"`
	Available  bool   `json:"available"`
	AvailableG *int   `json:"available_g"`
	Variants   []struct {
		WeightG int   `json:"weight_g"`
		InStock *bool `json:"in_stock"`
	} `json:"variants"`
}

func (p stockProd) sizes() map[int]bool {
	m := map[int]bool{}
	for _, v := range p.Variants {
		if v.InStock != nil {
			m[v.WeightG] = *v.InStock
		}
	}
	return m
}

func TestPublicProductStockJSON(t *testing.T) {
	cases := []struct {
		name      string
		grams     int
		available bool
		wantG     int
		sizes     map[int]bool
	}{
		{"enough for the small size only", 150, true, 150, map[int]bool{100: true, 200: false}},
		{"nothing sellable", 0, false, 0, map[int]bool{100: false, 200: false}},
		{"over the cap the exact number stays hidden", 12000, true, 5000, map[int]bool{100: true, 200: true}},
	}
	for _, c := range cases {
		t.Run("[CAT-14] "+c.name, func(t *testing.T) {
			cat := newCatEnv(t)
			p := cat.create(t, productBody)
			cat.stock[uuid.MustParse(p.ID)] = catalog.Stock{Sellable: c.grams > 0, SellableG: c.grams}

			detail := decode[stockProd](t, cat.do("GET", "/api/products/guji", "", nil, nil))
			list := decode[struct{ Items []stockProd }](t, cat.do("GET", "/api/products", "", nil, nil)).Items
			if len(list) != 1 {
				t.Fatalf("list = %+v", list)
			}
			for via, got := range map[string]stockProd{"detail": detail, "list": list[0]} {
				if got.AvailableG == nil || *got.AvailableG != c.wantG || got.Available != c.available || len(got.sizes()) != 2 {
					t.Fatalf("%s: %+v", via, got)
				}
				for w, in := range c.sizes {
					if got.sizes()[w] != in {
						t.Errorf("%s: in_stock of %d g = %v, want %v", via, w, got.sizes()[w], in)
					}
				}
			}
		})
	}

	t.Run("[CAT-14] the admin view carries no stock numbers", func(t *testing.T) {
		cat := newCatEnv(t)
		p := cat.create(t, productBody)
		cat.stock[uuid.MustParse(p.ID)] = catalog.Stock{Sellable: true, SellableG: 700}
		rec := cat.admin("GET", "/api/admin/products/"+p.ID, "")
		if strings.Contains(rec.Body.String(), "available_g") || strings.Contains(rec.Body.String(), "in_stock") {
			t.Fatalf("admin product = %s", rec.Body)
		}
	})
}
