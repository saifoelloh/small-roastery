package inventory_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"smallroastery/internal/inventory"
)

func TestPlanBatchEstimateAndNoStock(t *testing.T) {
	f := newFx(t)
	lot := f.lot(10000)
	filter, espresso := f.product("FILTER"), f.product("ESPRESSO")

	b := f.plan(lot.ID, filter, 1001)
	if b.Status != "PLANNED" || b.ExpectedRoastedG != 850 || b.RoastedG != nil || b.RoastDate != nil || b.ShrinkPctActual != nil {
		t.Fatalf("[INV-02] filter plan (1001 x 85%% = 850.85 floors to 850): %+v", b)
	}
	e := f.plan(lot.ID, espresso, 1000)
	if e.ExpectedRoastedG != 820 {
		t.Fatalf("[INV-12] espresso uses its own shrink (18%%): %+v", e)
	}
	if n := f.ledgerRows(); n != 0 {
		t.Fatalf("[INV-03] plan wrote %d ledger rows", n)
	}
	if st, err := f.svc.For(f.ctx, filter); err != nil || st.Sellable {
		t.Fatalf("[INV-03] planned batch must not be sellable: %+v %v", st, err)
	}
}

func TestPlanBatchValidation(t *testing.T) {
	f := newFx(t)
	lot := f.lot(2_000_000)
	p := f.product("FILTER")
	plan := func(mut func(*inventory.BatchPlan)) error {
		in := inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 100, PlannedFor: today}
		mut(&in)
		_, err := f.svc.PlanBatch(f.ctx, actor, in)
		return err
	}
	for name, mut := range map[string]func(*inventory.BatchPlan){
		"green 0":        func(i *inventory.BatchPlan) { i.GreenG = 0 },
		"green negative": func(i *inventory.BatchPlan) { i.GreenG = -1 },
		"green > max":    func(i *inventory.BatchPlan) { i.GreenG = 1_000_001 },
		"profile long":   func(i *inventory.BatchPlan) { i.Profile = strings.Repeat("p", 121) },
	} {
		if err := plan(mut); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-02] %s: %v", name, err)
		}
	}
	for name, mut := range map[string]func(*inventory.BatchPlan){
		"green 1":         func(i *inventory.BatchPlan) { i.GreenG = 1 },
		"green 1,000,000": func(i *inventory.BatchPlan) { i.GreenG = 1_000_000 },
		"profile 120":     func(i *inventory.BatchPlan) { i.Profile = strings.Repeat("p", 120) },
	} {
		if err := plan(mut); err != nil {
			t.Errorf("[INV-02] %s rejected: %v", name, err)
		}
	}
	if err := plan(func(i *inventory.BatchPlan) { i.LotID = uuid.New() }); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("[INV-02] unknown lot: %v", err)
	}
	if err := plan(func(i *inventory.BatchPlan) { i.ProductID = uuid.New() }); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("[INV-16] unknown product: %v", err)
	}
}

func TestLotCapacityBoundary(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	p := f.product("FILTER")
	f.plan(lot.ID, p, 600)
	_, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 401, PlannedFor: today})
	if !errors.Is(err, inventory.ErrConflict) || !errors.Is(err, inventory.ErrLotExceeded) {
		t.Fatalf("[INV-06] 600+401 > 1000 must be rejected: %v", err)
	}
	b := f.plan(lot.ID, p, 400) // exactly full is allowed
	if got, _ := f.svc.GetLot(f.ctx, lot.ID); got.CommittedG != 1000 || got.RemainingG != 0 {
		t.Fatalf("[INV-15] lot after full: %+v", got)
	}
	if _, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 1, PlannedFor: today}); !errors.Is(err, inventory.ErrLotExceeded) {
		t.Fatalf("[INV-06] one gram over a full lot: %v", err)
	}

	// CANCELLED batches release their green; ROASTED batches keep it.
	if _, err := f.svc.CancelBatch(f.ctx, actor, b.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.GetLot(f.ctx, lot.ID); got.CommittedG != 600 {
		t.Fatalf("[INV-15] cancelled batch still committed: %+v", got)
	}
	again := f.plan(lot.ID, p, 400)
	if _, err := f.svc.CompleteBatch(f.ctx, actor, again.ID, 340, today); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.svc.GetLot(f.ctx, lot.ID); got.CommittedG != 1000 {
		t.Fatalf("[INV-15] ROASTED batch must stay committed: %+v", got)
	}
	if _, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 1, PlannedFor: today}); !errors.Is(err, inventory.ErrLotExceeded) {
		t.Fatalf("[INV-15] ROASTED batch must count toward the lot: %v", err)
	}
}

func TestConcurrentPlanOnNearlyFullLot(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	for round := range 8 {
		lot := f.lot(1000)
		f.plan(lot.ID, p, 500)
		ok, errs := parallel(2, func(int) error {
			_, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 300, PlannedFor: today})
			return err
		})
		if ok != 1 {
			t.Fatalf("[INV-15][E-13] round %d: %d of 2 concurrent plans succeeded, want exactly 1", round, ok)
		}
		if !errors.Is(errs[0], inventory.ErrLotExceeded) {
			t.Fatalf("[INV-15] loser error: %v", errs[0])
		}
		if got, _ := f.svc.GetLot(f.ctx, lot.ID); got.CommittedG != 800 {
			t.Fatalf("[INV-15] committed %d, want 800", got.CommittedG)
		}
	}
	// Many small plans racing for a lot with room for exactly 5.
	lot := f.lot(500)
	ok, _ := parallel(12, func(int) error {
		_, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: p, GreenG: 100, PlannedFor: today})
		return err
	})
	if got, _ := f.svc.GetLot(f.ctx, lot.ID); ok != 5 || got.CommittedG != 500 {
		t.Fatalf("[INV-15] %d plans succeeded, committed %d; want 5 and 500", ok, got.CommittedG)
	}
}

func TestCompleteBatch(t *testing.T) {
	f := newFx(t)
	lot := f.lot(2000)
	p := f.product("FILTER")
	b := f.plan(lot.ID, p, 1000)

	for name, g := range map[string]int{"zero": 0, "negative": -1, "above green (E-09)": 1001, "above max": 1_000_001} {
		if _, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, g, today); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-04] roasted %s: %v", name, err)
		}
	}
	if n := f.ledgerRows(); n != 0 {
		t.Fatalf("[INV-05] rejected completes wrote %d ledger rows", n)
	}
	if _, err := f.svc.CompleteBatch(f.ctx, actor, uuid.New(), 100, today); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("[INV-04] unknown batch: %v", err)
	}

	done, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, 840, date(2026, 12, 20))
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != "ROASTED" || done.RoastedG == nil || *done.RoastedG != 840 || done.RoastDate == nil || !done.RoastDate.Equal(date(2026, 12, 20)) {
		t.Fatalf("[INV-04] completed: %+v", done)
	}
	if done.ShrinkPctActual == nil || *done.ShrinkPctActual != 16.0 {
		t.Fatalf("[INV-04] shrink actual = 1 - 840/1000 = 16%%: %v", done.ShrinkPctActual)
	}
	if on, res, av := f.stock(b.ID); on != 840 || res != 0 || av != 840 {
		t.Fatalf("[INV-05] stock after complete: on_hand=%d reserved=%d available=%d", on, res, av)
	}
	var kind string
	if err := f.pool.QueryRow(f.ctx, `SELECT kind FROM stock_ledger WHERE batch_id = $1`, b.ID).Scan(&kind); err != nil || kind != "roast_in" {
		t.Fatalf("[INV-08] ledger kind %q %v", kind, err)
	}
	if got, _ := f.svc.GetLot(f.ctx, lot.ID); got.CommittedG != 1000 || got.RemainingG != 1000 {
		t.Fatalf("[INV-05] green remaining must drop by the batch green: %+v", got)
	}

	if _, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, 840, today); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-05] completing twice: %v", err)
	}
	if on, _, _ := f.stock(b.ID); on != 840 {
		t.Fatalf("[INV-05] second complete changed stock to %d", on)
	}

	c := f.plan(lot.ID, p, 100)
	if _, err := f.svc.CancelBatch(f.ctx, actor, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.CompleteBatch(f.ctx, actor, c.ID, 80, today); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-04] completing a CANCELLED batch: %v", err)
	}

	full := f.plan(lot.ID, p, 100)
	if got, err := f.svc.CompleteBatch(f.ctx, actor, full.ID, 100, today); err != nil || *got.ShrinkPctActual != 0 {
		t.Fatalf("[INV-04] roasted == green (0%% shrink) must be allowed: %+v %v", got, err)
	}
}

func TestCompleteBatchAtomic(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	b := f.plan(lot.ID, f.product("FILTER"), 1000)

	// A trigger makes the ledger insert fail after the batch row was already updated.
	for _, stmt := range []string{
		`CREATE FUNCTION boom() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'boom'; END $$`,
		`CREATE TRIGGER boom BEFORE INSERT ON stock_ledger FOR EACH ROW EXECUTE FUNCTION boom()`,
	} {
		if _, err := f.pool.Exec(f.ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, 840, today); err == nil {
		t.Fatal("[INV-05] complete must fail when the ledger write fails")
	}
	got, err := f.svc.ListBatches(f.ctx, inventory.BatchFilter{LotID: &lot.ID})
	if err != nil || len(got.Items) != 1 {
		t.Fatal(err, got)
	}
	if bt := got.Items[0]; bt.Status != "PLANNED" || bt.RoastedG != nil || bt.RoastDate != nil || bt.ShrinkPctActual != nil {
		t.Fatalf("[INV-05] batch changed despite failure: %+v", bt)
	}
	var audits int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM audit_logs WHERE action = 'inventory.batch.complete'`).Scan(&audits); err != nil || audits != 0 {
		t.Fatalf("[INV-05] audit row survived the rollback: %d %v", audits, err)
	}
	if n := f.ledgerRows(); n != 0 {
		t.Fatalf("[INV-05] ledger rows: %d", n)
	}
}

func TestCancelBatch(t *testing.T) {
	f := newFx(t)
	lot := f.lot(1000)
	p := f.product("FILTER")
	b := f.plan(lot.ID, p, 500)
	got, err := f.svc.CancelBatch(f.ctx, actor, b.ID)
	if err != nil || got.Status != "CANCELLED" {
		t.Fatalf("[INV-02] cancel: %+v %v", got, err)
	}
	if _, err := f.svc.CancelBatch(f.ctx, actor, b.ID); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-02] cancel twice: %v", err)
	}
	roasted := f.roasted(p, 100, today)
	if _, err := f.svc.CancelBatch(f.ctx, actor, roasted.ID); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-02] cancelling a ROASTED batch must use adjustment: %v", err)
	}
	if _, err := f.svc.CancelBatch(f.ctx, actor, uuid.New()); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("[INV-02] unknown: %v", err)
	}
}

func TestListBatchesFilters(t *testing.T) {
	f := newFx(t)
	lot := f.lot(5000)
	p1, p2 := f.product("FILTER"), f.product("ESPRESSO")
	a := f.plan(lot.ID, p1, 100)
	f.plan(lot.ID, p2, 100)
	if _, err := f.svc.CancelBatch(f.ctx, actor, a.ID); err != nil {
		t.Fatal(err)
	}
	list := func(fl inventory.BatchFilter) inventory.BatchPage {
		t.Helper()
		pg, err := f.svc.ListBatches(f.ctx, fl)
		if err != nil {
			t.Fatal(err)
		}
		return pg
	}
	if pg := list(inventory.BatchFilter{}); pg.Total != 2 || pg.Page != 1 || pg.PageSize != 20 {
		t.Fatalf("all: %+v", pg)
	}
	if pg := list(inventory.BatchFilter{Status: "CANCELLED"}); pg.Total != 1 || pg.Items[0].ID != a.ID {
		t.Fatalf("status filter: %+v", pg)
	}
	if pg := list(inventory.BatchFilter{ProductID: &p2}); pg.Total != 1 || pg.Items[0].ProductID != p2 {
		t.Fatalf("product filter: %+v", pg)
	}
	if pg := list(inventory.BatchFilter{PageSize: 1, Page: 2}); len(pg.Items) != 1 || pg.Total != 2 {
		t.Fatalf("paging: %+v", pg)
	}
	if _, err := f.svc.ListBatches(f.ctx, inventory.BatchFilter{Status: "NOPE"}); !errors.Is(err, inventory.ErrInvalid) {
		t.Fatalf("bad status: %v", err)
	}
	if _, err := f.svc.ListBatches(f.ctx, inventory.BatchFilter{PageSize: 101}); !errors.Is(err, inventory.ErrInvalid) {
		t.Fatalf("bad page size: %v", err)
	}
}

func TestShrinkFuncError(t *testing.T) {
	f := newFx(t)
	boom := errors.New("settings down")
	svc := inventory.New(f.pool, f.clk, inventory.Config{ShrinkBP: func(context.Context, string) (int, error) { return 0, boom }})
	lot := f.lot(1000)
	if _, err := svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot.ID, ProductID: f.product("FILTER"), GreenG: 100, PlannedFor: today}); !errors.Is(err, boom) {
		t.Fatalf("[INV-12] settings failure must surface: %v", err)
	}
}
