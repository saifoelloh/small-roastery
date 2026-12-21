package inventory_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"smallroastery/internal/inventory"
)

func TestReserveFIFOAcrossBatches(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	// Created newest-first so creation order and roast order differ.
	newest := f.roasted(p, 300, date(2026, 12, 20))
	oldest := f.roasted(p, 300, date(2026, 12, 18))
	middle := f.roasted(p, 300, date(2026, 12, 19))

	order := uuid.New()
	al, err := f.reserve(order, need(p, 700))
	if err != nil {
		t.Fatal(err)
	}
	want := []inventory.Allocation{{p, oldest.ID, 300}, {p, middle.ID, 300}, {p, newest.ID, 100}}
	if len(al) != 3 || al[0] != want[0] || al[1] != want[1] || al[2] != want[2] {
		t.Fatalf("[INV-10] allocations %+v, want %+v", al, want)
	}
	for id, wantAvail := range map[uuid.UUID]int{oldest.ID: 0, middle.ID: 0, newest.ID: 200} {
		if on, res, av := f.stock(id); av != wantAvail || on != 300 || res != 300-wantAvail {
			t.Errorf("[INV-09] batch %s on_hand=%d reserved=%d available=%d", id, on, res, av)
		}
	}
	// A second order continues in the batch that is left.
	al, err = f.reserve(uuid.New(), need(p, 150))
	if err != nil || len(al) != 1 || al[0].BatchID != newest.ID || al[0].Grams != 150 {
		t.Fatalf("[INV-10] second order: %+v %v", al, err)
	}
}

func TestReserveSameRoastDateTieBreaksByCreation(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	first := f.roasted(p, 100, today)
	f.roasted(p, 100, today)
	al, err := f.reserve(uuid.New(), need(p, 50))
	if err != nil || al[0].BatchID != first.ID {
		t.Fatalf("[INV-10] tie on roast date: %+v %v", al, err)
	}
}

func TestReserveRestDays(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	f.rest.Store(2)
	fresh := f.roasted(p, 500, date(2026, 12, 20)) // ready on the 22nd
	if _, err := f.reserve(uuid.New(), need(p, 1)); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("[INV-11] batch still resting must not be reserved: %v", err)
	}
	if st, _ := f.svc.For(f.ctx, p); st.Sellable {
		t.Fatalf("[INV-11] resting batch must not be sellable: %+v", st)
	}
	ready := f.roasted(p, 500, date(2026, 12, 19)) // ready today (19 + 2 = 21)
	al, err := f.reserve(uuid.New(), need(p, 600))
	var ins *inventory.InsufficientError
	if !errors.As(err, &ins) || ins.Shortages[0].AvailableG != 500 || ins.Shortages[0].RequestedG != 600 {
		t.Fatalf("[INV-11] only the rested batch counts: %+v %v", al, err)
	}
	al, err = f.reserve(uuid.New(), need(p, 500))
	if err != nil || len(al) != 1 || al[0].BatchID != ready.ID {
		t.Fatalf("[INV-11] roast_date + rest_days == today is sellable: %+v %v", al, err)
	}
	f.rest.Store(1) // the freshest batch is now ready as well
	if al, err = f.reserve(uuid.New(), need(p, 1)); err != nil || al[0].BatchID != fresh.ID {
		t.Fatalf("[INV-11] rest_days change applies: %+v %v", al, err)
	}
}

func TestReserveUsesJakartaDay(t *testing.T) {
	// 20:00 UTC on the 20th is already the 21st in Jakarta.
	f := newFx(t)
	f.clk.Set(time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC))
	p := f.product("FILTER")
	f.rest.Store(2)
	f.roasted(p, 100, date(2026, 12, 19))
	if _, err := f.reserve(uuid.New(), need(p, 100)); err != nil {
		t.Fatalf("[INV-11] business day is Asia/Jakarta: %v", err)
	}
	f.clk.Set(time.Date(2026, 12, 20, 16, 59, 0, 0, time.UTC)) // 23:59 on the 20th in Jakarta
	q := f.product("FILTER")
	f.roasted(q, 100, date(2026, 12, 19))
	if _, err := f.reserve(uuid.New(), need(q, 100)); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("[INV-11] one minute before Jakarta midnight is still the 20th: %v", err)
	}
}

func TestReserveInsufficientIsAllOrNothing(t *testing.T) {
	f := newFx(t)
	a, b := f.product("FILTER"), f.product("ESPRESSO")
	ba := f.roasted(a, 500, today)
	f.roasted(b, 200, today)
	before := f.ledgerRows()

	_, err := f.reserve(uuid.New(), need(a, 500), need(b, 201))
	var ins *inventory.InsufficientError
	if !errors.Is(err, inventory.ErrInsufficient) || !errors.As(err, &ins) {
		t.Fatalf("[INV-09] want insufficient: %v", err)
	}
	if len(ins.Shortages) != 1 || ins.Shortages[0] != (inventory.Shortage{ProductID: b, RequestedG: 201, AvailableG: 200}) {
		t.Fatalf("[INV-09] shortage detail: %+v", ins.Shortages)
	}
	if f.ledgerRows() != before {
		t.Fatal("[INV-09] partial reservation was written")
	}
	if _, _, av := f.stock(ba.ID); av != 500 {
		t.Fatalf("[INV-09] product A was reserved despite B failing: %d", av)
	}

	// Both short: both reported.
	_, err = f.reserve(uuid.New(), need(a, 501), need(b, 201))
	if !errors.As(err, &ins) || len(ins.Shortages) != 2 {
		t.Fatalf("[INV-09] both shortages expected: %v", err)
	}
	// Exactly all available is fine.
	if _, err := f.reserve(uuid.New(), need(a, 500), need(b, 200)); err != nil {
		t.Fatalf("[INV-09] reserving exactly the available grams: %v", err)
	}
	// Product without any batch.
	if _, err := f.reserve(uuid.New(), need(f.product("FILTER"), 1)); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("[INV-09] no batch: %v", err)
	}
}

func TestReserveValidation(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	f.roasted(p, 100, today)
	for name, c := range map[string]struct {
		order uuid.UUID
		needs []inventory.Need
	}{
		"no needs":  {uuid.New(), nil},
		"zero gram": {uuid.New(), []inventory.Need{need(p, 0)}},
		"negative":  {uuid.New(), []inventory.Need{need(p, -5)}},
		"nil order": {uuid.Nil, []inventory.Need{need(p, 1)}},
	} {
		if _, err := f.reserve(c.order, c.needs...); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-09] %s: %v", name, err)
		}
	}
	// Repeated product lines are merged, not double counted against the check.
	if _, err := f.reserve(uuid.New(), need(p, 60), need(p, 60)); !errors.Is(err, inventory.ErrInsufficient) {
		t.Fatalf("[INV-09] 60+60 > 100: %v", err)
	}
	if _, err := f.reserve(uuid.New(), need(p, 60), need(p, 40)); err != nil {
		t.Fatalf("[INV-09] 60+40 == 100: %v", err)
	}
}

func TestReserveTwiceForSameOrderRejected(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	b := f.roasted(p, 100, today)
	order := uuid.New()
	if _, err := f.reserve(order, need(p, 10)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserve(order, need(p, 10)); !errors.Is(err, inventory.ErrAlreadyHeld) || !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-09] second reserve for a held order: %v", err)
	}
	if _, _, av := f.stock(b.ID); av != 90 {
		t.Fatalf("[INV-09] double reservation: available %d", av)
	}
}

func TestConcurrentReserveLastGrams(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	for round := range 5 {
		b := f.roasted(p, 100, date(2026, 12, 1+round)) // older rounds are drained first
		_ = b
		ok, errs := parallel(8, func(int) error {
			_, err := f.reserve(uuid.New(), need(p, 100))
			return err
		})
		if ok != 1 {
			t.Fatalf("[INV-09][E-01] round %d: %d of 8 reserved the last 100 g, want 1", round, ok)
		}
		for _, err := range errs {
			if !errors.Is(err, inventory.ErrInsufficient) {
				t.Fatalf("[E-01] loser error: %v", err)
			}
		}
		if _, _, av := f.stock(b.ID); av != 0 {
			t.Fatalf("[INV-09] available %d", av)
		}
	}
}

func TestConcurrentReserveNoDeadlockOnOppositeProductOrder(t *testing.T) {
	f := newFx(t)
	a, b := f.product("FILTER"), f.product("ESPRESSO")
	f.roasted(a, 10000, today)
	f.roasted(b, 10000, today)
	ok, errs := parallel(16, func(i int) error {
		if i%2 == 0 {
			_, err := f.reserve(uuid.New(), need(a, 10), need(b, 10))
			return err
		}
		_, err := f.reserve(uuid.New(), need(b, 10), need(a, 10))
		return err
	})
	if ok != 16 {
		t.Fatalf("[INV-09] product locks must be taken in id order; %d/16 ok: %v", ok, errs)
	}
}

func TestReleaseAndSoldExactlyOnce(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	older := f.roasted(p, 100, date(2026, 12, 19))
	newer := f.roasted(p, 100, date(2026, 12, 20))
	order := uuid.New()
	if _, err := f.reserve(order, need(p, 150)); err != nil {
		t.Fatal(err)
	}

	if err := f.release(order); err != nil {
		t.Fatal(err)
	}
	rows := f.ledgerRows()
	if err := f.release(order); err != nil {
		t.Fatalf("[INV-09] second release must be a no-op: %v", err)
	}
	if f.ledgerRows() != rows {
		t.Fatal("[INV-09] second release wrote ledger rows")
	}
	for _, b := range []uuid.UUID{older.ID, newer.ID} {
		if on, res, av := f.stock(b); on != 100 || res != 0 || av != 100 {
			t.Fatalf("[INV-09] after release: on_hand=%d reserved=%d available=%d", on, res, av)
		}
	}
	if err := f.sold(order); err != nil {
		t.Fatal(err)
	}
	if f.ledgerRows() != rows {
		t.Fatal("[INV-09] sold after release must not write (nothing is held)")
	}

	// Recover: reserve again after release, then sold twice.
	if _, err := f.reserve(order, need(p, 150)); err != nil {
		t.Fatalf("[INV-09] reapply after release: %v", err)
	}
	if err := f.sold(order); err != nil {
		t.Fatal(err)
	}
	rows = f.ledgerRows()
	if err := f.sold(order); err != nil {
		t.Fatal(err)
	}
	if f.ledgerRows() != rows {
		t.Fatal("[INV-09] second sold wrote ledger rows")
	}
	if err := f.release(order); err != nil || f.ledgerRows() != rows {
		t.Fatalf("[INV-09] release after sold must be a no-op: %v", err)
	}
	if on, res, av := f.stock(older.ID); on != 0 || res != 0 || av != 0 {
		t.Fatalf("[INV-09] sold batch: on_hand=%d reserved=%d available=%d", on, res, av)
	}
	if on, res, av := f.stock(newer.ID); on != 50 || res != 0 || av != 50 {
		t.Fatalf("[INV-09] sold batch: on_hand=%d reserved=%d available=%d", on, res, av)
	}
	if err := f.release(uuid.New()); err != nil {
		t.Fatalf("release of an unknown order: %v", err)
	}
}

func TestReleaseOnlyAffectsItsOwnOrder(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	b := f.roasted(p, 100, today)
	o1, o2 := uuid.New(), uuid.New()
	if _, err := f.reserve(o1, need(p, 30)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserve(o2, need(p, 20)); err != nil {
		t.Fatal(err)
	}
	if err := f.release(o1); err != nil {
		t.Fatal(err)
	}
	if on, res, av := f.stock(b.ID); on != 100 || res != 20 || av != 80 {
		t.Fatalf("[INV-09] on_hand=%d reserved=%d available=%d", on, res, av)
	}
}

func TestConcurrentReleaseAndSoldApplyOnce(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	b := f.roasted(p, 100, today)
	for round := range 5 {
		order := uuid.New()
		if _, err := f.reserve(order, need(p, 40)); err != nil {
			t.Fatal(err)
		}
		before, _, _ := f.stock(b.ID)
		parallel(6, func(i int) error {
			if i%2 == 0 {
				return f.release(order)
			}
			return f.sold(order)
		})
		on, res, av := f.stock(b.ID)
		sold := before - on
		if res != 0 || (sold != 0 && sold != 40) || on+av < 0 || av != on {
			t.Fatalf("[INV-09] round %d: on_hand=%d reserved=%d available=%d (release xor sold exactly once)", round, on, res, av)
		}
		// restore whatever was sold so the loop keeps stock
		if sold == 40 {
			if _, err := f.svc.Adjust(f.ctx, actor, b.ID, 40, "restock for test"); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestReserveRollsBackWithCallerTx(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	b := f.roasted(p, 100, today)
	err := f.inTx(func(tx pgx.Tx) error {
		if _, err := f.svc.Reserve(f.ctx, tx, uuid.New(), []inventory.Need{need(p, 60)}); err != nil {
			return err
		}
		return errors.New("later step failed")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if _, _, av := f.stock(b.ID); av != 100 {
		t.Fatalf("[INV-09] reservation outlived the caller's rollback: %d", av)
	}
}

func TestAdjust(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	b := f.roasted(p, 100, today)
	if _, err := f.reserve(uuid.New(), need(p, 80)); err != nil { // on_hand 100, reserved 80, available 20
		t.Fatal(err)
	}
	adj := func(g int, reason string) (inventory.Stock, error) {
		return f.svc.Adjust(f.ctx, actor, b.ID, g, reason)
	}
	for name, c := range map[string]struct {
		g      int
		reason string
	}{
		"empty reason":      {5, ""},
		"blank reason":      {5, "    "},
		"2-char reason":     {5, "ab"},
		"301-char reason":   {5, strings.Repeat("x", 301)},
		"zero grams":        {0, "recount"},
		"grams above max":   {1_000_001, "recount"},
		"grams below min":   {-1_000_001, "recount"},
		"control character": {5, "ab\x00c"},
	} {
		if _, err := adj(c.g, c.reason); !errors.Is(err, inventory.ErrInvalid) {
			t.Errorf("[INV-08] %s: %v", name, err)
		}
	}
	if _, err := adj(-21, "spilled"); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-09] -21 would push available (20) below zero: %v", err)
	}
	if _, err := adj(-1000, "spilled"); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-09] -1000 would push on_hand below zero: %v", err)
	}
	if on, res, av := f.stock(b.ID); on != 100 || res != 80 || av != 20 {
		t.Fatalf("[INV-09] rejected adjustments changed stock: %d %d %d", on, res, av)
	}
	st, err := adj(-20, "  spilled in transit  ")
	if err != nil || st.OnHandG != 80 || st.ReservedG != 80 || st.AvailableG != 0 || st.BatchID != b.ID {
		t.Fatalf("[INV-09] -20 == available must be allowed: %+v %v", st, err)
	}
	var note string
	if err := f.pool.QueryRow(f.ctx, `SELECT note FROM stock_ledger WHERE kind = 'adjustment' ORDER BY id DESC LIMIT 1`).Scan(&note); err != nil || note != "spilled in transit" {
		t.Fatalf("[INV-08] reason stored as %q (%v)", note, err)
	}
	if st, err = adj(25, "found a bag"); err != nil || st.AvailableG != 25 || st.OnHandG != 105 {
		t.Fatalf("[INV-08] positive adjustment: %+v %v", st, err)
	}
	if _, err := f.svc.Adjust(f.ctx, actor, uuid.New(), 5, "recount"); !errors.Is(err, inventory.ErrNotFound) {
		t.Fatalf("unknown batch: %v", err)
	}
	planned := f.plan(f.lot(100).ID, p, 100)
	if _, err := f.svc.Adjust(f.ctx, actor, planned.ID, 5, "recount"); !errors.Is(err, inventory.ErrConflict) {
		t.Fatalf("[INV-03] adjusting a PLANNED batch: %v", err)
	}
}

func TestAvailability(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	if st, err := f.svc.For(f.ctx, p); err != nil || st.Sellable || st.RoastDate != nil {
		t.Fatalf("[CAT-08] no batch: %+v %v", st, err)
	}
	old := f.roasted(p, 100, date(2026, 12, 18))
	f.roasted(p, 100, date(2026, 12, 20))
	st, err := f.svc.For(f.ctx, p)
	if err != nil || !st.Sellable || st.RoastDate == nil || st.RoastDate.Format("2006-01-02") != "2026-12-18" {
		t.Fatalf("[INV-10] oldest batch is the one shipped: %+v %v", st, err)
	}
	order := uuid.New()
	if _, err := f.reserve(order, need(p, 100)); err != nil {
		t.Fatal(err)
	}
	if st, _ = f.svc.For(f.ctx, p); !st.Sellable || st.RoastDate.Format("2006-01-02") != "2026-12-20" {
		t.Fatalf("[INV-10] fully reserved batch is skipped: %+v", st)
	}
	if _, err := f.reserve(uuid.New(), need(p, 100)); err != nil {
		t.Fatal(err)
	}
	if st, _ = f.svc.For(f.ctx, p); st.Sellable || st.RoastDate != nil {
		t.Fatalf("[CAT-08] everything reserved: %+v", st)
	}
	if err := f.release(order); err != nil {
		t.Fatal(err)
	}
	if st, _ = f.svc.For(f.ctx, p); !st.Sellable || st.RoastDate.Format("2006-01-02") != "2026-12-18" {
		t.Fatalf("[INV-09] released stock is sellable again: %+v (%s)", st, old.ID)
	}
	if st, _ := f.svc.For(f.ctx, uuid.New()); st.Sellable {
		t.Fatal("unknown product sellable")
	}
}

func TestReport(t *testing.T) {
	f := newFx(t)
	p := f.product("FILTER")
	lot := f.lot(2000)
	b1 := f.plan(lot.ID, p, 1000)
	b1, _ = f.svc.CompleteBatch(f.ctx, actor, b1.ID, 850, date(2026, 12, 19))
	planned := f.plan(lot.ID, p, 500)
	empty := f.plan(lot.ID, p, 100)
	if _, err := f.svc.CompleteBatch(f.ctx, actor, empty.ID, 50, date(2026, 12, 20)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Adjust(f.ctx, actor, empty.ID, -50, "all gone"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reserve(uuid.New(), need(p, 100)); err != nil {
		t.Fatal(err)
	}

	r, err := f.svc.Report(f.ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lots) != 1 || r.Lots[0].WeightG != 2000 || r.Lots[0].CommittedG != 1600 || r.Lots[0].RemainingG != 400 {
		t.Fatalf("[INV-13] lots: %+v", r.Lots)
	}
	if len(r.Batches) != 1 {
		t.Fatalf("[INV-13] empty batches hidden by default, planned never shown: %+v (planned %s)", r.Batches, planned.ID)
	}
	bl := r.Batches[0]
	if bl.BatchID != b1.ID || bl.OnHandG != 850 || bl.ReservedG != 100 || bl.AvailableG != 750 || bl.GreenG != 1000 || bl.RoastedG != 850 ||
		bl.ShrinkPctActual == nil || *bl.ShrinkPctActual != 15 || bl.ProductName == "" {
		t.Fatalf("[INV-13] batch line: %+v", bl)
	}
	r, _ = f.svc.Report(f.ctx, true)
	if len(r.Batches) != 2 {
		t.Fatalf("[INV-13] include_empty: %+v", r.Batches)
	}
}
