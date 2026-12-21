package inventory_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/inventory"
)

func TestLedgerAppendOnly(t *testing.T) {
	f := newFx(t)
	b := f.roasted(f.product("FILTER"), 1000, today)

	for _, stmt := range []string{
		`UPDATE stock_ledger SET note = 'x'`,
		`UPDATE stock_ledger SET available_delta_g = 1`,
		`DELETE FROM stock_ledger`,
		`TRUNCATE stock_ledger`,
	} {
		if _, err := f.pool.Exec(f.ctx, stmt); err == nil {
			t.Errorf("[INV-07] %q must be rejected", stmt)
		}
	}
	if on, _, av := f.stock(b.ID); on != 1000 || av != 1000 {
		t.Fatalf("[INV-07] ledger changed: on_hand=%d available=%d", on, av)
	}
	if _, err := f.pool.Exec(f.ctx, `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 5, 5, 'count fix')`, b.ID); err != nil {
		t.Fatalf("[INV-07] INSERT must stay allowed: %v", err)
	}
}

func TestLedgerShapeConstraints(t *testing.T) {
	f := newFx(t)
	b := f.roasted(f.product("FILTER"), 1000, today)
	order := uuid.New()
	cases := []struct {
		name string
		sql  string
		args []any
		ok   bool
	}{
		{"unknown kind", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, 'bogus', 1, 1)`, nil, false},
		{"reserve with order", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'reserve', -5, 0)`, []any{order}, true},
		{"reserve without order", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, 'reserve', -5, 0)`, nil, false},
		{"reserve positive", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'reserve', 5, 0)`, []any{order}, false},
		{"release negative", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'release', -5, 0)`, []any{order}, false},
		{"sold moves available", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'sold', -5, -5)`, []any{order}, false},
		{"sold on_hand only", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'sold', 0, -5)`, []any{order}, true},
		{"adjustment without note", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, 'adjustment', 5, 5)`, nil, false},
		{"adjustment 2-char note", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 5, 5, 'ab')`, nil, false},
		{"adjustment 3-char note", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 5, 5, 'abc')`, nil, true},
		{"adjustment 301-char note", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 5, 5, '` + strings.Repeat("x", 301) + `')`, nil, false},
		{"adjustment zero", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 0, 0, 'abc')`, nil, false},
		{"adjustment splits deltas", `INSERT INTO stock_ledger (batch_id, kind, available_delta_g, on_hand_delta_g, note) VALUES ($1, 'adjustment', 5, 4, 'abc')`, nil, false},
		{"roast_in with order", `INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g) VALUES ($1, $2, 'roast_in', 5, 5)`, []any{order}, false},
	}
	for _, c := range cases {
		_, err := f.pool.Exec(f.ctx, c.sql, append([]any{b.ID}, c.args...)...)
		if (err == nil) != c.ok {
			t.Errorf("[INV-08] %s: err=%v, want ok=%v", c.name, err, c.ok)
		}
	}
}

func TestSchemaBatchConstraints(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	p := f.product("FILTER")
	ins := func(status string, green int, roasted, roastDate, shrink any) error {
		_, err := f.pool.Exec(f.ctx, `INSERT INTO roast_batches (green_lot_id, product_id, status, green_g, expected_roasted_g, roasted_g, roast_date, shrink_pct_actual, planned_for)
			VALUES ($1, $2, $3, $4, 0, $5, $6, $7, '2026-12-21')`, lot.ID, p, status, green, roasted, roastDate, shrink)
		return err
	}
	if err := ins("PLANNED", 100, nil, nil, nil); err != nil {
		t.Fatalf("valid planned batch rejected: %v", err)
	}
	for name, err := range map[string]error{
		"[INV-04] roasted above green":     ins("ROASTED", 100, 101, "2026-12-21", 0),
		"[INV-04] ROASTED without grams":   ins("ROASTED", 100, nil, "2026-12-21", 0),
		"[INV-04] ROASTED without date":    ins("ROASTED", 100, 90, nil, 10),
		"[INV-02] unknown status":          ins("DONE", 100, nil, nil, nil),
		"[CAT-13] green zero":              ins("PLANNED", 0, nil, nil, nil),
		"[CAT-13] green above 1,000,000 g": ins("PLANNED", 1_000_001, nil, nil, nil),
	} {
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := ins("ROASTED", 100, 100, "2026-12-21", 0); err != nil {
		t.Errorf("[INV-04] roasted == green must be allowed: %v", err)
	}
}

func TestInputLimitsLot(t *testing.T) {
	f := newFx(t)
	base := inventory.LotInput{Supplier: "Gayo", WeightG: 1000, PricePerKgIDR: 100000, ReceivedAt: today}
	mut := func(fn func(*inventory.LotInput)) inventory.LotInput { in := base; fn(&in); return in }
	good := []inventory.LotInput{
		base,
		mut(func(i *inventory.LotInput) { i.Supplier = strings.Repeat("s", 120) }),
		mut(func(i *inventory.LotInput) { i.WeightG = 1 }),
		mut(func(i *inventory.LotInput) { i.WeightG = 10_000_000 }),
		mut(func(i *inventory.LotInput) { i.PricePerKgIDR = 1 }),
		mut(func(i *inventory.LotInput) { i.PricePerKgIDR = 100_000_000 }),
		mut(func(i *inventory.LotInput) { i.Note = strings.Repeat("n", 500) }),
	}
	bad := []inventory.LotInput{
		mut(func(i *inventory.LotInput) { i.Supplier = "" }),
		mut(func(i *inventory.LotInput) { i.Supplier = "   " }),
		mut(func(i *inventory.LotInput) { i.Supplier = strings.Repeat("s", 121) }),
		mut(func(i *inventory.LotInput) { i.Supplier = "a\x00b" }),
		mut(func(i *inventory.LotInput) { i.WeightG = 0 }),
		mut(func(i *inventory.LotInput) { i.WeightG = -5 }),
		mut(func(i *inventory.LotInput) { i.WeightG = 10_000_001 }),
		mut(func(i *inventory.LotInput) { i.PricePerKgIDR = 0 }),
		mut(func(i *inventory.LotInput) { i.PricePerKgIDR = 100_000_001 }),
		mut(func(i *inventory.LotInput) { i.Note = strings.Repeat("n", 501) }),
		mut(func(i *inventory.LotInput) { i.ReceivedAt = date(1999, 1, 1) }),
	}
	for i, in := range good {
		if _, err := f.svc.CreateLot(f.ctx, actor, in); err != nil {
			t.Errorf("[INV-01] good #%d rejected: %v", i, err)
		}
	}
	for i, in := range bad {
		if _, err := f.svc.CreateLot(f.ctx, actor, in); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-01] bad #%d: err=%v, want ErrInvalid", i, err)
		}
	}
}

func TestLotCRUD(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	if lot.RemainingG != 1000 || lot.CommittedG != 0 || lot.ID == uuid.Nil {
		t.Fatalf("[INV-01] new lot: %+v", lot)
	}
	got, err := f.svc.GetLot(f.ctx, lot.ID)
	if err != nil || got.Supplier != "Gayo Farm" || got.PricePerKgIDR != 150000 || !got.ReceivedAt.Equal(today) {
		t.Fatalf("[INV-01] get: %+v %v", got, err)
	}
	if _, err := f.svc.GetLot(f.ctx, uuid.New()); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("[INV-01] unknown lot: %v", err)
	}

	f.lot(500)
	page, err := f.svc.ListLots(f.ctx, "", 1, 1)
	if err != nil || page.Total != 2 || len(page.Items) != 1 || page.PageSize != 1 {
		t.Fatalf("[INV-01] list paging: %+v %v", page, err)
	}
	if _, err := f.svc.CreateLot(f.ctx, actor, inventory.LotInput{Supplier: "Toraja", WeightG: 100, PricePerKgIDR: 1, ReceivedAt: today}); err != nil {
		t.Fatal(err)
	}
	if page, _ := f.svc.ListLots(f.ctx, "tora", 1, 20); page.Total != 1 || page.Items[0].Supplier != "Toraja" {
		t.Fatalf("[INV-01] supplier search: %+v", page)
	}
	for _, bad := range [][2]int{{-1, 20}, {1, -1}, {1, 101}} {
		if _, err := f.svc.ListLots(f.ctx, "", bad[0], bad[1]); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-01] page=%d size=%d: %v", bad[0], bad[1], err)
		}
	}

	p := f.product("FILTER")
	f.plan(lot.ID, p, 600)
	in := inventory.LotInput{Supplier: "Gayo Farm", WeightG: 599, PricePerKgIDR: 150000, ReceivedAt: today}
	if _, err := f.svc.UpdateLot(f.ctx, actor, lot.ID, in); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-15] weight below committed: %v", err)
	}
	in.WeightG = 600
	up, err := f.svc.UpdateLot(f.ctx, actor, lot.ID, in)
	if err != nil || up.WeightG != 600 || up.RemainingG != 0 || up.CommittedG != 600 {
		t.Fatalf("[INV-15] weight == committed must be allowed: %+v %v", up, err)
	}
	if _, err := f.svc.UpdateLot(f.ctx, actor, uuid.New(), in); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("update unknown lot: %v", err)
	}
	if err := f.svc.DeleteLot(f.ctx, actor, lot.ID); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-01] delete lot with batches: %v", err)
	}
	free := f.lot(100)
	if err := f.svc.DeleteLot(f.ctx, actor, free.ID); err != nil {
		t.Fatalf("[INV-01] delete empty lot: %v", err)
	}
	if err := f.svc.DeleteLot(f.ctx, actor, free.ID); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("[INV-01] delete twice: %v", err)
	}
}

func TestAuditOnMoneyAndStockActions(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	p := f.product("FILTER")
	b := f.plan(lot.ID, p, 500)
	b, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, 400, today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Adjust(f.ctx, actor, b.ID, -10, "spilled"); err != nil {
		t.Fatal(err)
	}
	rows, err := f.pool.Query(f.ctx, `SELECT action, actor FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var a, who string
		if err := rows.Scan(&a, &who); err != nil {
			t.Fatal(err)
		}
		if who != actor {
			t.Errorf("[ADM-06] actor %q", who)
		}
		got = append(got, a)
	}
	want := []string{"inventory.lot.create", "inventory.batch.plan", "inventory.batch.complete", "inventory.stock.adjust"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("[ADM-06] audit actions %v, want %v", got, want)
	}
}
