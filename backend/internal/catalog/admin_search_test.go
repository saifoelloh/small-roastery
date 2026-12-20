package catalog_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"smallroastery/internal/catalog"
)

func adminSlugs(r catalog.AdminResult) []string {
	out := make([]string, len(r.Items))
	for i, p := range r.Items {
		out[i] = p.Slug
	}
	return out
}

func adminSearch(t *testing.T, s *catalog.Service, q catalog.AdminQuery) catalog.AdminResult {
	t.Helper()
	r, err := s.AdminSearch(context.Background(), q)
	if err != nil {
		t.Fatalf("admin search %+v: %v", q, err)
	}
	return r
}

// adminSeed creates p01..p07 one minute apart; p07 is the newest.
func adminSeed(t *testing.T) *catalog.Service {
	t.Helper()
	s, clk := setup(t, catalog.NoStock{})
	ctx := context.Background()
	for i := 1; i <= 7; i++ {
		clk.Advance(time.Minute)
		f := fields(fmt.Sprintf("p%02d", i))
		f.Name = fmt.Sprintf("Coffee %02d", i)
		mustCreate(t, s, f)
	}
	_ = ctx
	return s
}

func TestAdminSearchPaging(t *testing.T) {
	s := adminSeed(t)

	t.Run("[ADM-09] pages hold page_size items, newest first, and every page reports the total", func(t *testing.T) {
		var seen []string
		for page, want := range map[int]int{1: 3, 2: 3, 3: 1} {
			r := adminSearch(t, s, catalog.AdminQuery{Page: page, PageSize: 3})
			if len(r.Items) != want || r.Total != 7 || r.Page != page || r.PageSize != 3 {
				t.Fatalf("page %d: %d items, total %d, page %d size %d", page, len(r.Items), r.Total, r.Page, r.PageSize)
			}
			seen = append(seen, adminSlugs(r)...)
		}
		slices.Sort(seen)
		if len(slices.Compact(slices.Clone(seen))) != 7 {
			t.Fatalf("pages overlap or miss products: %v", seen)
		}
		if got := adminSlugs(adminSearch(t, s, catalog.AdminQuery{Page: 1, PageSize: 3})); !slices.Equal(got, []string{"p07", "p06", "p05"}) {
			t.Fatalf("page 1 = %v, want newest first", got)
		}
		if got := adminSlugs(adminSearch(t, s, catalog.AdminQuery{Page: 3, PageSize: 3})); !slices.Equal(got, []string{"p01"}) {
			t.Fatalf("last page = %v", got)
		}
	})

	t.Run("[ADM-09] a page past the end is empty but still reports the total", func(t *testing.T) {
		r := adminSearch(t, s, catalog.AdminQuery{Page: 9, PageSize: 3})
		if len(r.Items) != 0 || r.Total != 7 {
			t.Fatalf("%d items, total %d", len(r.Items), r.Total)
		}
	})

	t.Run("[ADM-09] defaults are page 1 with 20 per page", func(t *testing.T) {
		r := adminSearch(t, s, catalog.AdminQuery{})
		if r.Page != 1 || r.PageSize != 20 || len(r.Items) != 7 {
			t.Fatalf("page %d size %d items %d", r.Page, r.PageSize, len(r.Items))
		}
	})

	t.Run("[ADM-09] each returned product carries its variants", func(t *testing.T) {
		r := adminSearch(t, s, catalog.AdminQuery{PageSize: 2})
		for _, p := range r.Items {
			if len(p.Variants) != 2 || p.Variants[0].WeightG != 100 {
				t.Fatalf("%s variants = %+v", p.Slug, p.Variants)
			}
		}
	})

	t.Run("[ADM-09] invalid paging, status, and sort are rejected", func(t *testing.T) {
		for _, q := range []catalog.AdminQuery{{Page: -1}, {PageSize: -1}, {PageSize: 101}, {Status: "deleted"}, {Sort: "random"}} {
			if _, err := s.AdminSearch(context.Background(), q); !errors.Is(err, catalog.ErrInvalid) {
				t.Errorf("%+v: err = %v, want ErrInvalid", q, err)
			}
		}
		if _, err := s.AdminSearch(context.Background(), catalog.AdminQuery{PageSize: 100}); err != nil {
			t.Errorf("page_size 100 must be allowed: %v", err)
		}
	})
}

func TestAdminSearchFilters(t *testing.T) {
	s, clk := setup(t, catalog.NoStock{})
	ctx := context.Background()
	mk := func(slug, name, origin string, mod func(*catalog.Fields)) {
		clk.Advance(time.Minute)
		f := fields(slug)
		f.Name, f.Origin = name, origin
		if mod != nil {
			mod(&f)
		}
		mustCreate(t, s, f)
	}
	mk("live-guji", "Guji Natural", "Guji, Ethiopia", nil)
	mk("old-kenya", "Kenya AA", "Kirinyaga", func(f *catalog.Fields) { f.IsArchived = true })
	mk("hidden-huila", "Huila Honey", "Huila", func(f *catalog.Fields) { f.IsActive = false })
	mk("both", "Both Flags", "Nowhere", func(f *catalog.Fields) { f.IsActive, f.IsArchived = false, true })
	_ = ctx

	t.Run("[ADM-09] status tabs split active, archived, and inactive", func(t *testing.T) {
		cases := map[string][]string{
			"":         {"both", "hidden-huila", "old-kenya", "live-guji"},
			"all":      {"both", "hidden-huila", "old-kenya", "live-guji"},
			"active":   {"live-guji"},
			"archived": {"both", "old-kenya"},
			"inactive": {"both", "hidden-huila"},
		}
		for status, want := range cases {
			r := adminSearch(t, s, catalog.AdminQuery{Status: status})
			if got := adminSlugs(r); !slices.Equal(got, want) || r.Total != len(want) {
				t.Errorf("status %q = %v (total %d), want %v", status, got, r.Total, want)
			}
		}
	})

	t.Run("[ADM-09] search matches name, slug, and origin, ignoring case and spaces around", func(t *testing.T) {
		for q, want := range map[string][]string{
			"GUJI":        {"live-guji"},    // name, slug, and origin all contain it
			"  kirinyaga": {"old-kenya"},    // origin only
			"hidden-":     {"hidden-huila"}, // slug only
			"honey":       {"hidden-huila"}, // name only
			"zzz":         nil,
		} {
			if got := adminSlugs(adminSearch(t, s, catalog.AdminQuery{Q: q})); !slices.Equal(got, want) {
				t.Errorf("q %q = %v, want %v", q, got, want)
			}
		}
	})

	t.Run("[ADM-09] LIKE wildcards in the search text are plain characters", func(t *testing.T) {
		for _, q := range []string{"%", "_", "g%i", "g_ji"} {
			if got := adminSearch(t, s, catalog.AdminQuery{Q: q}); got.Total != 0 {
				t.Errorf("q %q matched %v", q, adminSlugs(got))
			}
		}
	})

	t.Run("[ADM-09] search and status combine, and the total follows the filter", func(t *testing.T) {
		r := adminSearch(t, s, catalog.AdminQuery{Q: "o", Status: "archived", PageSize: 1})
		// "o" matches old-kenya (slug) and both (name/slug/origin); archived keeps both of them.
		if r.Total != 2 || len(r.Items) != 1 {
			t.Fatalf("total %d items %d", r.Total, len(r.Items))
		}
		if r := adminSearch(t, s, catalog.AdminQuery{Q: "guji", Status: "archived"}); r.Total != 0 {
			t.Fatalf("guji is not archived but total = %d", r.Total)
		}
	})

	t.Run("[ADM-09] sort by name is alphabetical, newest is the default", func(t *testing.T) {
		got := adminSlugs(adminSearch(t, s, catalog.AdminQuery{Sort: "name"}))
		if want := []string{"both", "live-guji", "hidden-huila", "old-kenya"}; !slices.Equal(got, want) {
			t.Fatalf("name sort = %v, want %v", got, want)
		}
		if got := adminSlugs(adminSearch(t, s, catalog.AdminQuery{Sort: "newest"})); got[0] != "both" {
			t.Fatalf("newest sort = %v", got)
		}
	})
}

func TestAdminSummary(t *testing.T) {
	s, clk := setup(t, catalog.NoStock{})
	ctx := context.Background()
	mk := func(slug string, mod func(*catalog.Fields)) catalog.Product {
		clk.Advance(time.Minute)
		f := fields(slug)
		if mod != nil {
			mod(&f)
		}
		return mustCreate(t, s, f)
	}
	mk("photo", func(f *catalog.Fields) { f.ImagePaths = []string{"/uploads/a.jpg"} })
	mk("nophoto", nil)
	mk("archived", func(f *catalog.Fields) { f.IsArchived = true; f.ImagePaths = []string{"/uploads/b.jpg"} })
	mk("hidden", func(f *catalog.Fields) { f.IsActive = false }) // no photo, but switched off: not a problem to fix
	deactivate := func(p catalog.Product) {
		for _, v := range p.Variants {
			if _, err := s.UpdateVariant(ctx, v.ID, catalog.VariantUpdate{IsActive: ptr(false)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	deactivate(mk("novariant", func(f *catalog.Fields) { f.ImagePaths = []string{"/uploads/c.jpg"} }))
	// Switched off AND without active sizes: still nothing to fix until it is switched back on.
	deactivate(mk("hidden-novariant", func(f *catalog.Fields) { f.IsActive = false; f.ImagePaths = []string{"/uploads/d.jpg"} }))

	want := catalog.AdminSummary{All: 6, Active: 3, Archived: 1, Inactive: 2, WithoutPhoto: 1, WithoutActiveVariant: 1}

	t.Run("[ADM-03] counts the whole catalog and what still needs fixing", func(t *testing.T) {
		if got := adminSearch(t, s, catalog.AdminQuery{}).Summary; got != want {
			t.Fatalf("summary = %+v, want %+v", got, want)
		}
	})

	t.Run("[ADM-03] the summary ignores search, status, and paging", func(t *testing.T) {
		got := adminSearch(t, s, catalog.AdminQuery{Q: "photo", Status: "archived", Page: 3, PageSize: 1}).Summary
		if got != want {
			t.Fatalf("summary = %+v, want %+v", got, want)
		}
	})
}
