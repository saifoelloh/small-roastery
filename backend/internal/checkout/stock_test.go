package checkout_test

import (
	"reflect"
	"sort"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/settings"
)

func (f *fx) available(batch uuid.UUID) int {
	f.t.Helper()
	return f.count(`SELECT COALESCE(SUM(available_delta_g), 0) FROM stock_ledger WHERE batch_id = $1`, batch)
}

func TestInsufficientStock(t *testing.T) {
	t.Run("[CHK-06] short stock rejects with per-line shortages and leaves nothing behind", func(t *testing.T) {
		f := newFx(t)
		b := f.roasted(f.gayo, 150, date(2026, 12, 20))
		fail := f.reject(f.input(), checkout.ErrOutOfStock)
		want := []checkout.Shortage{
			{ProductID: f.gayo, VariantID: f.v100, ProductName: "Gayo Honey", WeightG: 100, RequestedQty: 2, AvailableQty: 1},
			{ProductID: f.gayo, VariantID: f.v250, ProductName: "Gayo Honey", WeightG: 250, RequestedQty: 1, AvailableQty: 0},
		}
		got := fail.Shortages
		sort.Slice(got, func(i, j int) bool { return got[i].WeightG < got[j].WeightG })
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("shortages = %+v, want %+v", got, want)
		}
		f.nothingLeaked()
		if f.available(b) != 150 {
			t.Fatalf("batch available = %d, want the untouched 150", f.available(b))
		}
	})

	t.Run("[CHK-06] no stock at all reports zero available", func(t *testing.T) {
		f := newFx(t)
		fail := f.reject(f.input(func(i *checkout.Input) { i.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}} }), checkout.ErrOutOfStock)
		if len(fail.Shortages) != 1 || fail.Shortages[0].AvailableQty != 0 || fail.Shortages[0].RequestedQty != 1 {
			t.Fatalf("shortages = %+v", fail.Shortages)
		}
		f.nothingLeaked()
	})

	t.Run("[CHK-06] one short product means no reservation for the others", func(t *testing.T) {
		f := newFx(t)
		gayoBatch := f.roasted(f.gayo, 100, date(2026, 12, 20))
		espBatch := f.roasted(f.espresso, 200, date(2026, 12, 20))
		fail := f.reject(f.input(func(i *checkout.Input) {
			i.Items = []checkout.Item{{VariantID: f.vEsp, Qty: 1}, {VariantID: f.v100, Qty: 2}} // espresso fits, gayo needs 200 of 100
		}), checkout.ErrOutOfStock)
		if len(fail.Shortages) != 1 || fail.Shortages[0].ProductID != f.gayo {
			t.Fatalf("shortages = %+v, want only Gayo", fail.Shortages)
		}
		f.nothingLeaked()
		if f.available(gayoBatch) != 100 || f.available(espBatch) != 200 {
			t.Fatalf("available gayo=%d espresso=%d, want 100 and 200 untouched", f.available(gayoBatch), f.available(espBatch))
		}
	})

	t.Run("[INV-11] a batch still resting is not sellable", func(t *testing.T) {
		f := newFx(t)
		f.roasted(f.gayo, 2000, date(2026, 12, 21))
		f.update(settings.Patch{RestDays: ptr(2)}) // sellable from 2026-12-23
		f.reject(f.input(), checkout.ErrOutOfStock)
		f.update(settings.Patch{RestDays: ptr(1)}) // sellable from 2026-12-22
		f.mustCreate(f.input())
	})

	t.Run("[CHK-06] exact fit succeeds and the next buyer is rejected", func(t *testing.T) {
		f := newFx(t)
		b := f.roasted(f.gayo, 450, date(2026, 12, 20))
		f.mustCreate(f.input())
		if f.available(b) != 0 {
			t.Fatalf("available = %d, want 0", f.available(b))
		}
		f.reject(f.input(func(i *checkout.Input) { i.Items = []checkout.Item{{VariantID: f.v100, Qty: 1}} }), checkout.ErrOutOfStock)
	})
}

func TestFIFOAllocation(t *testing.T) {
	f := newFx(t)
	older := f.roasted(f.gayo, 150, date(2026, 12, 18))
	newer := f.roasted(f.gayo, 300, date(2026, 12, 20))
	res := f.mustCreate(f.input()) // 450 g: 200 g in one item, 250 g in another

	perBatch := func(q string) map[uuid.UUID]int {
		out := map[uuid.UUID]int{}
		rows, err := f.pool.Query(f.ctx, q, res.OrderID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var b uuid.UUID
			var g int
			if err := rows.Scan(&b, &g); err != nil {
				t.Fatal(err)
			}
			out[b] = g
		}
		return out
	}
	t.Run("[INV-10] the oldest roast date is used up first", func(t *testing.T) {
		got := perBatch(`SELECT batch_id, -SUM(available_delta_g)::int FROM stock_ledger WHERE order_id = $1 AND kind = 'reserve' GROUP BY batch_id`)
		if !reflect.DeepEqual(got, map[uuid.UUID]int{older: 150, newer: 300}) {
			t.Fatalf("reserved per batch = %v, want {older: 150, newer: 300}", got)
		}
	})
	t.Run("[INV-10][ORD-08] allocations per batch equal the ledger reservation", func(t *testing.T) {
		got := perBatch(`SELECT a.batch_id, SUM(a.grams)::int FROM order_item_allocations a JOIN order_items i ON i.id = a.order_item_id WHERE i.order_id = $1 GROUP BY a.batch_id`)
		if !reflect.DeepEqual(got, map[uuid.UUID]int{older: 150, newer: 300}) {
			t.Fatalf("allocated per batch = %v, want {older: 150, newer: 300}", got)
		}
	})
	t.Run("[INV-10] every item is covered in full by its own allocations", func(t *testing.T) {
		got := map[int]int{}
		rows, err := f.pool.Query(f.ctx, `SELECT i.weight_g_snapshot * i.quantity, SUM(a.grams)::int FROM order_items i
JOIN order_item_allocations a ON a.order_item_id = i.id WHERE i.order_id = $1 GROUP BY i.id, i.weight_g_snapshot, i.quantity`, res.OrderID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var need, have int
			if err := rows.Scan(&need, &have); err != nil {
				t.Fatal(err)
			}
			got[need] = have
		}
		if !reflect.DeepEqual(got, map[int]int{200: 200, 250: 250}) {
			t.Fatalf("need -> allocated = %v, want {200: 200, 250: 250}", got)
		}
	})
	t.Run("[INV-09] stock reflects the reservation", func(t *testing.T) {
		if f.available(older) != 0 || f.available(newer) != 0 {
			t.Fatalf("available older=%d newer=%d, want 0 and 0", f.available(older), f.available(newer))
		}
	})
}

func TestTwoProductsInOneOrder(t *testing.T) {
	f := newFx(t)
	gb := f.roasted(f.gayo, 500, date(2026, 12, 20))
	eb := f.roasted(f.espresso, 500, date(2026, 12, 20))
	res := f.mustCreate(f.input(func(i *checkout.Input) {
		i.Items = []checkout.Item{{VariantID: f.vEsp, Qty: 2}, {VariantID: f.v100, Qty: 1}}
	}))
	if res.SubtotalIDR != 2*80000+50000 || f.available(gb) != 400 || f.available(eb) != 100 {
		t.Fatalf("subtotal=%d gayo available=%d espresso available=%d, want 210000, 400, 100", res.SubtotalIDR, f.available(gb), f.available(eb))
	}
	if f.row(res.OrderNumber).WeightG != 600 {
		t.Fatalf("weight = %d, want 500 g coffee + 100 g tare", f.row(res.OrderNumber).WeightG)
	}
}
