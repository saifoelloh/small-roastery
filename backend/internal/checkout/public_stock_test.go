package checkout_test

import (
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/catalog"
	"smallroastery/internal/checkout"
	"smallroastery/internal/settings"
)

// TestPublicStockMatchesCreateOrder ties the numbers the storefront gets to what createOrder enforces.
func TestPublicStockMatchesCreateOrder(t *testing.T) {
	f := newFx(t)
	f.update(settings.Patch{RestDays: ptr(1)}) // today is 2026-12-22, so roast dates up to 2026-12-21 are sellable
	f.roasted(f.gayo, 150, date(2026, 12, 20))
	f.roasted(f.gayo, 2000, date(2026, 12, 22)) // still resting: neither buyable nor shown
	cat := catalog.NewService(f.pool, f.clk, f.inv)

	view := func() (int, map[int]bool) {
		t.Helper()
		var slug string
		if err := f.pool.QueryRow(f.ctx, `SELECT slug FROM products WHERE id = $1`, f.gayo).Scan(&slug); err != nil {
			t.Fatal(err)
		}
		p, err := cat.PublicGet(f.ctx, slug)
		if err != nil {
			t.Fatal(err)
		}
		sizes := map[int]bool{}
		for _, v := range p.Variants {
			sizes[v.WeightG] = v.InStock
		}
		return p.AvailableG, sizes
	}
	one := func(variant uuid.UUID) checkout.Input {
		return f.input(func(in *checkout.Input) { in.Items = []checkout.Item{{VariantID: variant, Qty: 1}} })
	}

	if g, sizes := view(); g != 150 || !sizes[100] || sizes[250] {
		t.Fatalf("[CAT-14] before ordering: available_g=%d in_stock=%v, want 150 with only the 100 g size", g, sizes)
	}
	f.reject(one(f.v250), checkout.ErrOutOfStock)
	f.mustCreate(one(f.v100))
	if g, sizes := view(); g != 50 || sizes[100] || sizes[250] {
		t.Fatalf("[CAT-14] after reserving 100 g: available_g=%d in_stock=%v, want 50 and nothing in stock", g, sizes)
	}
	f.reject(one(f.v100), checkout.ErrOutOfStock)

	// An oversized order must not be a way to read the exact stock above the public cap.
	f.roasted(f.gayo, 5450, date(2026, 12, 20)) // 50 g left plus this is 5500 g
	fail := f.reject(f.input(func(in *checkout.Input) {
		in.Items = []checkout.Item{{VariantID: f.v100, Qty: 20}, {VariantID: f.v250, Qty: 20}}
	}), checkout.ErrOutOfStock)
	for _, s := range fail.Shortages {
		if want := catalog.MaxPublicStockG / s.WeightG; s.AvailableQty != want {
			t.Fatalf("[CAT-14] %d g available_qty = %d, want %d (capped)", s.WeightG, s.AvailableQty, want)
		}
	}
}
