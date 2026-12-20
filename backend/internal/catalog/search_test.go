package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/testutil"
)

type spec struct {
	slug, name, origin, process, roast, notes string
	price                                     int64 // price of the 100 g variant
}

// seed creates the products one minute apart (so "newest" is deterministic) and returns them by slug.
func seed(t *testing.T, s *catalog.Service, clkAdvance func(time.Duration), specs ...spec) map[string]catalog.Product {
	t.Helper()
	out := map[string]catalog.Product{}
	for _, sp := range specs {
		clkAdvance(time.Minute)
		f := fields(sp.slug)
		f.Name, f.Origin, f.Process, f.RoastLevel, f.TastingNotes = sp.name, sp.origin, sp.process, sp.roast, sp.notes
		if f.TastingNotes == "" {
			f.TastingNotes = "Sweet" // active products need tasting notes (CAT-13)
		}
		p, err := s.CreateProduct(context.Background(), f, []catalog.VariantInput{{WeightG: 100, PriceIDR: sp.price}, {WeightG: 200, PriceIDR: sp.price * 2}})
		if err != nil {
			t.Fatalf("seed %s: %v", sp.slug, err)
		}
		out[sp.slug] = p
	}
	return out
}

func slugsOf(r catalog.Result) []string {
	out := make([]string, len(r.Items))
	for i, p := range r.Items {
		out[i] = p.Slug
	}
	return out
}

func search(t *testing.T, s *catalog.Service, q catalog.Query) catalog.Result {
	t.Helper()
	r, err := s.Search(context.Background(), q)
	if err != nil {
		t.Fatalf("search %+v: %v", q, err)
	}
	return r
}

var catalogSpecs = []spec{
	{"guji", "Ethiopia Guji Natural", "Guji, Ethiopia", "Natural", "Light", "Blueberry, jasmine", 75000},
	{"kenya", "Kenya Kirinyaga AA", "Kirinyaga, Kenya", "Washed", "Light-Medium", "Blackcurrant, guji-like sweetness", 95000},
	{"huila", "Colombia Huila Honey", "Huila, Colombia", "Honey", "Medium", "Red apple, caramel", 68000},
	{"house", "House Espresso Blend", "Brazil & Sumatra", "Natural", "Medium-Dark", "Dark chocolate", 62000},
}

func TestSearchText(t *testing.T) {
	setupSearch := func(t *testing.T) (*catalog.Service, fakeStock, map[string]catalog.Product) {
		stock := fakeStock{}
		s, clk := setup(t, stock)
		return s, stock, seed(t, s, func(d time.Duration) { clk.Advance(d) }, catalogSpecs...)
	}

	t.Run("[CAT-10] matches name, origin, process, roast level, and tasting notes, ignoring case", func(t *testing.T) {
		s, _, _ := setupSearch(t)
		for q, want := range map[string]string{
			"KENYA": "kenya", "colombia": "huila", "honey": "huila", "medium-dark": "house", "chocolate": "house", "blackcurrant": "kenya",
		} {
			if got := slugsOf(search(t, s, catalog.Query{Q: q})); len(got) != 1 || got[0] != want {
				t.Errorf("q=%q -> %v, want [%s]", q, got, want)
			}
		}
	})

	t.Run("[CAT-10] every word must match (AND), in any order", func(t *testing.T) {
		s, _, _ := setupSearch(t)
		if got := slugsOf(search(t, s, catalog.Query{Q: "natural light"})); len(got) != 1 || got[0] != "guji" {
			t.Fatalf("natural light -> %v", got)
		}
		if got := slugsOf(search(t, s, catalog.Query{Q: "light natural"})); len(got) != 1 || got[0] != "guji" {
			t.Fatalf("light natural -> %v", got)
		}
		r := search(t, s, catalog.Query{Q: "natural chocolate kenya"})
		if r.Total != 0 || len(r.Items) != 0 {
			t.Fatalf("words from different products matched: %v", slugsOf(r))
		}
	})

	t.Run("[CAT-10] blank or whitespace-only text means no search", func(t *testing.T) {
		s, _, _ := setupSearch(t)
		for _, q := range []string{"", "   ", "\t"} {
			if r := search(t, s, catalog.Query{Q: q}); r.Total != 4 {
				t.Errorf("q=%q total = %d, want 4", q, r.Total)
			}
		}
	})

	t.Run("[CAT-10] a name match outranks a match only in tasting notes", func(t *testing.T) {
		s, _, _ := setupSearch(t)
		got := slugsOf(search(t, s, catalog.Query{Q: "guji"}))
		if len(got) != 2 || got[0] != "guji" || got[1] != "kenya" {
			t.Fatalf("order = %v, want [guji kenya]", got)
		}
	})

	t.Run("[CAT-10] SQL and wildcard characters in the text are plain text", func(t *testing.T) {
		s, _, _ := setupSearch(t)
		for _, q := range []string{"%", "_", "'; DROP TABLE products;--", `\`} {
			if r := search(t, s, catalog.Query{Q: q}); r.Total != 0 {
				t.Errorf("q=%q matched %d products", q, r.Total)
			}
		}
		if r := search(t, s, catalog.Query{}); r.Total != 4 {
			t.Fatal("products vanished")
		}
	})

	t.Run("[CAT-10] inactive products never show up in search", func(t *testing.T) {
		s, _, p := setupSearch(t)
		f := p["guji"].Fields
		f.IsActive = false
		if _, err := s.UpdateProduct(context.Background(), p["guji"].ID, f); err != nil {
			t.Fatal(err)
		}
		if r := search(t, s, catalog.Query{Q: "guji"}); len(r.Items) != 1 || r.Items[0].Slug != "kenya" {
			t.Fatalf("got %v", slugsOf(r))
		}
	})
}

func TestSearchFilters(t *testing.T) {
	ctx := context.Background()
	stock := fakeStock{}
	s, clk := setup(t, stock)
	p := seed(t, s, func(d time.Duration) { clk.Advance(d) }, catalogSpecs...)
	roast := time.Date(2026, 12, 18, 0, 0, 0, 0, jakarta)
	house := p["house"].Fields
	house.Type = "ESPRESSO"
	if _, err := s.UpdateProduct(ctx, p["house"].ID, house); err != nil {
		t.Fatal(err)
	}
	stock[p["huila"].ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
	stock[p["house"].ID] = catalog.Stock{Sellable: true, RoastDate: &roast}

	t.Run("[CAT-10] process and roast level match exactly, case-insensitively", func(t *testing.T) {
		if got := slugsOf(search(t, s, catalog.Query{Process: "natural"})); len(got) != 2 {
			t.Fatalf("process=natural -> %v", got)
		}
		if got := slugsOf(search(t, s, catalog.Query{RoastLevel: "LIGHT"})); len(got) != 1 || got[0] != "guji" {
			t.Fatalf("roast=LIGHT -> %v (Light-Medium must not match)", got)
		}
		if got := slugsOf(search(t, s, catalog.Query{Process: "nat"})); len(got) != 0 {
			t.Fatalf("partial process matched: %v", got)
		}
	})

	t.Run("[CAT-10] filters combine with each other and with the text", func(t *testing.T) {
		r := search(t, s, catalog.Query{Filter: catalog.Filter{OnlyAvailable: true}, Process: "Natural"})
		if got := slugsOf(r); len(got) != 1 || got[0] != "house" {
			t.Fatalf("available+natural -> %v", got)
		}
		r = search(t, s, catalog.Query{Filter: catalog.Filter{Type: "FILTER"}, Q: "medium"})
		if r.Total != 2 {
			t.Fatalf("filter+medium total = %d (kenya Light-Medium, huila Medium), want 2", r.Total)
		}
	})

	t.Run("[CAT-10] a filter that matches nothing gives an empty page, not an error", func(t *testing.T) {
		r := search(t, s, catalog.Query{Process: "Anaerobic"})
		if r.Total != 0 || len(r.Items) != 0 || r.Page != 1 {
			t.Fatalf("result = %+v", r)
		}
	})
}

func TestSearchSort(t *testing.T) {
	stock := fakeStock{}
	s, clk := setup(t, stock)
	p := seed(t, s, func(d time.Duration) { clk.Advance(d) },
		spec{"b-mid", "banana", "x", "Washed", "Light", "", 70000},
		spec{"a-cheap", "Apple", "x", "Washed", "Light", "", 50000},
		spec{"c-dear", "cherry", "x", "Washed", "Light", "", 90000},
		spec{"d-tie", "Date", "x", "Washed", "Light", "", 70000},
	)
	order := func(sort string) []string { return slugsOf(search(t, s, catalog.Query{Sort: sort})) }
	eq := func(t *testing.T, got []string, want ...string) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	t.Run("[CAT-10] price ascending and descending use the cheapest active variant; ties break by name", func(t *testing.T) {
		eq(t, order("price_asc"), "a-cheap", "b-mid", "d-tie", "c-dear")
		eq(t, order("price_desc"), "c-dear", "b-mid", "d-tie", "a-cheap")
	})

	t.Run("[CAT-10] an inactive cheaper variant does not count as the price", func(t *testing.T) {
		if _, err := s.UpdateVariant(context.Background(), p["a-cheap"].Variants[0].ID, catalog.VariantUpdate{IsActive: ptr(false)}); err != nil {
			t.Fatal(err)
		}
		// a-cheap now starts at its 200 g variant: 100000
		eq(t, order("price_asc"), "b-mid", "d-tie", "c-dear", "a-cheap")
	})

	t.Run("[CAT-10] name sorts case-insensitively; newest puts the latest first", func(t *testing.T) {
		eq(t, order("name"), "a-cheap", "b-mid", "c-dear", "d-tie")
		eq(t, order("newest"), "d-tie", "c-dear", "a-cheap", "b-mid")
	})

	t.Run("[CAT-10] products without an active variant go last in both price orders", func(t *testing.T) {
		for _, v := range p["c-dear"].Variants {
			if _, err := s.UpdateVariant(context.Background(), v.ID, catalog.VariantUpdate{IsActive: ptr(false)}); err != nil {
				t.Fatal(err)
			}
		}
		if got := order("price_asc"); got[len(got)-1] != "c-dear" {
			t.Fatalf("price_asc = %v", got)
		}
		if got := order("price_desc"); got[len(got)-1] != "c-dear" {
			t.Fatalf("price_desc = %v", got)
		}
	})

	t.Run("an unknown sort is rejected", func(t *testing.T) {
		if _, err := s.Search(context.Background(), catalog.Query{Sort: "random"}); !errors.Is(err, catalog.ErrInvalid) {
			t.Fatalf("err = %v", err)
		}
	})
}

func TestSearchPaging(t *testing.T) {
	s, clk := setup(t, fakeStock{})
	var specs []spec
	for i := 1; i <= 7; i++ {
		specs = append(specs, spec{fmt.Sprintf("p%d", i), fmt.Sprintf("Product %d", i), "x", "Washed", "Light", "", int64(1000 * i)})
	}
	seed(t, s, func(d time.Duration) { clk.Advance(d) }, specs...)

	t.Run("[CAT-10] pages cover every product exactly once, in order, with a stable total", func(t *testing.T) {
		var all []string
		for page, wantLen := range []int{3, 3, 1} {
			r := search(t, s, catalog.Query{Sort: "name", Page: page + 1, PageSize: 3})
			if r.Total != 7 || r.Page != page+1 || r.PageSize != 3 || len(r.Items) != wantLen {
				t.Fatalf("page %d: total=%d page=%d size=%d items=%d", page+1, r.Total, r.Page, r.PageSize, len(r.Items))
			}
			all = append(all, slugsOf(r)...)
		}
		if want := []string{"p1", "p2", "p3", "p4", "p5", "p6", "p7"}; !slices.Equal(all, want) {
			t.Fatalf("pages concatenated = %v, want %v", all, want)
		}
	})

	t.Run("[CAT-10] a page past the end is empty but still reports the total", func(t *testing.T) {
		r := search(t, s, catalog.Query{Page: 4, PageSize: 3})
		if len(r.Items) != 0 || r.Total != 7 || r.Page != 4 {
			t.Fatalf("result = %+v", r)
		}
	})

	t.Run("[CAT-10] defaults are page 1 with 12 per page; out-of-range values are rejected", func(t *testing.T) {
		r := search(t, s, catalog.Query{})
		if r.Page != 1 || r.PageSize != 12 || len(r.Items) != 7 {
			t.Fatalf("defaults = page %d size %d items %d", r.Page, r.PageSize, len(r.Items))
		}
		for _, q := range []catalog.Query{{Page: -1}, {PageSize: -1}, {PageSize: 49}} {
			if _, err := s.Search(context.Background(), q); !errors.Is(err, catalog.ErrInvalid) {
				t.Errorf("%+v: err = %v", q, err)
			}
		}
		if r := search(t, s, catalog.Query{PageSize: 48}); r.PageSize != 48 {
			t.Fatal("48 must be allowed")
		}
	})
}

func TestFacets(t *testing.T) {
	stock := fakeStock{}
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	s := catalog.NewService(pool, clk, stock)
	p := seed(t, s, func(d time.Duration) { clk.Advance(d) },
		spec{"a", "A", "x", "Washed", "Light", "", 1000},
		spec{"b", "B", "x", "washed", "Light", "", 1000},
		spec{"c", "C", "x", "Natural", "Medium", "", 1000},
		spec{"e", "E", "x", "Honey", "Dark", "", 1000},
	)
	// A row saved before CAT-13: active without process or roast level. The app can no longer create one,
	// so it goes in by SQL with the (NOT VALID) completeness constraint lifted.
	for _, q := range []string{
		`ALTER TABLE products DROP CONSTRAINT products_active_complete`,
		`INSERT INTO products (slug, name, type, series, origin) VALUES ('d', 'D', 'FILTER', 'DAILY', 'x')`,
		`INSERT INTO product_variants (product_id, sku, weight_g, price_idr) SELECT id, 'd-100g', 100, 1000 FROM products WHERE slug = 'd'`,
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
	f := p["e"].Fields
	f.IsActive = false
	if _, err := s.UpdateProduct(context.Background(), p["e"].ID, f); err != nil {
		t.Fatal(err)
	}

	t.Run("[CAT-10] counts per value over active products, case-insensitively, most common first, blanks left out", func(t *testing.T) {
		r := search(t, s, catalog.Query{})
		wantP := []catalog.Facet{{Value: "Washed", Count: 2}, {Value: "Natural", Count: 1}}
		wantR := []catalog.Facet{{Value: "Light", Count: 2}, {Value: "Medium", Count: 1}}
		if !slices.Equal(r.ProcessFacets, wantP) || !slices.Equal(r.RoastFacets, wantR) {
			t.Fatalf("process=%v roast=%v", r.ProcessFacets, r.RoastFacets)
		}
	})

	t.Run("[CAT-10] facets do not shrink when a filter is applied", func(t *testing.T) {
		all := search(t, s, catalog.Query{})
		filtered := search(t, s, catalog.Query{Process: "Natural", Q: "C"})
		if !slices.Equal(all.ProcessFacets, filtered.ProcessFacets) || !slices.Equal(all.RoastFacets, filtered.RoastFacets) {
			t.Fatalf("facets changed with filters: %v vs %v", all.ProcessFacets, filtered.ProcessFacets)
		}
	})
}
