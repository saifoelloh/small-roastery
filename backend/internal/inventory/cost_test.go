package inventory_test

import (
	"testing"

	"smallroastery/internal/inventory"
)

func TestBatchCostRounding(t *testing.T) { // INV-14
	for name, c := range map[string]struct {
		greenG int
		price  int64
		want   int64
	}{
		"exact":                    {1000, 150000, 150000},
		"half kg":                  {500, 150000, 75000},
		"just below half":          {1, 499, 0},
		"exactly half rounds up":   {1, 500, 1},
		"above half":               {1, 501, 1},
		"3 g at 1500/kg is 4.5":    {3, 1500, 5},
		"7 g at 1499/kg is 10.493": {7, 1499, 10},
		"max lot size no overflow": {1_000_000, 100_000_000, 100_000_000_000},
		"price 1 per kg":           {1000, 1, 1},
		"zero grams":               {0, 150000, 0},
		"negative grams":           {-100, 150000, 0},
		"zero price":               {100, 0, 0},
		"negative price":           {100, -150000, 0},
	} {
		if got := inventory.BatchCost(c.greenG, c.price); got != c.want {
			t.Errorf("[INV-14] %s: BatchCost(%d, %d) = %d, want %d", name, c.greenG, c.price, got, c.want)
		}
	}
}

func TestCostPerKgRoastedRounding(t *testing.T) { // INV-14
	for name, c := range map[string]struct {
		greenG, roastedG int
		price            int64
		want             int64
		ok               bool
	}{
		"no shrink":             {1000, 1000, 150000, 150000, true},
		"15% shrink exact":      {1000, 850, 150000, 176471, true}, // 176470.588
		"half rounds up":        {1, 2, 3, 2, true},                // 1.5
		"just below half":       {1, 3, 1, 0, true},                // 0.333
		"exactly .5 at 1/2":     {1, 2, 1, 1, true},                // 0.5
		"exact division":        {1000, 800, 160000, 200000, true},
		"max sizes no overflow": {1_000_000, 1, 100_000_000, 100_000_000_000_000, true},
		"roasted zero":          {1000, 0, 150000, 0, false},
		"roasted negative":      {1000, -5, 150000, 0, false},
		"green zero":            {0, 100, 150000, 0, false},
		"price zero":            {100, 100, 0, 0, false},
		"price negative":        {100, 100, -1, 0, false},
	} {
		got, ok := inventory.CostPerKgRoasted(c.greenG, c.price, c.roastedG)
		if got != c.want || ok != c.ok {
			t.Errorf("[INV-14] %s: CostPerKgRoasted(%d, %d, %d) = %d, %v; want %d, %v", name, c.greenG, c.price, c.roastedG, got, ok, c.want, c.ok)
		}
	}
}

func TestBatchCostFollowsItsOwnLotPrice(t *testing.T) { // INV-14, CR-02
	f := newFx(t)
	p := f.product("FILTER")
	cheap := f.lot(1000) // 150000 / kg
	dear, err := f.svc.CreateLot(f.ctx, actor, inventory.LotInput{Supplier: "Gayo Farm", WeightG: 1000, PricePerKgIDR: 180000, ReceivedAt: today})
	if err != nil {
		t.Fatal(err)
	}
	a, b := f.plan(cheap.ID, p, 500), f.plan(dear.ID, p, 500)
	if a.CostIDR != 75000 || b.CostIDR != 90000 {
		t.Fatalf("[INV-14] planned cost: %d and %d", a.CostIDR, b.CostIDR)
	}
	if a.CostPerKgRoastedIDR != nil || b.CostPerKgRoastedIDR != nil {
		t.Fatalf("[INV-14] cost per roasted kg needs roasted grams: %v %v", a.CostPerKgRoastedIDR, b.CostPerKgRoastedIDR)
	}
	a, err = f.svc.CompleteBatch(f.ctx, actor, a.ID, 400, today)
	if err != nil || a.CostIDR != 75000 || a.CostPerKgRoastedIDR == nil || *a.CostPerKgRoastedIDR != 187500 {
		t.Fatalf("[INV-14] completed cheap batch: %+v %v", a, err)
	}
	b, err = f.svc.CompleteBatch(f.ctx, actor, b.ID, 425, today)
	if err != nil || b.CostIDR != 90000 || b.CostPerKgRoastedIDR == nil || *b.CostPerKgRoastedIDR != 211765 { // 211764.7
		t.Fatalf("[INV-14] completed dear batch: %+v %v", b, err)
	}
	page, err := f.svc.ListBatches(f.ctx, inventory.BatchFilter{})
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("list: %+v %v", page, err)
	}
	for _, it := range page.Items {
		if it.ID == a.ID && it.CostIDR != 75000 || it.ID == b.ID && it.CostIDR != 90000 {
			t.Errorf("[INV-14] list cost of %s = %d", it.ID, it.CostIDR)
		}
	}
	r, err := f.svc.Report(f.ctx, true)
	if err != nil || len(r.Batches) != 2 {
		t.Fatalf("report: %+v %v", r, err)
	}
	for _, l := range r.Batches {
		wantCost, wantPerKg := int64(75000), int64(187500)
		if l.BatchID == b.ID {
			wantCost, wantPerKg = 90000, 211765
		}
		if l.CostIDR != wantCost || l.CostPerKgRoastedIDR != wantPerKg {
			t.Errorf("[INV-14] report line %s: %d, %d; want %d, %d", l.BatchID, l.CostIDR, l.CostPerKgRoastedIDR, wantCost, wantPerKg)
		}
	}
}

func TestBatchCostFollowsCorrectedLotPrice(t *testing.T) { // INV-14
	f := newFx(t)
	lot := f.lot(1000)
	b := f.plan(lot.ID, f.product("FILTER"), 500)
	in := lot.LotInput
	in.PricePerKgIDR = 200000
	if _, err := f.svc.UpdateLot(f.ctx, actor, lot.ID, in); err != nil {
		t.Fatal(err)
	}
	page, err := f.svc.ListBatches(f.ctx, inventory.BatchFilter{})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != b.ID || page.Items[0].CostIDR != 100000 {
		t.Fatalf("[INV-14] cost is derived from the lot's current price: %+v %v", page, err)
	}
}
