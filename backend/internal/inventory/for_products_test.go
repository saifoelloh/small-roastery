package inventory_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/inventory"
)

func TestForProducts(t *testing.T) {
	f := newFx(t)
	f.rest.Store(2) // today is 2026-12-21, so roast dates up to 2026-12-19 have finished resting
	a, b, resting, empty := f.product("FILTER"), f.product("FILTER"), f.product("FILTER"), f.product("FILTER")
	f.roasted(a, 600, date(2026, 12, 17))
	f.roasted(a, 400, date(2026, 12, 18))
	f.roasted(a, 3000, date(2026, 12, 20)) // still resting
	f.roasted(b, 250, date(2026, 12, 18))
	f.roasted(resting, 900, date(2026, 12, 20))
	ids := []uuid.UUID{a, b, resting, empty, uuid.New()}

	t.Run("[CAT-14] sums the sellable grams per product in one call; resting and unknown products have none", func(t *testing.T) {
		got, err := f.svc.ForProducts(f.ctx, ids)
		if err != nil {
			t.Fatal(err)
		}
		want := map[uuid.UUID]int{a: 1000, b: 250, resting: 0, empty: 0, ids[4]: 0}
		for id, g := range want {
			if got[id].SellableG != g || got[id].Sellable != (g > 0) {
				t.Errorf("product %s: %+v, want %d g", id, got[id], g)
			}
		}
		if rd := got[a].RoastDate; rd == nil || rd.Format("2006-01-02") != "2026-12-17" {
			t.Errorf("roast date of a = %v, want 2026-12-17", rd)
		}
	})

	t.Run("[CAT-14] what is reported is what Reserve can hold, and a reservation lowers it", func(t *testing.T) {
		if _, err := f.reserve(uuid.New(), need(a, 300)); err != nil {
			t.Fatal(err)
		}
		got, err := f.svc.ForProducts(f.ctx, []uuid.UUID{a})
		if err != nil || got[a].SellableG != 700 {
			t.Fatalf("after reserving 300 g: %+v %v, want 700 g", got[a], err)
		}
		_, err = f.reserve(uuid.New(), need(a, 701))
		var short *inventory.InsufficientError
		if !errors.As(err, &short) || short.Shortages[0].AvailableG != 700 {
			t.Fatalf("reserve 701 g: %v, want a shortage reporting 700 g", err)
		}
		if _, err := f.reserve(uuid.New(), need(a, 700)); err != nil {
			t.Fatalf("reserve 700 g: %v", err)
		}
		if got, _ := f.svc.ForProducts(f.ctx, []uuid.UUID{a}); got[a].Sellable || got[a].SellableG != 0 {
			t.Fatalf("everything reserved: %+v", got[a])
		}
	})

	t.Run("[CAT-14] For agrees with ForProducts and an empty list is an empty answer", func(t *testing.T) {
		one, err := f.svc.For(f.ctx, b)
		many, _ := f.svc.ForProducts(f.ctx, []uuid.UUID{b})
		if err != nil || one.SellableG != 250 || one.SellableG != many[b].SellableG {
			t.Fatalf("For = %+v, ForProducts = %+v", one, many[b])
		}
		if none, err := f.svc.ForProducts(f.ctx, nil); err != nil || len(none) != 0 {
			t.Fatalf("empty list: %v %v", none, err)
		}
	})
}
