package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"smallroastery/internal/catalog"
	"smallroastery/internal/testutil"
)

func rep(s string, n int) string { return strings.Repeat(s, n) }

// complete returns an active product with every publishable field filled.
func complete(slug string) catalog.Fields { return fields(slug) }

func TestFieldLimits(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t, fakeStock{})
	n := 0
	slug := func() string { n++; return fmt.Sprintf("p%d", n) }

	set := func(fn func(*catalog.Fields)) catalog.Fields { f := complete(slug()); fn(&f); return f }

	t.Run("[CAT-13] every text field accepts exactly its limit (counted in characters) and rejects one more", func(t *testing.T) {
		cases := map[string]struct {
			limit int
			set   func(*catalog.Fields, string)
		}{
			"name":          {120, func(f *catalog.Fields, v string) { f.Name = v }},
			"origin":        {80, func(f *catalog.Fields, v string) { f.Origin = v }},
			"process":       {80, func(f *catalog.Fields, v string) { f.Process = v }},
			"roast_level":   {80, func(f *catalog.Fields, v string) { f.RoastLevel = v }},
			"tasting_notes": {200, func(f *catalog.Fields, v string) { f.TastingNotes = v }},
			"brew_recipe":   {1000, func(f *catalog.Fields, v string) { f.BrewRecipe = v }},
			"description":   {5000, func(f *catalog.Fields, v string) { f.Description = v }},
		}
		for name, c := range cases {
			ok := set(func(f *catalog.Fields) { c.set(f, rep("é", c.limit)) }) // 2 bytes per character
			if _, err := s.CreateProduct(ctx, ok, variants()); err != nil {
				t.Errorf("%s at %d characters: %v", name, c.limit, err)
			}
			bad := set(func(f *catalog.Fields) { c.set(f, rep("é", c.limit+1)) })
			err := func() error { _, err := s.CreateProduct(ctx, bad, variants()); return err }()
			if !errors.Is(err, catalog.ErrInvalid) || !strings.Contains(err.Error(), name) {
				t.Errorf("%s at %d characters: err = %v, want ErrInvalid naming the field", name, c.limit+1, err)
			}
		}
	})

	t.Run("[CAT-13] slug is 1-80 characters", func(t *testing.T) {
		ok := complete(rep("a", 80))
		if _, err := s.CreateProduct(ctx, ok, variants()); err != nil {
			t.Errorf("80: %v", err)
		}
		bad := complete(rep("a", 81))
		if _, err := s.CreateProduct(ctx, bad, variants()); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("81: err = %v, want ErrInvalid", err)
		}
	})

	t.Run("[CAT-13] rest_days_hint is 0-60; a huge value is rejected instead of wrapping around", func(t *testing.T) {
		for v, want := range map[int]bool{-1: false, 0: true, 60: true, 61: false, 3_000_000_000: false} {
			f := set(func(f *catalog.Fields) { f.RestDaysHint = ptr(v) })
			_, err := s.CreateProduct(ctx, f, variants())
			if (err == nil) != want || (err != nil && !errors.Is(err, catalog.ErrInvalid)) {
				t.Errorf("rest_days_hint %d: err = %v, want ok=%v (ErrInvalid when refused)", v, err, want)
			}
		}
	})

	t.Run("[CAT-13] at most 8 distinct photos, each an /uploads/ path of at most 200 characters", func(t *testing.T) {
		img := func(i int) string { return fmt.Sprintf("/uploads/%d.jpg", i) }
		var eight, nine []string
		for i := 0; i < 9; i++ {
			if i < 8 {
				eight = append(eight, img(i))
			}
			nine = append(nine, img(i))
		}
		cases := map[string]struct {
			paths []string
			ok    bool
		}{
			"8 photos":       {eight, true},
			"9 photos":       {nine, false},
			"duplicate":      {[]string{img(1), img(1)}, false},
			"path 200 chars": {[]string{"/uploads/" + rep("a", 191)}, true},
			"path 201 chars": {[]string{"/uploads/" + rep("a", 192)}, false},
		}
		for name, c := range cases {
			f := set(func(f *catalog.Fields) { f.ImagePaths = c.paths })
			if _, err := s.CreateProduct(ctx, f, variants()); (err == nil) != c.ok || (err != nil && !errors.Is(err, catalog.ErrInvalid)) {
				t.Errorf("%s: err = %v, want ok=%v (ErrInvalid when refused)", name, err, c.ok)
			}
		}
	})

	t.Run("[CAT-13] control characters and invalid UTF-8 are rejected; line breaks are fine only in multi-line fields", func(t *testing.T) {
		single := map[string]func(*catalog.Fields, string){
			"name": func(f *catalog.Fields, v string) { f.Name = v }, "origin": func(f *catalog.Fields, v string) { f.Origin = v },
			"process": func(f *catalog.Fields, v string) { f.Process = v }, "roast_level": func(f *catalog.Fields, v string) { f.RoastLevel = v },
			"tasting_notes": func(f *catalog.Fields, v string) { f.TastingNotes = v },
		}
		multi := map[string]func(*catalog.Fields, string){
			"description": func(f *catalog.Fields, v string) { f.Description = v }, "brew_recipe": func(f *catalog.Fields, v string) { f.BrewRecipe = v },
		}
		for name, set1 := range single {
			for _, bad := range []string{"a\x00b", "a\x07b", "a\x7fb", "a\xffb"} {
				f := set(func(f *catalog.Fields) { set1(f, bad) })
				if _, err := s.CreateProduct(ctx, f, variants()); !errors.Is(err, catalog.ErrInvalid) {
					t.Errorf("%s %q: err = %v, want ErrInvalid", name, bad, err)
				}
			}
		}
		for name, set1 := range multi {
			for _, bad := range []string{"a\x00b", "a\x1bb", "a\xffb"} {
				f := set(func(f *catalog.Fields) { set1(f, bad) })
				if _, err := s.CreateProduct(ctx, f, variants()); !errors.Is(err, catalog.ErrInvalid) {
					t.Errorf("%s %q: err = %v, want ErrInvalid", name, bad, err)
				}
			}
			f := set(func(f *catalog.Fields) { set1(f, "line one\nline\ttwo\r\nline three") })
			if _, err := s.CreateProduct(ctx, f, variants()); err != nil {
				t.Errorf("%s with line breaks and tabs: %v", name, err)
			}
		}
	})

	t.Run("[CAT-13] updates are trimmed and limited the same way as creates", func(t *testing.T) {
		p, err := s.CreateProduct(ctx, complete(slug()), variants())
		if err != nil {
			t.Fatal(err)
		}
		f := p.Fields
		f.Origin, f.Process = "  Guji \n Zone ", "  Natural "
		got, err := s.UpdateProduct(ctx, p.ID, f)
		if err != nil || got.Origin != "Guji Zone" || got.Process != "Natural" {
			t.Fatalf("update stored %q | %q (err %v)", got.Origin, got.Process, err)
		}
		f.Origin = rep("a", 81)
		if _, err := s.UpdateProduct(ctx, p.ID, f); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("81-character origin on update: err = %v, want ErrInvalid", err)
		}
	})

	t.Run("[CAT-13] single-line text is trimmed and inner whitespace collapsed, so facets do not split on stray spaces", func(t *testing.T) {
		f := set(func(f *catalog.Fields) {
			f.Name, f.Origin, f.Process, f.RoastLevel, f.TastingNotes = "  Guji \t Natural ", " Guji,\n Ethiopia ", " Honey   Process ", "  Light ", " Jasmine,  peach "
		})
		p, err := s.CreateProduct(ctx, f, variants())
		if err != nil {
			t.Fatal(err)
		}
		if p.Name != "Guji Natural" || p.Origin != "Guji, Ethiopia" || p.Process != "Honey Process" || p.RoastLevel != "Light" || p.TastingNotes != "Jasmine, peach" {
			t.Errorf("stored %q | %q | %q | %q | %q", p.Name, p.Origin, p.Process, p.RoastLevel, p.TastingNotes)
		}
		blank := set(func(f *catalog.Fields) { f.Name = " \t " })
		if _, err := s.CreateProduct(ctx, blank, variants()); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("whitespace-only name: err = %v", err)
		}
	})
}

func TestActiveProductsAreComplete(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t, fakeStock{})

	t.Run("[CAT-13] an active product without origin, process, roast level, or tasting notes is rejected, naming the missing fields", func(t *testing.T) {
		for field, clear := range map[string]func(*catalog.Fields){
			"origin":        func(f *catalog.Fields) { f.Origin = "" },
			"process":       func(f *catalog.Fields) { f.Process = "  " },
			"roast_level":   func(f *catalog.Fields) { f.RoastLevel = "" },
			"tasting_notes": func(f *catalog.Fields) { f.TastingNotes = "\t" },
		} {
			f := complete("act-" + field)
			clear(&f)
			_, err := s.CreateProduct(ctx, f, variants())
			if !errors.Is(err, catalog.ErrInvalid) || !strings.Contains(err.Error(), field) {
				t.Errorf("missing %s: err = %v, want ErrInvalid naming it", field, err)
			}
		}
		f := complete("act-all")
		f.Origin, f.Process, f.RoastLevel, f.TastingNotes = "", "", "", ""
		_, err := s.CreateProduct(ctx, f, variants())
		for _, want := range []string{"origin", "process", "roast_level", "tasting_notes"} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("all missing: err = %v, want it to name %s", err, want)
			}
		}
	})

	t.Run("[CAT-13] an inactive draft may be incomplete, but activating it is refused until it is complete", func(t *testing.T) {
		f := complete("draft")
		f.Origin, f.Process, f.RoastLevel, f.TastingNotes, f.IsActive = "", "", "", "", false
		p, err := s.CreateProduct(ctx, f, variants())
		if err != nil {
			t.Fatalf("draft: %v", err)
		}
		f.IsActive = true
		if _, err := s.UpdateProduct(ctx, p.ID, f); !errors.Is(err, catalog.ErrInvalid) {
			t.Fatalf("activate incomplete: err = %v, want ErrInvalid", err)
		}
		if got, _ := s.GetProduct(ctx, p.ID); got.IsActive {
			t.Fatal("product became active despite the validation error")
		}
		f.Origin, f.Process, f.RoastLevel, f.TastingNotes = "Guji", "Natural", "Light", "Jasmine"
		if got, err := s.UpdateProduct(ctx, p.ID, f); err != nil || !got.IsActive {
			t.Fatalf("activate complete: %+v, %v", got, err)
		}
	})
}

func TestVariantLimits(t *testing.T) {
	ctx := context.Background()
	s, _ := setup(t, fakeStock{})
	p := mustCreate(t, s, complete("vl"))

	t.Run("[CAT-13] weight is 1-10000 g and price is Rp1-Rp100.000.000, on create and on add", func(t *testing.T) {
		cases := map[string]struct {
			v  catalog.VariantInput
			ok bool
		}{
			"weight 1":               {catalog.VariantInput{WeightG: 1, PriceIDR: 1000}, true},
			"weight 10000":           {catalog.VariantInput{WeightG: 10000, PriceIDR: 1000}, true},
			"weight 0":               {catalog.VariantInput{WeightG: 0, PriceIDR: 1000}, false},
			"weight -1":              {catalog.VariantInput{WeightG: -1, PriceIDR: 1000}, false},
			"weight 10001":           {catalog.VariantInput{WeightG: 10001, PriceIDR: 1000}, false},
			"weight overflows int32": {catalog.VariantInput{WeightG: 3_000_000_000, PriceIDR: 1000}, false},
			"price 100000000":        {catalog.VariantInput{WeightG: 7, PriceIDR: 100_000_000}, true},
			"price 100000001":        {catalog.VariantInput{WeightG: 8, PriceIDR: 100_000_001}, false},
			"price 0":                {catalog.VariantInput{WeightG: 9, PriceIDR: 0}, false},
		}
		for name, c := range cases {
			_, err := s.AddVariant(ctx, p.ID, c.v)
			if (err == nil) != c.ok || (err != nil && !errors.Is(err, catalog.ErrInvalid)) {
				t.Errorf("add %s: err = %v, want ok=%v", name, err, c.ok)
			}
		}
		if _, err := s.CreateProduct(ctx, complete("vl2"), []catalog.VariantInput{{WeightG: 100, PriceIDR: 100_000_001}}); !errors.Is(err, catalog.ErrInvalid) {
			t.Errorf("create with an oversized price: err = %v", err)
		}
	})

	t.Run("[CAT-13] changing a price enforces the same range", func(t *testing.T) {
		v := p.Variants[0]
		for price, ok := range map[int64]bool{1: true, 100_000_000: true, 0: false, -5: false, 100_000_001: false} {
			_, err := s.UpdateVariant(ctx, v.ID, catalog.VariantUpdate{PriceIDR: ptr64(price)})
			if (err == nil) != ok || (err != nil && !errors.Is(err, catalog.ErrInvalid)) {
				t.Errorf("price %d: err = %v, want ok=%v (ErrInvalid when refused)", price, err, ok)
			}
		}
	})
}

func TestDatabaseBackstop(t *testing.T) {
	ctx := context.Background()
	pool := testutil.NewMigratedDB(t)
	insert := func(name, origin string, active bool) error {
		_, err := pool.Exec(ctx, `INSERT INTO products (slug, name, type, series, origin, process, roast_level, tasting_notes, is_active)
			VALUES ('s'||floor(random()*1e9)::text, $1, 'FILTER', 'DAILY', $2, 'Washed', 'Light', 'Jasmine', $3)`, name, origin, active)
		return err
	}

	t.Run("[CAT-13] the database refuses over-long names and incomplete active products even when the app is bypassed", func(t *testing.T) {
		if err := insert(rep("a", 120), "Guji", true); err != nil {
			t.Fatalf("valid row: %v", err)
		}
		if err := insert(rep("a", 121), "Guji", true); err == nil {
			t.Error("121-character name accepted by the database")
		}
		if err := insert("Draft", "", false); err != nil {
			t.Errorf("inactive draft without origin: %v", err)
		}
		if err := insert("Live", "", true); err == nil {
			t.Error("active product without origin accepted by the database")
		}
	})

	t.Run("[CAT-13] the database refuses out-of-range rest days, weights, and prices", func(t *testing.T) {
		if _, err := pool.Exec(ctx, `INSERT INTO products (slug, name, type, series, rest_days_hint, is_active) VALUES ('rd', 'x', 'FILTER', 'DAILY', 61, false)`); err == nil {
			t.Error("rest_days_hint 61 accepted")
		}
		var id string
		if err := pool.QueryRow(ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('vv', 'x', 'FILTER', 'DAILY', false) RETURNING id`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		for name, q := range map[string]string{
			"weight 10001": `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, 'a', 10001, 1000)`,
			"price 1e8+1":  `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, 'b', 100, 100000001)`,
		} {
			if _, err := pool.Exec(ctx, q, id); err == nil {
				t.Errorf("%s accepted", name)
			}
		}
		if _, err := pool.Exec(ctx, `INSERT INTO product_variants (product_id, sku, weight_g, price_idr) VALUES ($1, 'c', 10000, 100000000)`, id); err != nil {
			t.Errorf("limit values rejected: %v", err)
		}
	})
}
