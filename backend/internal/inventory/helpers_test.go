package inventory_test

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/inventory"
	"smallroastery/internal/testutil"
)

const actor = "owner@roastery.id"

// now is 15:00 on 2026-12-21 in Jakarta.
var now = time.Date(2026, 12, 21, 8, 0, 0, 0, time.UTC)

type fx struct {
	t    *testing.T
	ctx  context.Context
	pool *pgxpool.Pool
	svc  *inventory.Service
	clk  *clock.Fake
	rest *atomic.Int32
}

func newFx(t *testing.T) *fx {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	return newFxOn(t, pool, now)
}

func newFxOn(t *testing.T, pool *pgxpool.Pool, at time.Time) *fx {
	t.Helper()
	clk := clock.NewFake(at)
	rest := &atomic.Int32{}
	svc := inventory.New(pool, clk, inventory.Config{
		ShrinkBP: func(_ context.Context, typ string) (int, error) {
			if typ == "ESPRESSO" {
				return 1800, nil
			}
			return 1500, nil
		},
		RestDays: func(context.Context) (int, error) { return int(rest.Load()), nil },
	})
	return &fx{t: t, ctx: context.Background(), pool: pool, svc: svc, clk: clk, rest: rest}
}

var seq atomic.Int64

func (f *fx) product(typ string) uuid.UUID {
	f.t.Helper()
	n := seq.Add(1)
	var id uuid.UUID
	err := f.pool.QueryRow(f.ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ($1, $2, $3, 'DAILY', false) RETURNING id`,
		fmt.Sprintf("p-%d", n), fmt.Sprintf("Product %d", n), typ).Scan(&id)
	if err != nil {
		f.t.Fatal(err)
	}
	return id
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// today is the Jakarta business date of now.
var today = date(2026, 12, 21)

func (f *fx) lot(weightG int) inventory.Lot {
	f.t.Helper()
	l, err := f.svc.CreateLot(f.ctx, actor, inventory.LotInput{Supplier: "Gayo Farm", WeightG: weightG, PricePerKgIDR: 150000, ReceivedAt: today})
	if err != nil {
		f.t.Fatal(err)
	}
	return l
}

func (f *fx) plan(lot, product uuid.UUID, greenG int) inventory.Batch {
	f.t.Helper()
	b, err := f.svc.PlanBatch(f.ctx, actor, inventory.BatchPlan{LotID: lot, ProductID: product, GreenG: greenG, PlannedFor: today})
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

// roasted makes a ROASTED batch of the given roasted grams (green = roasted + 10%).
func (f *fx) roasted(product uuid.UUID, roastedG int, roastDate time.Time) inventory.Batch {
	f.t.Helper()
	green := roastedG + roastedG/10 + 1
	lot := f.lot(green)
	b := f.plan(lot.ID, product, green)
	b, err := f.svc.CompleteBatch(f.ctx, actor, b.ID, roastedG, roastDate)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f *fx) stock(batch uuid.UUID) (onHand, reserved, available int) {
	f.t.Helper()
	err := f.pool.QueryRow(f.ctx, `SELECT COALESCE(SUM(on_hand_delta_g),0), COALESCE(SUM(on_hand_delta_g-available_delta_g),0), COALESCE(SUM(available_delta_g),0) FROM stock_ledger WHERE batch_id = $1`, batch).
		Scan(&onHand, &reserved, &available)
	if err != nil {
		f.t.Fatal(err)
	}
	return
}

func (f *fx) ledgerRows() int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, `SELECT count(*) FROM stock_ledger`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// inTx runs fn in a transaction, committing only when fn returns nil.
func (f *fx) inTx(fn func(tx pgx.Tx) error) error {
	tx, err := f.pool.Begin(f.ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(f.ctx) //nolint:errcheck // no-op after commit
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(f.ctx)
}

// order inserts a real order row (ledger rows point at orders) and returns its id.
func (f *fx) order() uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	if err := testutil.EnsureOrder(f.ctx, f.pool, id); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// ensure makes sure the order exists before ledger rows reference it; safe to call from goroutines.
func (f *fx) ensure(order uuid.UUID) error { return testutil.EnsureOrder(f.ctx, f.pool, order) }

func (f *fx) reserve(order uuid.UUID, needs ...inventory.Need) ([]inventory.Allocation, error) {
	if err := f.ensure(order); err != nil {
		return nil, err
	}
	var out []inventory.Allocation
	err := f.inTx(func(tx pgx.Tx) (err error) {
		out, err = f.svc.Reserve(f.ctx, tx, order, needs)
		return err
	})
	return out, err
}

func (f *fx) release(order uuid.UUID) error {
	if err := f.ensure(order); err != nil {
		return err
	}
	return f.inTx(func(tx pgx.Tx) error { return f.svc.Release(f.ctx, tx, order) })
}

func (f *fx) sold(order uuid.UUID) error {
	if err := f.ensure(order); err != nil {
		return err
	}
	return f.inTx(func(tx pgx.Tx) error { return f.svc.Sold(f.ctx, tx, order) })
}

func need(p uuid.UUID, g int) inventory.Need { return inventory.Need{ProductID: p, Grams: g} }

// parallel runs n funcs at once and returns how many returned nil.
func parallel(n int, fn func(i int) error) (ok int, errs []error) {
	start := make(chan struct{})
	res := make(chan error, n)
	for i := range n {
		go func() {
			<-start
			res <- fn(i)
		}()
	}
	close(start)
	for range n {
		if err := <-res; err == nil {
			ok++
		} else {
			errs = append(errs, err)
		}
	}
	return ok, errs
}
