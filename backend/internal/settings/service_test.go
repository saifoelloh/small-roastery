package settings_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/settings"
	"smallroastery/internal/testutil"
)

func newSvc(t *testing.T) (*settings.Service, *pgxpool.Pool, *clock.Fake) {
	t.Helper()
	pool := testutil.NewMigratedDB(t)
	clk := clock.NewFake(time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC))
	return settings.NewService(pool, clk), pool, clk
}

func patch(t *testing.T, s string) settings.Patch {
	t.Helper()
	p, err := settings.ParsePatch([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestDefaults(t *testing.T) { // ADM-05
	svc, _, _ := newSvc(t)
	got, err := svc.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, settings.Defaults()) {
		t.Fatalf("empty table must give Defaults(), got %+v", got)
	}
	d := got
	checks := []struct {
		name      string
		got, want any
	}{
		{"payment_ttl_hours", d.PaymentTTLHours, 24},
		{"daily_order_cap", d.DailyOrderCap, 20},
		{"shrink filter", d.ShrinkDefaultPct.Filter, 15.0},
		{"shrink espresso", d.ShrinkDefaultPct.Espresso, 15.0},
		{"rest_days", d.RestDays, 0},
		{"store_open", d.StoreOpen, true},
		{"instant_rounding", d.InstantRounding, int64(1000)},
		{"claim_extension_hours", d.ClaimExtensionHours, 6},
		{"claim_undo_seconds", d.ClaimUndoSeconds, 180},
		{"order_prefix", d.OrderPrefix, "RST"},
		{"completed_after_days", d.CompletedAfterDays, 7},
		{"rate_cache_ttl_h", d.RateCacheTTLH, 6},
		{"unique code", d.UniqueCodeRange, settings.UniqueCodeRange{Min: 101, Max: 999, ExtendedMin: 1001, ExtendedMax: 1999}},
		{"instant promise", d.ShippingPromise.Instant, settings.InstantPromise{WindowStart: "08:00", WindowEnd: "14:00", ShipDays: []int{1, 2, 3, 4, 5, 6}}},
		{"regular promise", d.ShippingPromise.Regular, settings.RegularPromise{Cutoff: "15:00", ShipDays: []int{1, 2, 3, 4, 5, 6}}},
		{"bank accounts is a non-nil list", d.BankAccounts != nil, true},
	}
	for _, c := range checks {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("default %s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestDefaultsAreIndependentCopies(t *testing.T) { // ADM-05
	a, b := settings.Defaults(), settings.Defaults()
	a.ShippingPromise.Regular.ShipDays[0] = 7
	if b.ShippingPromise.Regular.ShipDays[0] == 7 {
		t.Fatal("Defaults() shares slices between calls")
	}
	svc, _, _ := newSvc(t)
	g1, _ := svc.Get(t.Context())
	g1.ShippingPromise.Regular.ShipDays[0] = 7
	g2, _ := svc.Get(t.Context())
	if g2.ShippingPromise.Regular.ShipDays[0] == 7 {
		t.Fatal("mutating a returned snapshot leaked into the cache")
	}
}

func TestUpdatePersistsAndReads(t *testing.T) { // ADM-05, CAP-01
	svc, pool, _ := newSvc(t)
	got, err := svc.Update(t.Context(), "owner@x.id", patch(t, `{"daily_order_cap":35,"store_open":false,"order_prefix":"KOPI"}`))
	if err != nil {
		t.Fatal(err)
	}
	if got.DailyOrderCap != 35 || got.StoreOpen || got.OrderPrefix != "KOPI" || got.PaymentTTLHours != 24 {
		t.Fatalf("update result = %+v", got)
	}
	// A second service on the same DB (another process) sees the stored values.
	again, err := settings.NewService(pool, clock.System{}).Get(t.Context())
	if err != nil || again.DailyOrderCap != 35 || again.OrderPrefix != "KOPI" || again.StoreOpen {
		t.Fatalf("read back = %+v, %v", again, err)
	}
	// Nested objects and arrays are replaced whole.
	if _, err := svc.Update(t.Context(), "o", patch(t, `{"shipping_promise":{"instant":{"window_start":"09:00","window_end":"11:00","ship_days":[2]},"regular":{"cutoff":"12:00","ship_days":[3]}}}`)); err != nil {
		t.Fatal(err)
	}
	got, _ = svc.Get(t.Context())
	if !reflect.DeepEqual(got.ShippingPromise.Regular.ShipDays, []int{3}) || got.ShippingPromise.Instant.WindowStart != "09:00" || got.DailyOrderCap != 35 {
		t.Fatalf("after nested update = %+v", got)
	}
}

func TestInvalidPatchChangesNothing(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	if _, err := svc.Update(t.Context(), "o", patch(t, `{"daily_order_cap":30}`)); err != nil {
		t.Fatal(err)
	}
	var auditBefore int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs`).Scan(&auditBefore)

	_, err := svc.Update(t.Context(), "o", patch(t, `{"daily_order_cap":40,"packaging_tare_g":-5}`))
	if !errors.Is(err, settings.ErrInvalid) {
		t.Fatalf("want ErrInvalid, got %v", err)
	}
	got, _ := svc.Get(t.Context())
	if got.DailyOrderCap != 30 {
		t.Fatalf("valid part of a rejected patch was applied: cap = %d", got.DailyOrderCap)
	}
	var rows, auditAfter int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM settings`).Scan(&rows)
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs`).Scan(&auditAfter)
	if rows != 1 || auditAfter != auditBefore {
		t.Fatalf("rejected patch left traces: settings rows %d, audit %d -> %d", rows, auditBefore, auditAfter)
	}
}

func TestAudit(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	if _, err := svc.Update(t.Context(), "owner@x.id", patch(t, `{"daily_order_cap":30}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(t.Context(), "owner@x.id", patch(t, `{"daily_order_cap":45,"rest_days":3}`)); err != nil {
		t.Fatal(err)
	}
	var actor, action, entity string
	var before, after []byte
	err := pool.QueryRow(t.Context(), `SELECT actor, action, entity, before, after FROM audit_logs ORDER BY id DESC LIMIT 1`).
		Scan(&actor, &action, &entity, &before, &after)
	if err != nil {
		t.Fatal(err)
	}
	if actor != "owner@x.id" || action != "update" || entity != "settings" {
		t.Fatalf("audit row = %s %s %s", actor, action, entity)
	}
	var b, a map[string]any
	_ = json.Unmarshal(before, &b)
	_ = json.Unmarshal(after, &a)
	if b["daily_order_cap"] != float64(30) || a["daily_order_cap"] != float64(45) || b["rest_days"] != float64(0) || a["rest_days"] != float64(3) || len(a) != 2 || len(b) != 2 {
		t.Fatalf("before=%v after=%v (want only the two changed keys, with the old value in before)", b, a)
	}
	var n int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs`).Scan(&n)
	if n != 2 {
		t.Fatalf("audit rows = %d, want one per update", n)
	}
}

func TestNoopUpdateWritesNoAudit(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	if _, err := svc.Update(t.Context(), "o", patch(t, `{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(t.Context(), "o", patch(t, `{"daily_order_cap":20}`)); err != nil { // equals the default
		t.Fatal(err)
	}
	var n int
	_ = pool.QueryRow(t.Context(), `SELECT count(*) FROM audit_logs`).Scan(&n)
	if n != 0 {
		t.Fatalf("no-op updates wrote %d audit rows", n)
	}
}

func TestCache(t *testing.T) { // ADM-05
	svc, pool, clk := newSvc(t)
	if g, _ := svc.Get(t.Context()); g.DailyOrderCap != 20 {
		t.Fatal("setup")
	}
	// A write that bypasses the service (another process) is not seen inside the TTL...
	if _, err := pool.Exec(t.Context(), `INSERT INTO settings (key, value) VALUES ('daily_order_cap', '77')`); err != nil {
		t.Fatal(err)
	}
	if g, _ := svc.Get(t.Context()); g.DailyOrderCap != 20 {
		t.Fatalf("Get did not use the cache: %d", g.DailyOrderCap)
	}
	clk.Advance(settings.CacheTTL - time.Millisecond)
	if g, _ := svc.Get(t.Context()); g.DailyOrderCap != 20 {
		t.Fatal("cache expired early")
	}
	// ...but is after it.
	clk.Advance(2 * time.Millisecond)
	if g, _ := svc.Get(t.Context()); g.DailyOrderCap != 77 {
		t.Fatalf("cache did not expire: %d", g.DailyOrderCap)
	}
	// A write through the service is visible at once.
	if _, err := svc.Update(t.Context(), "o", patch(t, `{"daily_order_cap":5}`)); err != nil {
		t.Fatal(err)
	}
	if g, _ := svc.Get(t.Context()); g.DailyOrderCap != 5 {
		t.Fatalf("cache not invalidated by Update: %d", g.DailyOrderCap)
	}
}

func TestStoredGarbageIsIgnored(t *testing.T) { // ADM-05
	svc, pool, _ := newSvc(t)
	for _, q := range []string{
		`INSERT INTO settings (key, value) VALUES ('legacy_thing', '"x"')`,
		`INSERT INTO settings (key, value) VALUES ('daily_order_cap', '"many"')`,
		`INSERT INTO settings (key, value) VALUES ('rest_days', '4')`,
	} {
		if _, err := pool.Exec(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	got, err := svc.Get(t.Context())
	if err != nil {
		t.Fatalf("unknown or corrupt stored values must not break Get: %v", err)
	}
	if got.DailyOrderCap != 20 || got.RestDays != 4 {
		t.Fatalf("corrupt value should fall back to default and valid ones apply: %+v", got)
	}
}

func TestConcurrentUpdates(t *testing.T) { // ADM-05
	svc, _, _ := newSvc(t)
	keys := []string{"daily_order_cap", "rest_days", "payment_ttl_hours", "completed_after_days"}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Update(t.Context(), "o", patch(t, `{"`+keys[i%4]+`":`+strconv.Itoa(i+1)+`}`)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	got, _ := svc.Get(t.Context())
	if got.DailyOrderCap < 1 || got.RestDays < 1 || got.PaymentTTLHours < 1 || got.CompletedAfterDays < 1 {
		t.Fatalf("lost update: %+v", got)
	}
}
