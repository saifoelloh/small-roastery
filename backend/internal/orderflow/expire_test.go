package orderflow_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
)

func availableG(e *orderflowtest.Env, batch uuid.UUID) int {
	e.T.Helper()
	return e.Count(`SELECT COALESCE(SUM(available_delta_g), 0) FROM stock_ledger WHERE batch_id = $1`, batch)
}

func mustExpire(t *testing.T, e *orderflowtest.Env) int {
	t.Helper()
	n, err := e.Flow.ExpireDue(e.Ctx)
	if err != nil {
		t.Fatalf("ExpireDue: %v", err)
	}
	return n
}

func TestExpireReleasesEverythingOnce(t *testing.T) {
	e := orderflowtest.New(t)
	older := e.Roasted(e.Gayo, 300, orderflowtest.Date(2026, 12, 19))
	newer := e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(nil)
	o := e.Order(func(in *checkout.Input) { in.VoucherCode = v.Code })
	if availableG(e, older) != 0 || availableG(e, newer) != 1850 {
		t.Fatalf("precondition: order must span two batches (older=%d newer=%d)", availableG(e, older), availableG(e, newer))
	}
	e.Due(o.OrderID)

	if got := mustExpire(t, e); got != 1 {
		t.Fatalf("[ORD-03] expired = %d, want 1", got)
	}
	if got := e.Status(o.OrderID); got != "EXPIRED" {
		t.Fatalf("[ORD-03] status = %s, want EXPIRED", got)
	}
	t.Run("[ORD-03] stock returns to each allocated batch", func(t *testing.T) {
		if got := availableG(e, older); got != 300 {
			t.Errorf("older batch available = %d, want 300", got)
		}
		if got := availableG(e, newer); got != 2000 {
			t.Errorf("newer batch available = %d, want 2000", got)
		}
		if n, _, _ := e.Ledger(o.OrderID, "release"); n != 2 {
			t.Errorf("release rows = %d, want 2 (one per allocation)", n)
		}
	})
	t.Run("[DSC-05] voucher quota and usage come back", func(t *testing.T) {
		if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 0 {
			t.Errorf("used_count = %d, want 0", got)
		}
		if got := e.Count(`SELECT count(*) FROM voucher_usages WHERE order_id = $1`, o.OrderID); got != 0 {
			t.Errorf("voucher usages = %d, want 0", got)
		}
	})
	t.Run("[CAP-04] the daily slot is released once", func(t *testing.T) {
		if got := e.Counter("2026-12-22"); got != 0 {
			t.Errorf("counter = %d, want 0", got)
		}
		if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND cap_released_at IS NOT NULL`, o.OrderID); got != 1 {
			t.Errorf("cap_released_at not set")
		}
	})
	t.Run("[ORD-02] the log names the system as actor", func(t *testing.T) {
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND from_status = 'AWAITING_PAYMENT' AND to_status = 'EXPIRED' AND actor = 'SYSTEM'`, o.OrderID); got != 1 {
			t.Errorf("expiry log rows = %d, want 1", got)
		}
	})
	t.Run("[NTF-04] the expired email goes out once with the order data", func(t *testing.T) {
		sent := e.Mail.Of("expired")
		if len(sent) != 1 || sent[0].OrderNumber == "" || sent[0].Email != "budi@example.com" || len(sent[0].Items) != 2 {
			t.Errorf("expired emails = %+v", sent)
		}
	})
	t.Run("[E-06] a second run changes nothing", func(t *testing.T) {
		if got := mustExpire(t, e); got != 0 {
			t.Errorf("second run expired = %d, want 0", got)
		}
		if n, _, _ := e.Ledger(o.OrderID, "release"); n != 2 {
			t.Errorf("release rows after second run = %d, want 2", n)
		}
		if got := availableG(e, newer); got != 2000 {
			t.Errorf("available after second run = %d, want 2000", got)
		}
		if got := e.Counter("2026-12-22"); got != 0 {
			t.Errorf("counter after second run = %d, want 0 (not -1)", got)
		}
		if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 0 {
			t.Errorf("used_count after second run = %d, want 0", got)
		}
		if got := len(e.Mail.Of("expired")); got != 1 {
			t.Errorf("expired emails after second run = %d, want 1", got)
		}
	})
}

func TestExpireDeadlineBoundary(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	var expires time.Time
	if err := e.Pool.QueryRow(e.Ctx, `SELECT expires_at FROM orders WHERE id = $1`, o.OrderID).Scan(&expires); err != nil {
		t.Fatal(err)
	}
	e.Clk.Set(expires.Add(-time.Second))
	if got := mustExpire(t, e); got != 0 || e.Status(o.OrderID) != "AWAITING_PAYMENT" {
		t.Fatalf("[ORD-03] one second before the deadline: expired=%d status=%s, want untouched", got, e.Status(o.OrderID))
	}
	e.Clk.Set(expires)
	if got := mustExpire(t, e); got != 1 || e.Status(o.OrderID) != "EXPIRED" {
		t.Fatalf("[ORD-03] at the deadline: expired=%d status=%s, want EXPIRED", got, e.Status(o.OrderID))
	}
}

func TestExpireByStatus(t *testing.T) {
	for _, c := range []struct{ name, status, want string }{
		{"[ORD-03] AWAITING_PAYMENT expires", "AWAITING_PAYMENT", "EXPIRED"},
		{"[ORD-03] PAYMENT_REVIEW expires", "PAYMENT_REVIEW", "EXPIRED"},
		{"[ORD-03] PAID is untouched", "PAID", "PAID"},
		{"[ORD-03] PROCESSING is untouched", "PROCESSING", "PROCESSING"},
		{"[ORD-03] SHIPPED is untouched", "SHIPPED", "SHIPPED"},
		{"[ORD-03] REFUND_REQUIRED is untouched", "REFUND_REQUIRED", "REFUND_REQUIRED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, c.status)
			e.Due(o.OrderID)
			wantN := 0
			if c.want == "EXPIRED" {
				wantN = 1
			}
			if got := mustExpire(t, e); got != wantN {
				t.Errorf("expired = %d, want %d", got, wantN)
			}
			if got := e.Status(o.OrderID); got != c.want {
				t.Errorf("status = %s, want %s", got, c.want)
			}
			released, _, _ := e.Ledger(o.OrderID, "release")
			if (c.want == "EXPIRED") != (released > 0) {
				t.Errorf("release rows = %d for final status %s", released, c.want)
			}
		})
	}
}

func TestExpirePaidOrderKeepsSale(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	if !approveRaw(t, e, o.OrderID) {
		t.Fatal("precondition: approve failed")
	}
	e.Due(o.OrderID)
	if got := mustExpire(t, e); got != 0 {
		t.Fatalf("[ORD-03] expired = %d, want 0 for a PAID order", got)
	}
	if n, _, onHand := e.Ledger(o.OrderID, "sold"); n != 1 || onHand != -450 {
		t.Errorf("[ORD-03] sold rows = %d (on_hand %d), want 1 and -450", n, onHand)
	}
	if n, _, _ := e.Ledger(o.OrderID, "release"); n != 0 {
		t.Errorf("[ORD-03] release rows = %d, want 0", n)
	}
	if got := e.Counter("2026-12-22"); got != 1 {
		t.Errorf("[CAP-04] counter = %d, want 1 (a paid order keeps its slot)", got)
	}
}

func TestExpireSlotOfOrderDate(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order() // 2026-12-22 Jakarta
	e.Clk.Set(orderflowtest.T0.Add(26 * time.Hour))
	o2 := e.Order() // 2026-12-23 Jakarta
	if e.Counter("2026-12-22") != 1 || e.Counter("2026-12-23") != 1 {
		t.Fatal("precondition: one slot on each day")
	}
	if got := mustExpire(t, e); got != 1 || e.Status(o.OrderID) != "EXPIRED" || e.Status(o2.OrderID) != "AWAITING_PAYMENT" {
		t.Fatalf("precondition: only the first order is due (expired=%d)", got)
	}
	if got := e.Counter("2026-12-22"); got != 0 {
		t.Errorf("[CAP-04] counter of the order day = %d, want 0", got)
	}
	if got := e.Counter("2026-12-23"); got != 1 {
		t.Errorf("[CAP-04] counter of today = %d, want 1 (untouched)", got)
	}
}

func TestExpireSkipsSlotAlreadyReleased(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Exec(`UPDATE orders SET cap_released_at = now() WHERE id = $1`, o.OrderID)
	e.Due(o.OrderID)
	if got := mustExpire(t, e); got != 1 {
		t.Fatalf("expired = %d, want 1", got)
	}
	if got := e.Counter("2026-12-22"); got != 1 {
		t.Errorf("[CAP-02] counter = %d, want 1: a slot already released must not be released again", got)
	}
}

func TestExpireOnlyOwnVoucher(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	v := e.Voucher(nil)
	e.Order(func(in *checkout.Input) { in.VoucherCode = v.Code })
	plain := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-2222", "other@example.com" })
	e.Due(plain.OrderID)
	if got := mustExpire(t, e); got != 1 {
		t.Fatalf("expired = %d, want 1", got)
	}
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 1 {
		t.Errorf("[DSC-05] used_count = %d, want 1: expiring an order without voucher must not touch the voucher", got)
	}
}

func TestExpireNotificationFailureKeepsExpiry(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	e.Mail.SetFail(errors.New("smtp down"))
	o := e.Order()
	e.Due(o.OrderID)
	if got := mustExpire(t, e); got != 1 {
		t.Fatalf("[NTF-05] expired = %d, want 1 even when the email fails", got)
	}
	if got := e.Status(o.OrderID); got != "EXPIRED" {
		t.Errorf("[NTF-05] status = %s, want EXPIRED", got)
	}
}

func TestExpireConcurrentRunsExpireOnce(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 5000, orderflowtest.Date(2026, 12, 20))
	const n = 10
	v := e.Voucher(nil)
	ids := make([]uuid.UUID, n)
	for i := range n {
		o := e.Order(func(in *checkout.Input) {
			in.VoucherCode = v.Code
			in.Phone, in.Email = fmt.Sprintf("08131110%03d", i), fmt.Sprintf("u%d@example.com", i)
		})
		e.Due(o.OrderID)
		ids[i] = o.OrderID
	}
	for _, err := range orderflowtest.Parallel(6, func(int) error { _, err := e.Flow.ExpireDue(e.Ctx); return err }) {
		if err != nil {
			t.Fatalf("[E-06] concurrent ExpireDue: %v", err)
		}
	}
	for _, id := range ids {
		if got := e.Status(id); got != "EXPIRED" {
			t.Fatalf("status = %s, want EXPIRED", got)
		}
		if n, avail, _ := e.Ledger(id, "release"); n != 1 || avail != 450 {
			t.Errorf("[E-06] release rows = %d (+%d g), want exactly 1 (+450 g)", n, avail)
		}
	}
	if got := e.Counter("2026-12-22"); got != 0 {
		t.Errorf("[CAP-04] counter = %d, want 0", got)
	}
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 0 {
		t.Errorf("[DSC-05] used_count = %d, want 0", got)
	}
	if got := len(e.Mail.Of("expired")); got != n {
		t.Errorf("[E-06] expired emails = %d, want %d", got, n)
	}
	if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE to_status = 'EXPIRED'`); got != n {
		t.Errorf("[E-06] expiry log rows = %d, want %d", got, n)
	}
}

// approveRaw models an admin approve at the CAS level: the PAID transition plus the sold ledger rows in one
// transaction. It reports whether this call won.
func approveRaw(t *testing.T, e *orderflowtest.Env, id uuid.UUID) bool {
	t.Helper()
	tx, err := e.Pool.Begin(e.Ctx)
	if err != nil {
		t.Error(err)
		return false
	}
	defer tx.Rollback(e.Ctx) //nolint:errcheck // no-op after commit
	_, err = e.Orders.Transition(e.Ctx, tx, orders.TransitionInput{OrderID: id, From: orders.AwaitingPayment, To: orders.Paid, Actor: orders.Admin})
	if errors.Is(err, orders.ErrStale) {
		return false
	}
	if err != nil {
		t.Errorf("approve transition: %v", err)
		return false
	}
	if err := e.Inv.Sold(e.Ctx, tx, id); err != nil {
		t.Errorf("approve sold: %v", err)
		return false
	}
	if err := tx.Commit(e.Ctx); err != nil {
		t.Errorf("approve commit: %v", err)
		return false
	}
	return true
}

func TestExpireRacingApprove(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 20000, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(nil)
	const n = 16
	ids := make([]uuid.UUID, n)
	for i := range n {
		o := e.Order(func(in *checkout.Input) {
			in.VoucherCode = v.Code
			in.Phone, in.Email = fmt.Sprintf("08131110%03d", i), fmt.Sprintf("race%d@example.com", i)
		})
		e.Due(o.OrderID)
		ids[i] = o.OrderID
	}
	won := orderflowtest.Parallel(n+1, func(i int) bool {
		if i == n {
			if _, err := e.Flow.ExpireDue(e.Ctx); err != nil {
				t.Errorf("ExpireDue: %v", err)
			}
			return false
		}
		return approveRaw(t, e, ids[i])
	})
	paid := 0
	for i, id := range ids {
		status := e.Status(id)
		rel, relAvail, _ := e.Ledger(id, "release")
		sold, _, soldOnHand := e.Ledger(id, "sold")
		switch status {
		case "PAID":
			paid++
			if !won[i] || sold != 1 || soldOnHand != -450 || rel != 0 {
				t.Errorf("[E-06] PAID order %d: won=%v sold=%d onHand=%d release=%d", i, won[i], sold, soldOnHand, rel)
			}
		case "EXPIRED":
			if won[i] || rel != 1 || relAvail != 450 || sold != 0 {
				t.Errorf("[E-06] EXPIRED order %d: won=%v release=%d (+%d) sold=%d", i, won[i], rel, relAvail, sold)
			}
		default:
			t.Errorf("order %d ended as %s", i, status)
		}
	}
	if got := e.Counter("2026-12-22"); got != paid {
		t.Errorf("[CAP-04] counter = %d, want %d (one slot per paid order)", got, paid)
	}
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != paid {
		t.Errorf("[DSC-05] used_count = %d, want %d", got, paid)
	}
}

// Expire and createOrder both touch the daily counter and the product rows; the global lock order (counter
// first) must keep them from deadlocking, and the counter must stay exact.
func TestExpireRacingCreateOrder(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 60000, orderflowtest.Date(2026, 12, 20))
	phone := func(i int) string { return fmt.Sprintf("08132%06d", i) }
	next := 0
	for round := range 6 {
		var due []uuid.UUID
		for range 6 {
			next++
			i := next
			o := e.Order(func(in *checkout.Input) { in.Phone, in.Email = phone(i), fmt.Sprintf("d%d@example.com", i) })
			due = append(due, o.OrderID)
		}
		for _, id := range due {
			e.Due(id)
		}
		errs := orderflowtest.Parallel(7, func(i int) error {
			if i == 0 {
				_, err := e.Flow.ExpireDue(e.Ctx)
				return err
			}
			k := 1000*(round+1) + i
			_, err := e.Checkout.Create(e.Ctx, e.Input(func(in *checkout.Input) { in.Phone, in.Email = phone(k), fmt.Sprintf("n%d@example.com", k) }))
			return err
		})
		for _, err := range errs {
			if err != nil {
				t.Fatalf("[ORD-03] round %d: %v (deadlock or lost race between expiry and createOrder)", round, err)
			}
		}
	}
	live := e.Count(`SELECT count(*) FROM orders WHERE status = 'AWAITING_PAYMENT'`)
	if got := e.Counter("2026-12-22"); got != live {
		t.Errorf("[CAP-04] counter = %d, want %d live orders", got, live)
	}
	if got := e.Count(`SELECT COALESCE(SUM(available_delta_g), 0) FROM stock_ledger`); got != 60000-450*live {
		t.Errorf("[ORD-03] available = %d g, want %d (60000 minus %d live orders x 450)", got, 60000-450*live, live)
	}
	if got := e.Count(`SELECT count(*) FROM orders WHERE status = 'EXPIRED'`); got != 36 {
		t.Errorf("[ORD-03] expired = %d, want 36", got)
	}
}

// A counter that drifted to 0 must not make an order impossible to expire (it would stay pending forever).
func TestExpireToleratesDriftedCounter(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Exec(`UPDATE daily_order_counter SET count = 0`)
	e.Due(o.OrderID)
	if got := mustExpire(t, e); got != 1 {
		t.Fatalf("[CAP-04] expired = %d, want 1 despite the drifted counter", got)
	}
	if got := e.Counter("2026-12-22"); got != 0 {
		t.Errorf("[CAP-04] counter = %d, want 0 (never negative)", got)
	}
	if got := e.Status(o.OrderID); got != "EXPIRED" {
		t.Errorf("status = %s, want EXPIRED", got)
	}
}
