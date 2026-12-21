package orderflow_test

import (
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/discount"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
)

// expired creates an order and lets the sweep expire it.
func expired(t *testing.T, e *orderflowtest.Env, mod ...func(*checkout.Input)) checkout.Created {
	t.Helper()
	o := e.Order(mod...)
	e.Due(o.OrderID)
	if got := mustExpire(t, e); got < 1 {
		t.Fatalf("precondition: order did not expire")
	}
	return o
}

func TestOrderRemembersItsVoucher(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	v := e.Voucher(nil)
	with := e.Order(func(in *checkout.Input) { in.VoucherCode = v.Code })
	without := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-5555", "nov@example.com" })
	if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND voucher_id = $2`, with.OrderID, v.ID); got != 1 {
		t.Errorf("[DSC-08] orders.voucher_id of the voucher order does not point at the voucher")
	}
	if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND voucher_id IS NULL`, without.OrderID); got != 1 {
		t.Errorf("[DSC-08] an order without voucher has a voucher_id")
	}
	// Deleting a voucher (allowed once nothing uses it) must not fail on, or erase, old orders.
	e.Due(with.OrderID)
	mustExpire(t, e)
	e.Exec(`DELETE FROM vouchers WHERE id = $1`, v.ID)
	if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND voucher_id IS NULL`, with.OrderID); got != 1 {
		t.Errorf("[DSC-08] voucher_id is not cleared when the voucher is deleted")
	}
}

func TestRecoverSameDay(t *testing.T) {
	e := orderflowtest.New(t)
	batch := e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	o := expired(t, e)
	e.Clk.Advance(2 * time.Hour)
	if e.Counter("2026-12-22") != 0 {
		t.Fatal("precondition: the slot was released")
	}
	a, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, "transfer telat, stok ada")
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	t.Run("[PAY-10] EXPIRED becomes PAID with paid_at and a log row", func(t *testing.T) {
		if a.Status != orders.Paid || e.Status(o.OrderID) != "PAID" || a.PaidAt == nil || !a.PaidAt.Equal(e.Clk.Now()) {
			t.Errorf("status=%s paid_at=%v", a.Status, a.PaidAt)
		}
		if logCount(e, o.OrderID, "EXPIRED", "PAID", "ADMIN") != 1 {
			t.Error("no ADMIN EXPIRED -> PAID log row")
		}
		if auditCount(e, "order.recover", o.OrderID) != 1 {
			t.Error("[CAP-06] no audit row order.recover")
		}
	})
	t.Run("[PAY-10] the stock is reserved again and sold, not reserved twice", func(t *testing.T) {
		if got := availableG(e, batch); got != 1550 {
			t.Errorf("available = %d, want 1550", got)
		}
		if got := e.Count(`SELECT COALESCE(SUM(on_hand_delta_g), 0) FROM stock_ledger WHERE batch_id = $1`, batch); got != 1550 {
			t.Errorf("on_hand = %d, want 1550", got)
		}
		if n, _, _ := e.Ledger(o.OrderID, "reserve"); n != 2 {
			t.Errorf("reserve rows = %d, want 2 (original and recover)", n)
		}
		if n, _, onHand := e.Ledger(o.OrderID, "sold"); n != 1 || onHand != -450 {
			t.Errorf("sold rows = %d (on_hand %d), want 1 and -450", n, onHand)
		}
		if got := e.Count(`SELECT COALESCE(SUM(a.grams), 0) FROM order_item_allocations a JOIN order_items i ON i.id = a.order_item_id WHERE i.order_id = $1`, o.OrderID); got != 450 {
			t.Errorf("allocation grams = %d, want 450 (replaced, not doubled)", got)
		}
	})
	t.Run("[CAP-06] the order takes a slot on the recover day and keeps it", func(t *testing.T) {
		if got := e.Counter("2026-12-22"); got != 1 {
			t.Errorf("counter = %d, want 1", got)
		}
		if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND cap_date = '2026-12-22' AND cap_released_at IS NULL`, o.OrderID); got != 1 {
			t.Error("cap_date/cap_released_at not set for the recovered order")
		}
	})
	t.Run("[NTF-02] the buyer gets the payment email", func(t *testing.T) {
		if sent := e.Mail.Of("payment"); len(sent) != 1 || sent[0].OrderNumber != o.OrderNumber {
			t.Errorf("payment emails = %+v", sent)
		}
	})
	t.Run("[ORD-03] the sweep leaves the recovered order alone", func(t *testing.T) {
		e.Due(o.OrderID)
		if got := mustExpire(t, e); got != 0 || e.Status(o.OrderID) != "PAID" {
			t.Errorf("expired=%d status=%s", got, e.Status(o.OrderID))
		}
		if got := e.Counter("2026-12-22"); got != 1 {
			t.Errorf("counter = %d, want 1", got)
		}
	})
}

func TestRecoverOnAnotherDay(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 5000, orderflowtest.Date(2026, 12, 20))
	e.Update(settings.Patch{DailyOrderCap: ptr(1)})
	o := expired(t, e)
	e.Clk.Set(orderflowtest.T0.Add(2*24*time.Hour + 30*time.Minute)) // 2026-12-24 10:30 Jakarta
	// The recover day is already full; recover overrides the cap.
	e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-6666", "full@example.com" })
	if e.Counter("2026-12-24") != 1 {
		t.Fatalf("precondition: the recover day holds %d orders", e.Counter("2026-12-24"))
	}
	if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if got := e.Counter("2026-12-24"); got != 2 {
		t.Errorf("[CAP-06][E-17] counter of the recover day = %d, want 2 (over the cap of 1: admin override)", got)
	}
	if got := e.Counter("2026-12-22"); got != 0 {
		t.Errorf("[E-17] the original day counter = %d, want 0", got)
	}
	if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND cap_date = '2026-12-24'`, o.OrderID); got != 1 {
		t.Error("[CAP-06] cap_date was not moved to the recover day")
	}
	var after string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT after::text FROM audit_logs WHERE action = 'order.recover' AND entity_id = $1`, o.OrderID.String()).Scan(&after); err != nil {
		t.Fatalf("[CAP-06] audit row: %v", err)
	}
	for _, want := range []string{`"cap_date": "2026-12-24"`, `"cap_override": true`} {
		if !strings.Contains(after, want) {
			t.Errorf("[CAP-06] audit after = %s, missing %s", after, want)
		}
	}
}

func TestRecoverRetakesVoucher(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 5000, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(nil)
	o := expired(t, e, func(in *checkout.Input) { in.VoucherCode = v.Code })
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 0 {
		t.Fatalf("precondition: used_count = %d", got)
	}
	a, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, "")
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 1 {
		t.Errorf("[DSC-08] used_count = %d, want 1", got)
	}
	if got := e.Count(`SELECT count(*) FROM voucher_usages WHERE order_id = $1 AND voucher_id = $2`, o.OrderID, v.ID); got != 1 {
		t.Errorf("[DSC-08] voucher usage rows = %d, want 1", got)
	}
	if a.DiscountIDR != 21000 || a.TransferAmountIDR != o.TransferAmountIDR {
		t.Errorf("[DSC-08] recover must not reprice: discount %d transfer %d (was %d)", a.DiscountIDR, a.TransferAmountIDR, o.TransferAmountIDR)
	}
	if a.VoucherCode == nil || *a.VoucherCode != v.Code {
		t.Errorf("voucher_code = %v, want %s", a.VoucherCode, v.Code)
	}
}

func TestRecoverOverridesVoucherQuota(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 5000, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(func(f *discount.Fields) { f.MaxTotalUses = ptr(1) })
	o := expired(t, e, func(in *checkout.Input) { in.VoucherCode = v.Code })
	// Someone else uses the single remaining use while the order is expired.
	e.Order(func(in *checkout.Input) {
		in.VoucherCode = v.Code
		in.Phone, in.Email = "0813-1111-7777", "taker@example.com"
	})
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 1 {
		t.Fatalf("precondition: used_count = %d", got)
	}
	if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatalf("[DSC-08] Recover with the quota full: %v", err)
	}
	if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 2 {
		t.Errorf("[DSC-08] used_count = %d, want 2", got)
	}
	if got := e.Count(`SELECT max_total_uses FROM vouchers WHERE id = $1`, v.ID); got != 2 {
		t.Errorf("[DSC-08] max_total_uses = %d, want 2 (grown to fit the override)", got)
	}
	var after string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT after::text FROM audit_logs WHERE action = 'order.recover' AND entity_id = $1`, o.OrderID.String()).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(after, `"voucher_quota_extended": true`) {
		t.Errorf("[DSC-08] audit after = %s, want voucher_quota_extended", after)
	}
}

func TestRecoverRefusals(t *testing.T) {
	for _, status := range []string{"AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING", "REFUND_REQUIRED", "REFUNDED"} {
		t.Run("[PAY-10] recover is refused from "+status, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			counter := e.Counter("2026-12-22")
			rows := e.Count(`SELECT count(*) FROM stock_ledger`)
			if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
				t.Fatalf("error = %v, want ErrInvalidTransition", err)
			}
			if e.Counter("2026-12-22") != counter || e.Count(`SELECT count(*) FROM stock_ledger`) != rows || e.Status(o.OrderID) != status {
				t.Error("a refused recover changed the counter, the ledger or the status")
			}
		})
	}
	t.Run("[PAY-10] an unknown id is not found", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		if _, err := e.Flow.Recover(e.Ctx, adminEmail, uuid.New(), ""); !errors.Is(err, orderflow.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
}

func TestRecoverOutOfStockLeavesNoTrace(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 450, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(nil)
	o := expired(t, e, func(in *checkout.Input) { in.VoucherCode = v.Code })
	e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-8888", "thief@example.com" })
	counter, rows, used := e.Counter("2026-12-22"), e.Count(`SELECT count(*) FROM stock_ledger`), e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID)
	if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrOutOfStock) {
		t.Fatalf("error = %v, want ErrOutOfStock", err)
	}
	if e.Counter("2026-12-22") != counter {
		t.Errorf("[CAP-06] the slot was taken although the recover failed: %d -> %d", counter, e.Counter("2026-12-22"))
	}
	if e.Count(`SELECT count(*) FROM stock_ledger`) != rows {
		t.Error("[PAY-10] a failed recover left ledger rows")
	}
	if e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID) != used {
		t.Error("[DSC-08] a failed recover took the voucher")
	}
	if e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'PAID'`, o.OrderID) != 0 || e.Status(o.OrderID) != "EXPIRED" {
		t.Error("a failed recover wrote a log row or changed the status")
	}
	if len(e.Mail.Of("payment")) != 0 {
		t.Error("a failed recover sent the payment email")
	}
}

func TestRecoverRecomputesShipDate(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := expired(t, e)
	e.Clk.Set(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)) // 16:00 Jakarta, after the cut-off
	a, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.EstShipDate == nil || a.EstShipDate.Format("2006-01-02") != "2026-12-23" {
		t.Errorf("[SHP-16] est_ship_date = %v, want 2026-12-23", a.EstShipDate)
	}
}

func TestRecoverRaces(t *testing.T) {
	t.Run("[PAY-10] five parallel recovers: one wins, one slot, sold once", func(t *testing.T) {
		e := orderflowtest.New(t)
		e.Roasted(e.Gayo, 5000, orderflowtest.Date(2026, 12, 20))
		o := expired(t, e)
		var won atomic.Int64
		for _, err := range orderflowtest.Parallel(5, func(int) error {
			_, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, "")
			if err == nil {
				won.Add(1)
			}
			return err
		}) {
			if err != nil && !errors.Is(err, orderflow.ErrInvalidTransition) {
				t.Errorf("unexpected error: %v", err)
			}
		}
		if n, _, onHand := e.Ledger(o.OrderID, "sold"); won.Load() != 1 || n != 1 || onHand != -450 {
			t.Errorf("won=%d sold rows=%d on_hand=%d", won.Load(), n, onHand)
		}
		if got := e.Counter("2026-12-22"); got != 1 {
			t.Errorf("[CAP-06] counter = %d, want 1", got)
		}
		if n, _, _ := e.Ledger(o.OrderID, "reserve"); n != 2 {
			t.Errorf("reserve rows = %d, want 2", n)
		}
	})
	t.Run("[PAY-10] recover racing createOrder and the sweep: no deadlock, exact books", func(t *testing.T) {
		e := orderflowtest.New(t)
		e.Roasted(e.Gayo, 60000, orderflowtest.Date(2026, 12, 20))
		phone := func(i int) string { return fmt.Sprintf("08133%06d", i) }
		next := 0
		for round := range 5 {
			var gone, due []uuid.UUID
			for range 4 {
				next++
				i := next
				gone = append(gone, expired(t, e, func(in *checkout.Input) { in.Phone, in.Email = phone(i), fmt.Sprintf("g%d@example.com", i) }).OrderID)
			}
			for range 3 {
				next++
				i := next
				o := e.Order(func(in *checkout.Input) { in.Phone, in.Email = phone(i), fmt.Sprintf("d%d@example.com", i) })
				e.Due(o.OrderID)
				due = append(due, o.OrderID)
			}
			_ = due
			errs := orderflowtest.Parallel(len(gone)+4, func(i int) error {
				switch {
				case i < len(gone):
					_, err := e.Flow.Recover(e.Ctx, adminEmail, gone[i], "")
					return err
				case i == len(gone):
					_, err := e.Flow.ExpireDue(e.Ctx)
					return err
				default:
					k := 1000*(round+1) + i
					_, err := e.Checkout.Create(e.Ctx, e.Input(func(in *checkout.Input) { in.Phone, in.Email = phone(k), fmt.Sprintf("n%d@example.com", k) }))
					return err
				}
			})
			for _, err := range errs {
				if err != nil {
					t.Fatalf("round %d: %v", round, err)
				}
			}
		}
		active := e.Count(`SELECT count(*) FROM orders WHERE status IN ('AWAITING_PAYMENT', 'PAID')`)
		if got := e.Counter("2026-12-22"); got != active {
			t.Errorf("[CAP-06] counter = %d, want %d (orders holding a slot)", got, active)
		}
		stock := e.Count(`SELECT COALESCE(SUM(available_delta_g), 0) FROM stock_ledger`)
		if want := 60000 - 450*active; stock != want {
			t.Errorf("available = %d g, want %d", stock, want)
		}
	})
}
