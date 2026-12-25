package catalog_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/inventory"
	"smallroastery/internal/testutil"
)

// spyStock counts how the catalog asks inventory for stock.
type spyStock struct {
	inv           *inventory.Service
	single, batch atomic.Int32
}

func (s *spyStock) For(ctx context.Context, id uuid.UUID) (catalog.Stock, error) {
	s.single.Add(1)
	return s.inv.For(ctx, id)
}

func (s *spyStock) ForProducts(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]catalog.Stock, error) {
	s.batch.Add(1)
	return s.inv.ForProducts(ctx, ids)
}

type stockFx struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	inv  *inventory.Service
	cat  *catalog.Service
	spy  *spyStock
	rest atomic.Int32
}

// newStockFx wires the catalog to real inventory on a real database; today is 2026-12-21 in Jakarta.
func newStockFx(t *testing.T) *stockFx {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC))
	f := &stockFx{t: t, ctx: context.Background(), pool: pool}
	f.inv = inventory.New(pool, clk, inventory.Config{RestDays: func(context.Context) (int, error) { return int(f.rest.Load()), nil }})
	f.spy = &spyStock{inv: f.inv}
	f.cat = catalog.NewService(pool, clk, f.spy)
	return f
}

// product creates an active product with the given sizes (grams) and roasts batches (each a roast date and grams).
func (f *stockFx) product(slug string, sizes []int, mod func(*catalog.Fields), batches ...batchSpec) catalog.Product {
	f.t.Helper()
	fl := fields(slug)
	if mod != nil {
		mod(&fl)
	}
	vs := make([]catalog.VariantInput, len(sizes))
	for i, w := range sizes {
		vs[i] = catalog.VariantInput{WeightG: w, PriceIDR: int64(w) * 600}
	}
	p, err := f.cat.CreateProduct(f.ctx, fl, vs)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, b := range batches {
		green := b.grams + b.grams/5 + 1
		lot, err := f.inv.CreateLot(f.ctx, "t", inventory.LotInput{Supplier: "S", WeightG: green, PricePerKgIDR: 100000, ReceivedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			f.t.Fatal(err)
		}
		pb, err := f.inv.PlanBatch(f.ctx, "t", inventory.BatchPlan{LotID: lot.ID, ProductID: p.ID, GreenG: green, PlannedFor: b.date})
		if err != nil {
			f.t.Fatal(err)
		}
		if _, err := f.inv.CompleteBatch(f.ctx, "t", pb.ID, b.grams, b.date); err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

type batchSpec struct {
	grams int
	date  time.Time
}

func roasted(grams, day int) batchSpec {
	return batchSpec{grams, time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC)}
}

func inStock(p catalog.PublicProduct) map[int]bool {
	m := map[int]bool{}
	for _, v := range p.Variants {
		m[v.WeightG] = v.InStock
	}
	return m
}

func equalSizes(a, b map[int]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestPublicStockFields(t *testing.T) {
	f := newStockFx(t)
	f.product("small", []int{100, 250, 1000}, nil, roasted(600, 18))
	f.product("big", []int{100, 10000}, nil, roasted(6000, 18), roasted(6000, 19))
	f.product("edge-1000", []int{1000, 1001}, nil, roasted(1000, 18))
	for _, c := range []struct {
		slug  string
		grams int
	}{{"cap-4999", 4999}, {"cap-5000", 5000}, {"cap-5001", 5001}} {
		f.product(c.slug, []int{100}, nil, roasted(c.grams, 18))
	}

	want := map[string]struct {
		grams int
		sizes map[int]bool
	}{
		"small":     {600, map[int]bool{100: true, 250: true, 1000: false}},
		"big":       {5000, map[int]bool{100: true, 10000: true}}, // the 10000 g size fits the real 12000 g, not the capped 5000 g
		"edge-1000": {1000, map[int]bool{1000: true, 1001: false}},
		"cap-4999":  {4999, map[int]bool{100: true}},
		"cap-5000":  {5000, map[int]bool{100: true}},
		"cap-5001":  {5000, map[int]bool{100: true}},
	}
	check := func(t *testing.T, via string, p catalog.PublicProduct) {
		t.Helper()
		w, ok := want[p.Slug]
		if !ok {
			t.Fatalf("%s: unexpected product %s", via, p.Slug)
		}
		if p.AvailableG != w.grams || !equalSizes(inStock(p), w.sizes) || !p.Available {
			t.Errorf("%s %s: available_g=%d in_stock=%v available=%v, want %d %v true", via, p.Slug, p.AvailableG, inStock(p), p.Available, w.grams, w.sizes)
		}
	}

	t.Run("[CAT-14] PublicGet: available_g is capped at 5000 while in_stock uses the real stock", func(t *testing.T) {
		for slug := range want {
			p, err := f.cat.PublicGet(f.ctx, slug)
			if err != nil {
				t.Fatal(err)
			}
			check(t, "get", p)
		}
	})
	t.Run("[CAT-14] PublicList and Search give the same numbers", func(t *testing.T) {
		list, err := f.cat.PublicList(f.ctx, catalog.Filter{})
		if err != nil || len(list) != len(want) {
			t.Fatalf("list: %d items, %v", len(list), err)
		}
		for _, p := range list {
			check(t, "list", p)
		}
		res, err := f.cat.Search(f.ctx, catalog.Query{PageSize: 48})
		if err != nil || len(res.Items) != len(want) {
			t.Fatalf("search: %d items, %v", len(res.Items), err)
		}
		for _, p := range res.Items {
			check(t, "search", p)
		}
	})
}

func TestPublicAvailableMeansASizeFits(t *testing.T) {
	f := newStockFx(t)
	only250 := f.product("only-250", []int{100, 250}, nil, roasted(150, 18))
	f.product("fits-100", []int{100, 250}, nil, roasted(150, 18))
	f.product("sold-out", []int{100}, nil)
	f.product("archived", []int{100}, func(fl *catalog.Fields) { fl.IsArchived = true }, roasted(3000, 18))
	for _, v := range only250.Variants {
		if v.WeightG == 100 {
			off := false
			if _, err := f.cat.UpdateVariant(f.ctx, v.ID, catalog.VariantUpdate{IsActive: &off}); err != nil {
				t.Fatal(err)
			}
		}
	}

	t.Run("[CAT-14] available is true only when an active size is in stock", func(t *testing.T) {
		for slug, want := range map[string]struct {
			available bool
			grams     int
		}{"only-250": {false, 150}, "fits-100": {true, 150}, "sold-out": {false, 0}, "archived": {false, 3000}} {
			p, err := f.cat.PublicGet(f.ctx, slug)
			if err != nil {
				t.Fatal(err)
			}
			if p.Available != want.available || p.AvailableG != want.grams {
				t.Errorf("%s: available=%v available_g=%d, want %v %d", slug, p.Available, p.AvailableG, want.available, want.grams)
			}
		}
		p, _ := f.cat.PublicGet(f.ctx, "only-250")
		if got := inStock(p); !equalSizes(got, map[int]bool{250: false}) {
			t.Errorf("the inactive 100 g size must not be listed, in_stock = %v", got)
		}
	})

	t.Run("[CAT-14] the availability filter and the ordering follow the same rule", func(t *testing.T) {
		res, err := f.cat.Search(f.ctx, catalog.Query{Filter: catalog.Filter{OnlyAvailable: true}})
		if err != nil || len(res.Items) != 1 || res.Items[0].Slug != "fits-100" {
			t.Fatalf("search available=true: %v %v", slugs(res.Items), err)
		}
		list, err := f.cat.PublicList(f.ctx, catalog.Filter{OnlyAvailable: true})
		if err != nil || len(list) != 1 || list[0].Slug != "fits-100" {
			t.Fatalf("list available=true: %v %v", slugs(list), err)
		}
		all, _ := f.cat.Search(f.ctx, catalog.Query{})
		if all.Items[0].Slug != "fits-100" || all.Items[len(all.Items)-1].Slug != "archived" {
			t.Fatalf("order = %v, want buyable first and archived last", slugs(all.Items))
		}
	})
}

func slugs(ps []catalog.PublicProduct) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Slug
	}
	return out
}

func TestPublicStockHonoursRestDays(t *testing.T) {
	f := newStockFx(t)
	f.rest.Store(2) // roast dates up to 2026-12-19 are sellable today
	f.product("resting", []int{100, 1000}, nil, roasted(500, 18), roasted(3000, 21))

	p, err := f.cat.PublicGet(f.ctx, "resting")
	if err != nil || p.AvailableG != 500 || !equalSizes(inStock(p), map[int]bool{100: true, 1000: false}) {
		t.Fatalf("[CAT-14][INV-11] resting batch counted: %+v %v, want 500 g and only the 100 g size", inStock(p), err)
	}
	f.rest.Store(0)
	if p, _ = f.cat.PublicGet(f.ctx, "resting"); p.AvailableG != 3500 || !p.Variants[1].InStock {
		t.Fatalf("[CAT-14] rested batch missing: available_g=%d in_stock=%v", p.AvailableG, inStock(p))
	}
}

func TestPublicStockIsOneQuery(t *testing.T) {
	f := newStockFx(t)
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		f.product(s, []int{100}, nil, roasted(500, 18))
	}
	calls := map[string]func() error{
		"search": func() error { _, err := f.cat.Search(f.ctx, catalog.Query{}); return err },
		"list":   func() error { _, err := f.cat.PublicList(f.ctx, catalog.Filter{}); return err },
		"get":    func() error { _, err := f.cat.PublicGet(f.ctx, "a"); return err },
	}
	for name, call := range calls {
		t.Run("[CAT-14] "+name+" asks inventory once for all products", func(t *testing.T) {
			f.spy.single.Store(0)
			f.spy.batch.Store(0)
			if err := call(); err != nil {
				t.Fatal(err)
			}
			if f.spy.batch.Load() != 1 || f.spy.single.Load() != 0 {
				t.Fatalf("batch calls = %d, single calls = %d, want 1 and 0", f.spy.batch.Load(), f.spy.single.Load())
			}
		})
	}
}
