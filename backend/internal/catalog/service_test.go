package catalog_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/testutil"
)

var jakarta = time.FixedZone("WIB", 7*3600)

type fakeStock map[uuid.UUID]catalog.Stock

func (f fakeStock) For(_ context.Context, id uuid.UUID) (catalog.Stock, error) { return f[id], nil }

type errStock struct{}

func (errStock) For(context.Context, uuid.UUID) (catalog.Stock, error) {
	return catalog.Stock{}, errors.New("boom")
}

func setup(t *testing.T, stock catalog.Availability) (*catalog.Service, *clock.Fake) {
	t.Helper()
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	return catalog.NewService(testutil.NewMigratedDB(t), clk, stock), clk
}

func fields(slug string) catalog.Fields {
	return catalog.Fields{
		Slug: slug, Name: "Ethiopia " + slug, Type: "FILTER", Series: "DAILY",
		Origin: "Guji", Process: "Washed", RoastLevel: "Light", TastingNotes: "Jasmine",
		BrewRecipe: "15g : 250ml", IsActive: true,
	}
}

func variants() []catalog.VariantInput {
	return []catalog.VariantInput{{WeightG: 200, PriceIDR: 120000}, {WeightG: 100, PriceIDR: 65000}}
}

func mustCreate(t *testing.T, s *catalog.Service, f catalog.Fields) catalog.Product {
	t.Helper()
	p, err := s.CreateProduct(context.Background(), f, variants())
	if err != nil {
		t.Fatalf("create %s: %v", f.Slug, err)
	}
	return p
}

func TestCreateProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("[CAT-01][CAT-02] stores the fields and weight variants with derived SKUs, sorted by weight", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		f := fields("guji")
		f.RestDaysHint = ptr(5)
		f.ImagePaths = []string{"/uploads/a.webp"}
		p, err := s.CreateProduct(ctx, f, variants())
		if err != nil {
			t.Fatal(err)
		}
		if p.ID == uuid.Nil || p.Slug != "guji" || p.Origin != "Guji" || *p.RestDaysHint != 5 || p.ImagePaths[0] != "/uploads/a.webp" {
			t.Fatalf("product = %+v", p)
		}
		if len(p.Variants) != 2 || p.Variants[0].WeightG != 100 || p.Variants[1].WeightG != 200 {
			t.Fatalf("variants not sorted by weight: %+v", p.Variants)
		}
		if p.Variants[0].SKU != "guji-100g" || p.Variants[0].PriceIDR != 65000 || !p.Variants[0].IsActive {
			t.Fatalf("variant = %+v", p.Variants[0])
		}
		got, err := s.GetProduct(ctx, p.ID)
		if err != nil || got.Slug != "guji" || len(got.Variants) != 2 {
			t.Fatalf("reload = %+v, %v", got, err)
		}
	})

	t.Run("[CAT-01][CAT-02][CAT-07][CAT-09] invalid input is rejected and nothing is stored", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		mod := func(fn func(*catalog.Fields)) catalog.Fields { f := fields("ok"); fn(&f); return f }
		cases := map[string]struct {
			f catalog.Fields
			v []catalog.VariantInput
		}{
			"empty name":         {mod(func(f *catalog.Fields) { f.Name = "  " }), variants()},
			"bad slug":           {mod(func(f *catalog.Fields) { f.Slug = "Has Space" }), variants()},
			"empty slug":         {mod(func(f *catalog.Fields) { f.Slug = "" }), variants()},
			"bad type":           {mod(func(f *catalog.Fields) { f.Type = "TURKISH" }), variants()},
			"bad series":         {mod(func(f *catalog.Fields) { f.Series = "WEEKLY" }), variants()},
			"negative rest hint": {mod(func(f *catalog.Fields) { f.RestDaysHint = ptr(-1) }), variants()},
			"external image":     {mod(func(f *catalog.Fields) { f.ImagePaths = []string{"http://evil/x.png"} }), variants()},
			"traversal image":    {mod(func(f *catalog.Fields) { f.ImagePaths = []string{"/uploads/../etc/passwd"} }), variants()},
			"no variants":        {fields("ok"), nil},
			"duplicate weights":  {fields("ok"), []catalog.VariantInput{{WeightG: 100, PriceIDR: 1}, {WeightG: 100, PriceIDR: 2}}},
			"zero weight":        {fields("ok"), []catalog.VariantInput{{WeightG: 0, PriceIDR: 1000}}},
			"zero price":         {fields("ok"), []catalog.VariantInput{{WeightG: 100, PriceIDR: 0}}},
			"negative price":     {fields("ok"), []catalog.VariantInput{{WeightG: 100, PriceIDR: -5}}},
		}
		for name, c := range cases {
			if _, err := s.CreateProduct(ctx, c.f, c.v); !errors.Is(err, catalog.ErrInvalid) {
				t.Errorf("%s: err = %v, want ErrInvalid", name, err)
			}
		}
		if list, _ := s.AdminList(ctx); len(list) != 0 {
			t.Fatalf("%d products stored despite validation errors", len(list))
		}
	})

	t.Run("[CAT-01] slug must be unique", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		mustCreate(t, s, fields("dup"))
		if _, err := s.CreateProduct(ctx, fields("dup"), variants()); !errors.Is(err, catalog.ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict", err)
		}
	})

	t.Run("[CAT-02] a failure while inserting variants rolls the product back", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		a := mustCreate(t, s, fields("a")) // owns SKUs a-100g and a-200g
		f := a.Fields
		f.Slug = "b"
		if _, err := s.UpdateProduct(ctx, a.ID, f); err != nil { // SKUs keep their old names
			t.Fatal(err)
		}
		if _, err := s.CreateProduct(ctx, fields("a"), variants()); !errors.Is(err, catalog.ErrConflict) {
			t.Fatalf("err = %v, want ErrConflict from the SKU clash", err)
		}
		list, _ := s.AdminList(ctx)
		if len(list) != 1 {
			t.Fatalf("%d products after the failed create, want 1 (rolled back)", len(list))
		}
	})
}

func TestUpdateProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("[CAT-01] replaces the fields and keeps id and variants", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		p := mustCreate(t, s, fields("old"))
		f := fields("new")
		f.Name = "Renamed"
		f.IsActive = false
		f.IsArchived = true
		got, err := s.UpdateProduct(ctx, p.ID, f)
		if err != nil {
			t.Fatal(err)
		}
		if got.ID != p.ID || got.Slug != "new" || got.Name != "Renamed" || got.IsActive || !got.IsArchived || len(got.Variants) != 2 {
			t.Fatalf("updated = %+v", got)
		}
	})

	t.Run("[CAT-01] unknown id, invalid fields, and a slug owned by another product are rejected", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		a := mustCreate(t, s, fields("a"))
		mustCreate(t, s, fields("b"))
		if _, err := s.UpdateProduct(ctx, uuid.New(), fields("x")); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("unknown id: %v", err)
		}
		bad := fields("a")
		bad.Type = "NOPE"
		if _, err := s.UpdateProduct(ctx, a.ID, bad); !errors.Is(err, catalog.ErrInvalid) {
			t.Fatalf("invalid: %v", err)
		}
		if _, err := s.UpdateProduct(ctx, a.ID, fields("b")); !errors.Is(err, catalog.ErrConflict) {
			t.Fatalf("taken slug: %v", err)
		}
		if got, _ := s.GetProduct(ctx, a.ID); got.Slug != "a" {
			t.Fatalf("slug changed to %q despite the error", got.Slug)
		}
	})

	t.Run("[CAT-01] keeping the same slug on update is not a conflict", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		p := mustCreate(t, s, fields("same"))
		if _, err := s.UpdateProduct(ctx, p.ID, fields("same")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestVariants(t *testing.T) {
	ctx := context.Background()

	t.Run("[CAT-02] a new weight can be added without code changes; a repeated weight is a conflict", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		p := mustCreate(t, s, fields("v"))
		v, err := s.AddVariant(ctx, p.ID, catalog.VariantInput{WeightG: 500, PriceIDR: 280000})
		if err != nil || v.SKU != "v-500g" || v.WeightG != 500 {
			t.Fatalf("variant = %+v, %v", v, err)
		}
		if _, err := s.AddVariant(ctx, p.ID, catalog.VariantInput{WeightG: 500, PriceIDR: 1}); !errors.Is(err, catalog.ErrConflict) {
			t.Fatalf("repeat weight: %v", err)
		}
		if _, err := s.AddVariant(ctx, uuid.New(), catalog.VariantInput{WeightG: 1000, PriceIDR: 1}); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("unknown product: %v", err)
		}
		for _, bad := range []catalog.VariantInput{{WeightG: 0, PriceIDR: 5}, {WeightG: 50, PriceIDR: 0}} {
			if _, err := s.AddVariant(ctx, p.ID, bad); !errors.Is(err, catalog.ErrInvalid) {
				t.Fatalf("%+v: %v", bad, err)
			}
		}
	})

	t.Run("[CAT-02] price and active flag change independently; invalid price and unknown id are rejected", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		p := mustCreate(t, s, fields("u"))
		id := p.Variants[0].ID
		got, err := s.UpdateVariant(ctx, id, catalog.VariantUpdate{PriceIDR: ptr64(70000)})
		if err != nil || got.PriceIDR != 70000 || !got.IsActive {
			t.Fatalf("price update = %+v, %v", got, err)
		}
		got, err = s.UpdateVariant(ctx, id, catalog.VariantUpdate{IsActive: ptr(false)})
		if err != nil || got.PriceIDR != 70000 || got.IsActive {
			t.Fatalf("deactivate = %+v, %v", got, err)
		}
		if _, err := s.UpdateVariant(ctx, id, catalog.VariantUpdate{PriceIDR: ptr64(0)}); !errors.Is(err, catalog.ErrInvalid) {
			t.Fatalf("zero price: %v", err)
		}
		if _, err := s.UpdateVariant(ctx, uuid.New(), catalog.VariantUpdate{IsActive: ptr(true)}); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("unknown id: %v", err)
		}
	})
}

func TestPublicCatalog(t *testing.T) {
	ctx := context.Background()
	roast := time.Date(2026, 12, 18, 0, 0, 0, 0, jakarta)

	t.Run("[CAT-08] a product without stock stays listed, flagged unavailable", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		mustCreate(t, s, fields("empty"))
		list, err := s.PublicList(ctx, catalog.Filter{})
		if err != nil || len(list) != 1 || list[0].Available {
			t.Fatalf("list = %+v, %v", list, err)
		}
	})

	t.Run("[CAT-04][CAT-09] sellable stock makes it available and exposes the roast date and days since roasting", func(t *testing.T) {
		stock := fakeStock{}
		s, _ := setup(t, stock)
		p := mustCreate(t, s, fields("fresh"))
		stock[p.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
		got, err := s.PublicGet(ctx, "fresh")
		if err != nil || !got.Available || got.RoastedDaysAgo == nil || *got.RoastedDaysAgo != 3 {
			t.Fatalf("got = %+v, %v", got, err)
		}
		if got.RoastDate == nil || !got.RoastDate.Equal(roast) {
			t.Fatalf("roast date = %v", got.RoastDate)
		}
	})

	t.Run("[CAT-09] days since roasting count calendar days in Asia/Jakarta, not UTC", func(t *testing.T) {
		stock := fakeStock{}
		s, clk := setup(t, stock)
		p := mustCreate(t, s, fields("tz"))
		stock[p.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
		clk.Set(time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)) // 21 Dec 01:00 WIB
		got, _ := s.PublicGet(ctx, "tz")
		if *got.RoastedDaysAgo != 3 {
			t.Fatalf("days = %d, want 3 (21 Dec WIB minus 18 Dec)", *got.RoastedDaysAgo)
		}
		clk.Set(time.Date(2026, 12, 18, 16, 0, 0, 0, time.UTC)) // 18 Dec 23:00 WIB, same day as roast
		got, _ = s.PublicGet(ctx, "tz")
		if *got.RoastedDaysAgo != 0 {
			t.Fatalf("days = %d, want 0", *got.RoastedDaysAgo)
		}
	})

	t.Run("[CAT-07] an archived product is visible but never available, even with stock", func(t *testing.T) {
		stock := fakeStock{}
		s, _ := setup(t, stock)
		f := fields("past")
		f.IsArchived = true
		p := mustCreate(t, s, f)
		stock[p.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
		got, err := s.PublicGet(ctx, "past")
		if err != nil || got.Available || !got.IsArchived {
			t.Fatalf("got = %+v, %v", got, err)
		}
		list, _ := s.PublicList(ctx, catalog.Filter{})
		if len(list) != 1 {
			t.Fatalf("archived product missing from the public list")
		}
		avail, _ := s.PublicList(ctx, catalog.Filter{OnlyAvailable: true})
		if len(avail) != 0 {
			t.Fatalf("archived product listed as available: %+v", avail)
		}
	})

	t.Run("[CAT-05] an inactive product is hidden from the public but visible to admin", func(t *testing.T) {
		stock := fakeStock{}
		s, _ := setup(t, stock)
		f := fields("hidden")
		f.IsActive = false
		p := mustCreate(t, s, f)
		stock[p.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
		if list, _ := s.PublicList(ctx, catalog.Filter{}); len(list) != 0 {
			t.Fatalf("inactive product in public list: %+v", list)
		}
		if _, err := s.PublicGet(ctx, "hidden"); !errors.Is(err, catalog.ErrNotFound) {
			t.Fatalf("public get: %v", err)
		}
		if list, _ := s.AdminList(ctx); len(list) != 1 {
			t.Fatalf("admin list = %d, want 1", len(list))
		}
	})

	t.Run("[CAT-08] filters by type, series, and availability", func(t *testing.T) {
		stock := fakeStock{}
		s, _ := setup(t, stock)
		fa := fields("filter-daily")
		fb := fields("espresso-limited")
		fb.Type, fb.Series = "ESPRESSO", "LIMITED"
		a := mustCreate(t, s, fa)
		mustCreate(t, s, fb)
		stock[a.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}

		slugs := func(f catalog.Filter) []string {
			list, err := s.PublicList(ctx, f)
			if err != nil {
				t.Fatal(err)
			}
			var out []string
			for _, p := range list {
				out = append(out, p.Slug)
			}
			return out
		}
		if got := slugs(catalog.Filter{Type: "ESPRESSO"}); len(got) != 1 || got[0] != "espresso-limited" {
			t.Fatalf("type filter = %v", got)
		}
		if got := slugs(catalog.Filter{Series: "DAILY"}); len(got) != 1 || got[0] != "filter-daily" {
			t.Fatalf("series filter = %v", got)
		}
		if got := slugs(catalog.Filter{OnlyAvailable: true}); len(got) != 1 || got[0] != "filter-daily" {
			t.Fatalf("availability filter = %v", got)
		}
		if got := slugs(catalog.Filter{}); len(got) != 2 {
			t.Fatalf("no filter = %v", got)
		}
		if _, err := s.PublicList(ctx, catalog.Filter{Type: "NOPE"}); !errors.Is(err, catalog.ErrInvalid) {
			t.Fatalf("unknown type filter: %v", err)
		}
	})

	t.Run("[CAT-08] the list shows available products first, then sold out, then archived; newest first within a group", func(t *testing.T) {
		stock := fakeStock{}
		s, clk := setup(t, stock)
		mk := func(slug string, archived bool) catalog.Product {
			f := fields(slug)
			f.IsArchived = archived
			clk.Advance(time.Minute)
			return mustCreate(t, s, f)
		}
		oldSoldOut := mk("old-sold-out", false)
		_ = oldSoldOut
		archived := mk("archived", true)
		_ = archived
		availOld := mk("avail-old", false)
		newSoldOut := mk("new-sold-out", false)
		_ = newSoldOut
		availNew := mk("avail-new", false)
		stock[availOld.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}
		stock[availNew.ID] = catalog.Stock{Sellable: true, RoastDate: &roast}

		list, err := s.PublicList(ctx, catalog.Filter{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range list {
			got = append(got, p.Slug)
		}
		want := []string{"avail-new", "avail-old", "new-sold-out", "old-sold-out", "archived"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("order = %v, want %v", got, want)
		}
	})

	t.Run("[CAT-02] inactive variants are hidden from the public product but kept for admin", func(t *testing.T) {
		s, _ := setup(t, fakeStock{})
		p := mustCreate(t, s, fields("hv"))
		if _, err := s.UpdateVariant(ctx, p.Variants[0].ID, catalog.VariantUpdate{IsActive: ptr(false)}); err != nil {
			t.Fatal(err)
		}
		pub, _ := s.PublicGet(ctx, "hv")
		if len(pub.Variants) != 1 || pub.Variants[0].WeightG != 200 {
			t.Fatalf("public variants = %+v", pub.Variants)
		}
		adm, _ := s.GetProduct(ctx, p.ID)
		if len(adm.Variants) != 2 {
			t.Fatalf("admin variants = %+v", adm.Variants)
		}
	})

	t.Run("an availability failure is returned, not swallowed as 'unavailable'", func(t *testing.T) {
		s, _ := setup(t, errStock{})
		mustCreate(t, s, fields("err"))
		if _, err := s.PublicList(ctx, catalog.Filter{}); err == nil {
			t.Fatal("availability error swallowed")
		}
	})
}

func ptr[T any](v T) *T    { return &v }
func ptr64(v int64) *int64 { return &v }
