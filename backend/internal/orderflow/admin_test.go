package orderflow_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
)

const adminEmail = "owner@roastery.id"

func auditCount(e *orderflowtest.Env, action string, id uuid.UUID) int {
	e.T.Helper()
	return e.Count(`SELECT count(*) FROM audit_logs WHERE action = $1 AND entity = 'order' AND entity_id = $2 AND actor = $3`, action, id.String(), adminEmail)
}

func logCount(e *orderflowtest.Env, id uuid.UUID, from, to, actor string) int {
	e.T.Helper()
	return e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND from_status = $2 AND to_status = $3 AND actor = $4`, id, from, to, actor)
}

func TestApprove(t *testing.T) {
	e := orderflowtest.New(t)
	older := e.Roasted(e.Gayo, 300, orderflowtest.Date(2026, 12, 19))
	newer := e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	v := e.Voucher(nil)
	o := e.Order(func(in *checkout.Input) { in.VoucherCode = v.Code })
	if o.EstShipDate.Format("2006-01-02") != "2026-12-22" {
		t.Fatalf("precondition: est ship date at creation = %s", o.EstShipDate.Format("2006-01-02"))
	}
	e.Clk.Set(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)) // 16:00 Jakarta, after the 15:00 regular cut-off
	a, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, "mutasi cocok")
	if err != nil {
		t.Fatalf("Approve: %v", err)
	}

	t.Run("[PAY-08] status PAID with paid_at, the log row and the audit row", func(t *testing.T) {
		if a.Status != orders.Paid || a.PaidAt == nil || !a.PaidAt.Equal(e.Clk.Now()) || e.Status(o.OrderID) != "PAID" {
			t.Errorf("status=%s paid_at=%v", a.Status, a.PaidAt)
		}
		if logCount(e, o.OrderID, "AWAITING_PAYMENT", "PAID", "ADMIN") != 1 {
			t.Error("no ADMIN AWAITING_PAYMENT -> PAID log row")
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'PAID' AND note = 'mutasi cocok'`, o.OrderID); got != 1 {
			t.Errorf("approve note rows = %d, want 1", got)
		}
		if auditCount(e, "order.approve", o.OrderID) != 1 {
			t.Error("[PAY-08] no audit row order.approve by the admin")
		}
	})
	t.Run("[PAY-08] the reservation becomes sold per allocation", func(t *testing.T) {
		n, avail, onHand := e.Ledger(o.OrderID, "sold")
		if n != 2 || avail != 0 || onHand != -450 {
			t.Errorf("sold rows = %d (available %d, on_hand %d), want 2 rows, 0 and -450", n, avail, onHand)
		}
		if got := e.Count(`SELECT COALESCE(SUM(on_hand_delta_g), 0) FROM stock_ledger WHERE batch_id = $1`, older); got != 0 {
			t.Errorf("older batch on_hand = %d, want 0 (300 g sold)", got)
		}
		if got := e.Count(`SELECT COALESCE(SUM(on_hand_delta_g), 0) FROM stock_ledger WHERE batch_id = $1`, newer); got != 1850 {
			t.Errorf("newer batch on_hand = %d, want 1850", got)
		}
		if got := availableG(e, newer); got != 1850 {
			t.Errorf("newer batch available = %d, want 1850 (still reserved-then-sold, not released)", got)
		}
		if n, _, _ := e.Ledger(o.OrderID, "release"); n != 0 {
			t.Errorf("release rows = %d, want 0", n)
		}
	})
	t.Run("[SHP-16] est_ship_date is recomputed from paid_at", func(t *testing.T) {
		if a.EstShipDate == nil || a.EstShipDate.Format("2006-01-02") != "2026-12-23" {
			t.Errorf("est_ship_date = %v, want 2026-12-23 (paid after the cut-off)", a.EstShipDate)
		}
	})
	t.Run("[CAP-02][DSC-05] the slot and the voucher stay with a paid order", func(t *testing.T) {
		if got := e.Counter("2026-12-22"); got != 1 {
			t.Errorf("counter = %d, want 1", got)
		}
		if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != 1 {
			t.Errorf("used_count = %d, want 1", got)
		}
	})
	t.Run("[NTF-02] the payment email goes out once", func(t *testing.T) {
		if sent := e.Mail.Of("payment"); len(sent) != 1 || sent[0].OrderNumber != o.OrderNumber {
			t.Errorf("payment emails = %+v", sent)
		}
	})
	t.Run("[PAY-08] approving again changes nothing", func(t *testing.T) {
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
			t.Fatalf("second approve error = %v, want ErrInvalidTransition", err)
		}
		if n, _, _ := e.Ledger(o.OrderID, "sold"); n != 2 {
			t.Errorf("sold rows after second approve = %d, want 2", n)
		}
		if len(e.Mail.Of("payment")) != 1 || auditCount(e, "order.approve", o.OrderID) != 1 {
			t.Error("a refused approve sent an email or wrote an audit row")
		}
	})
}

func TestApproveFromReviewAndRefusals(t *testing.T) {
	t.Run("[PAY-18] approve works straight from PAYMENT_REVIEW", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		claim(t, e, o.TrackingToken)
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatalf("Approve: %v", err)
		}
		if logCount(e, o.OrderID, "PAYMENT_REVIEW", "PAID", "ADMIN") != 1 || e.Status(o.OrderID) != "PAID" {
			t.Error("not approved from PAYMENT_REVIEW")
		}
	})
	for _, status := range []string{"PAID", "PROCESSING", "SHIPPED", "COMPLETED", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"} {
		t.Run("[PAY-08] approve is refused from "+status, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
				t.Fatalf("error = %v, want ErrInvalidTransition", err)
			}
			if n, _, _ := e.Ledger(o.OrderID, "sold"); n != 0 || e.Status(o.OrderID) != status {
				t.Errorf("a refused approve changed the order: sold rows %d, status %s", n, e.Status(o.OrderID))
			}
		})
	}
	t.Run("[PAY-08] an unknown id is not found", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, uuid.New(), ""); !errors.Is(err, orderflow.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
	t.Run("[PAY-08] a note over 500 characters is a validation error", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, strings.Repeat("a", 501)); !errors.Is(err, orderflow.ErrValidation) {
			t.Errorf("error = %v, want ErrValidation", err)
		}
		if e.Status(o.OrderID) != "AWAITING_PAYMENT" {
			t.Error("status changed")
		}
	})
}

func TestApproveRaces(t *testing.T) {
	t.Run("[PAY-08][E-06] six parallel approves: one wins, sold once", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		var won atomic.Int64
		for _, err := range orderflowtest.Parallel(6, func(int) error {
			_, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, "")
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
			t.Errorf("won=%d sold rows=%d on_hand=%d, want 1, 1, -450", won.Load(), n, onHand)
		}
		if len(e.Mail.Of("payment")) != 1 || auditCount(e, "order.approve", o.OrderID) != 1 {
			t.Error("email or audit row duplicated")
		}
	})
	t.Run("[E-06] approve racing the expiry sweep: PAID or EXPIRED, never both", func(t *testing.T) {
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
			_, err := e.Flow.Approve(e.Ctx, adminEmail, ids[i], "")
			if err != nil && !errors.Is(err, orderflow.ErrInvalidTransition) {
				t.Errorf("Approve: %v", err)
			}
			return err == nil
		})
		paid := 0
		for i, id := range ids {
			rel, _, _ := e.Ledger(id, "release")
			sold, _, onHand := e.Ledger(id, "sold")
			switch e.Status(id) {
			case "PAID":
				paid++
				if !won[i] || sold != 1 || onHand != -450 || rel != 0 {
					t.Errorf("PAID order %d: won=%v sold=%d on_hand=%d release=%d", i, won[i], sold, onHand, rel)
				}
			case "EXPIRED":
				if won[i] || rel != 1 || sold != 0 {
					t.Errorf("EXPIRED order %d: won=%v release=%d sold=%d", i, won[i], rel, sold)
				}
			default:
				t.Errorf("order %d is %s", i, e.Status(id))
			}
		}
		if got := e.Counter("2026-12-22"); got != paid {
			t.Errorf("[CAP-04] counter = %d, want %d", got, paid)
		}
		if got := e.Count(`SELECT used_count FROM vouchers WHERE id = $1`, v.ID); got != paid {
			t.Errorf("[DSC-05] used_count = %d, want %d", got, paid)
		}
	})
	t.Run("[PAY-13][PAY-08] approve racing a claim always ends PAID, with sold once", func(t *testing.T) {
		e := orderflowtest.New(t)
		e.Roasted(e.Gayo, 20000, orderflowtest.Date(2026, 12, 20))
		for i := range 10 {
			o := e.Order(func(in *checkout.Input) {
				in.Phone, in.Email = fmt.Sprintf("08131120%03d", i), fmt.Sprintf("c%d@example.com", i)
			})
			errs := orderflowtest.Parallel(2, func(k int) error {
				if k == 0 {
					_, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, "")
					return err
				}
				_, err := e.Flow.ClaimPayment(e.Ctx, o.TrackingToken, orderflow.ClaimInput{})
				return err
			})
			if errs[0] != nil {
				t.Fatalf("order %d: approve failed: %v", i, errs[0])
			}
			if errs[1] != nil && !errors.Is(errs[1], orderflow.ErrClaimNotAllowed) {
				t.Errorf("order %d: claim error %v", i, errs[1])
			}
			if n, _, onHand := e.Ledger(o.OrderID, "sold"); e.Status(o.OrderID) != "PAID" || n != 1 || onHand != -450 {
				t.Errorf("order %d: status %s sold rows %d on_hand %d", i, e.Status(o.OrderID), n, onHand)
			}
		}
	})
}

func TestReturnToPending(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	claim(t, e, o.TrackingToken)
	before := claimRowOf(t, e, o.OrderID)

	t.Run("[PAY-18] a note is required", func(t *testing.T) {
		for _, note := range []string{"", "   "} {
			if _, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, o.OrderID, note); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("note %q: error = %v, want ErrValidation", note, err)
			}
		}
		if e.Status(o.OrderID) != "PAYMENT_REVIEW" {
			t.Error("a refused return changed the status")
		}
	})
	t.Run("[PAY-18] PAYMENT_REVIEW goes back to AWAITING_PAYMENT with the note on the buyer's page", func(t *testing.T) {
		a, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, o.OrderID, "pembayaran belum ditemukan")
		if err != nil {
			t.Fatalf("ReturnToPending: %v", err)
		}
		if a.Status != orders.AwaitingPayment || e.Status(o.OrderID) != "AWAITING_PAYMENT" {
			t.Errorf("status = %s", a.Status)
		}
		if got := claimRowOf(t, e, o.OrderID); !got.ExpiresAt.Equal(before.ExpiresAt) || got.Count != 1 {
			t.Errorf("return changed expires_at or claim_count: %+v", got)
		}
		if v := mustTrack(t, e, o.TrackingToken); v.Claim.AdminNote == nil || *v.Claim.AdminNote != "pembayaran belum ditemukan" {
			t.Errorf("admin note on the page = %v", v.Claim.AdminNote)
		}
		if auditCount(e, "order.return_to_pending", o.OrderID) != 1 {
			t.Error("no audit row")
		}
	})
	t.Run("[PAY-18] a second return is refused (already pending)", func(t *testing.T) {
		if _, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, o.OrderID, "lagi"); !errors.Is(err, orderflow.ErrInvalidTransition) {
			t.Errorf("error = %v, want ErrInvalidTransition", err)
		}
	})
	t.Run("[PAY-18] a pending order that was never claimed cannot be returned", func(t *testing.T) {
		o2 := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-3333", "x@example.com" })
		if _, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, o2.OrderID, "catatan"); !errors.Is(err, orderflow.ErrInvalidTransition) {
			t.Errorf("error = %v, want ErrInvalidTransition", err)
		}
	})
}

func TestForwardTransitions(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Flow.Complete(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
		t.Errorf("[ORD-07] complete from PAID: %v, want ErrInvalidTransition", err)
	}
	a, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, "")
	if err != nil || a.Status != orders.Processing {
		t.Fatalf("Process: %v %s", err, a.Status)
	}
	if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
		t.Errorf("second process: %v, want ErrInvalidTransition", err)
	}
	if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "JNE001"}); err != nil {
		t.Fatalf("ship: %v", err)
	}
	a, err = e.Flow.Complete(e.Ctx, adminEmail, o.OrderID, "")
	if err != nil || a.Status != orders.Completed {
		t.Fatalf("[ORD-07] Complete: %v %s", err, a.Status)
	}
	for _, action := range []string{"order.process", "order.ship", "order.complete"} {
		if auditCount(e, action, o.OrderID) != 1 {
			t.Errorf("[ADM-06] no audit row %s", action)
		}
	}
	if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
		t.Errorf("COMPLETED is terminal: %v", err)
	}
}

func TestShipment(t *testing.T) {
	setup := func(t *testing.T) (*orderflowtest.Env, checkout.Created) {
		e := orderflowtest.NewStocked(t)
		o := e.Order()
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		return e, o
	}
	in := orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "JNE1234567890"}

	t.Run("[SHP-08] from PROCESSING it stores the shipment and moves to SHIPPED", func(t *testing.T) {
		e, o := setup(t)
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		e.Clk.Advance(2 * time.Hour)
		a, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, in)
		if err != nil {
			t.Fatalf("UpdateShipment: %v", err)
		}
		if a.Status != orders.Shipped || a.Shipment == nil || a.Shipment.Courier != "JNE" || a.Shipment.Service != "REG" || a.Shipment.TrackingNumber != "JNE1234567890" || !a.Shipment.ShippedAt.Equal(e.Clk.Now()) {
			t.Errorf("order = %s shipment %+v", a.Status, a.Shipment)
		}
		if got := e.Count(`SELECT count(*) FROM shipments WHERE order_id = $1 AND provider = 'MANUAL'`, o.OrderID); got != 1 {
			t.Errorf("shipment rows = %d, want 1 MANUAL", got)
		}
		if sent := e.Mail.Of("shipped"); len(sent) != 1 || sent[0].Courier != "JNE" || sent[0].TrackingNo != "JNE1234567890" {
			t.Errorf("[NTF-03] shipped emails = %+v", sent)
		}
		if v := mustTrack(t, e, o.TrackingToken); v.Shipment == nil || v.Shipment.TrackingNumber != "JNE1234567890" || v.Status != orders.Shipped {
			t.Errorf("[ORD-11] buyer page = %+v %s", v.Shipment, v.Status)
		}
	})
	t.Run("[SHP-15] on SHIPPED it only edits the shipment", func(t *testing.T) {
		e, o := setup(t)
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, in); err != nil {
			t.Fatal(err)
		}
		shippedAt := e.Clk.Now()
		e.Clk.Advance(time.Hour)
		a, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "Gojek", Service: "Instant", TrackingNumber: "https://gojek.example/track/1"})
		if err != nil {
			t.Fatalf("edit: %v", err)
		}
		if a.Status != orders.Shipped || a.Shipment == nil || a.Shipment.Courier != "Gojek" || a.Shipment.TrackingNumber != "https://gojek.example/track/1" || !a.Shipment.ShippedAt.Equal(shippedAt) {
			t.Errorf("after edit: %s %+v, want SHIPPED, new courier, original shipped_at", a.Status, a.Shipment)
		}
		if got := len(e.Mail.Of("shipped")); got != 1 {
			t.Errorf("shipped emails = %d, want 1 (an edit does not mail again)", got)
		}
		if logCount(e, o.OrderID, "PROCESSING", "SHIPPED", "ADMIN") != 1 {
			t.Error("shipping log rows != 1")
		}
	})
	t.Run("[SHP-15] on COMPLETED it still edits the shipment", func(t *testing.T) {
		e, o := setup(t)
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, in); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Flow.Complete(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		a, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "YES", TrackingNumber: "JNE999"})
		if err != nil || a.Status != orders.Completed || a.Shipment.TrackingNumber != "JNE999" {
			t.Errorf("err=%v status=%s shipment=%+v", err, a.Status, a.Shipment)
		}
	})
	for _, status := range []string{"AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"} {
		t.Run("[SHP-08] no shipment from "+status, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, in); !errors.Is(err, orderflow.ErrInvalidTransition) {
				t.Errorf("error = %v, want ErrInvalidTransition", err)
			}
			if got := e.Count(`SELECT count(*) FROM shipments WHERE order_id = $1`, o.OrderID); got != 0 {
				t.Errorf("shipment rows = %d, want 0", got)
			}
		})
	}
	t.Run("[SHP-08] empty or over-long fields are validation errors", func(t *testing.T) {
		e, o := setup(t)
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		for name, bad := range map[string]orderflow.ShipmentInput{
			"no courier":       {Service: "REG", TrackingNumber: "X1"},
			"blank service":    {Courier: "JNE", Service: "  ", TrackingNumber: "X1"},
			"no tracking":      {Courier: "JNE", Service: "REG"},
			"long courier":     {Courier: strings.Repeat("a", 61), Service: "REG", TrackingNumber: "X1"},
			"long tracking no": {Courier: "JNE", Service: "REG", TrackingNumber: strings.Repeat("1", 101)},
		} {
			if _, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, bad); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("%s: error = %v, want ErrValidation", name, err)
			}
		}
		if e.Status(o.OrderID) != "PROCESSING" {
			t.Error("a refused shipment changed the status")
		}
	})
}

func TestUpdateAddress(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	const newText = "Jl. Baru No. 99, Cilandak Barat"
	a, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, "  "+newText+" ")
	if err != nil {
		t.Fatalf("UpdateAddress: %v", err)
	}
	if a.Address != newText {
		t.Errorf("[ORD-12] address = %q", a.Address)
	}
	var postal, area string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT postal_code, destination_area_id FROM orders WHERE id = $1`, o.OrderID).Scan(&postal, &area); err != nil {
		t.Fatal(err)
	}
	if postal != "12430" || area != "FAKE-JKT-CILANDAK" {
		t.Errorf("[ORD-12] postal/area changed to %s/%s", postal, area)
	}
	var before, after string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT before::text, after::text FROM audit_logs WHERE action = 'order.address' AND entity_id = $1`, o.OrderID.String()).Scan(&before, &after); err != nil {
		t.Fatalf("[ORD-12] audit row: %v", err)
	}
	if !strings.Contains(before, "Jl. Kopi No. 1, RT 02/RW 03") || !strings.Contains(after, newText) {
		t.Errorf("[ORD-12] audit before=%s after=%s", before, after)
	}

	for _, status := range []string{"AWAITING_PAYMENT", "PAYMENT_REVIEW", "PAID", "PROCESSING"} {
		t.Run("[ORD-12] allowed in "+status, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			if _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, newText); err != nil {
				t.Errorf("error = %v", err)
			}
		})
	}
	for _, status := range []string{"SHIPPED", "COMPLETED", "EXPIRED", "REFUND_REQUIRED", "REFUNDED"} {
		t.Run("[ORD-12] refused in "+status, func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, status)
			if _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, newText); !errors.Is(err, orderflow.ErrAddressLocked) {
				t.Errorf("error = %v, want ErrAddressLocked", err)
			}
			if got := e.Count(`SELECT count(*) FROM orders WHERE id = $1 AND address = $2`, o.OrderID, newText); got != 0 {
				t.Error("the address changed")
			}
		})
	}
	for name, text := range map[string]string{"too short": "Jl. Kopi", "blank": "          ", "too long": strings.Repeat("a", 501)} {
		t.Run("[ORD-12] "+name+" is a validation error", func(t *testing.T) {
			if _, err := e.Flow.UpdateAddress(e.Ctx, adminEmail, o.OrderID, text); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("error = %v, want ErrValidation", err)
			}
		})
	}
}

func TestRefundFlow(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 450, orderflowtest.Date(2026, 12, 20))
	o := e.Order()
	e.Due(o.OrderID)
	mustExpire(t, e)
	// A second buyer takes the stock the late transfer was meant for.
	e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-4444", "late@example.com" })

	t.Run("[E-03] recover with the stock gone fails and the order stays EXPIRED", func(t *testing.T) {
		counter := e.Counter("2026-12-22")
		if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrOutOfStock) {
			t.Fatalf("Recover error = %v, want ErrOutOfStock", err)
		}
		if e.Status(o.OrderID) != "EXPIRED" || e.Counter("2026-12-22") != counter {
			t.Errorf("status=%s counter=%d (was %d)", e.Status(o.OrderID), e.Counter("2026-12-22"), counter)
		}
		if auditCount(e, "order.recover", o.OrderID) != 0 {
			t.Error("a failed recover wrote an audit row")
		}
	})
	t.Run("[PAY-10] the admin marks REFUND_REQUIRED instead; no stock change", func(t *testing.T) {
		ledgerBefore := e.Count(`SELECT count(*) FROM stock_ledger`)
		a, err := e.Flow.RefundRequired(e.Ctx, adminEmail, o.OrderID, "transfer telat")
		if err != nil || a.Status != orders.RefundRequired {
			t.Fatalf("RefundRequired: %v %s", err, a.Status)
		}
		if got := e.Count(`SELECT count(*) FROM stock_ledger`); got != ledgerBefore {
			t.Errorf("ledger rows %d -> %d, want no change", ledgerBefore, got)
		}
		if _, err := e.Flow.Recover(e.Ctx, adminEmail, o.OrderID, ""); !errors.Is(err, orderflow.ErrInvalidTransition) {
			t.Errorf("recover after REFUND_REQUIRED: %v, want ErrInvalidTransition", err)
		}
	})
	t.Run("[PAY-11] REFUNDED needs a note", func(t *testing.T) {
		if _, err := e.Flow.Refunded(e.Ctx, adminEmail, o.OrderID, " "); !errors.Is(err, orderflow.ErrValidation) {
			t.Fatalf("error = %v, want ErrValidation", err)
		}
		if e.Status(o.OrderID) != "REFUND_REQUIRED" {
			t.Fatal("a refused refund changed the status")
		}
		a, err := e.Flow.Refunded(e.Ctx, adminEmail, o.OrderID, "transfer balik BCA 22/12")
		if err != nil || a.Status != orders.Refunded {
			t.Fatalf("Refunded: %v %s", err, a.Status)
		}
		if got := e.Count(`SELECT count(*) FROM order_status_logs WHERE order_id = $1 AND to_status = 'REFUNDED' AND note = 'transfer balik BCA 22/12' AND actor = 'ADMIN'`, o.OrderID); got != 1 {
			t.Errorf("refund note rows = %d, want 1", got)
		}
		if auditCount(e, "order.refunded", o.OrderID) != 1 {
			t.Error("no audit row order.refunded")
		}
	})
	t.Run("[PAY-11] REFUNDED is terminal", func(t *testing.T) {
		if _, err := e.Flow.Refunded(e.Ctx, adminEmail, o.OrderID, "lagi"); !errors.Is(err, orderflow.ErrInvalidTransition) {
			t.Errorf("error = %v, want ErrInvalidTransition", err)
		}
	})
}

func TestAllowedActionsAndMatrix(t *testing.T) {
	want := map[string][]orderflow.Action{
		"AWAITING_PAYMENT": {orderflow.ActionApprove},
		"PAYMENT_REVIEW":   {orderflow.ActionApprove, orderflow.ActionReturnToPending},
		"PAID":             {orderflow.ActionProcess},
		"PROCESSING":       {orderflow.ActionShip},
		"SHIPPED":          {orderflow.ActionComplete},
		"COMPLETED":        {},
		"EXPIRED":          {orderflow.ActionRecover, orderflow.ActionRefundRequired},
		"REFUND_REQUIRED":  {orderflow.ActionRefunded},
		"REFUNDED":         {},
	}
	type op struct {
		action orderflow.Action
		run    func(e *orderflowtest.Env, id uuid.UUID) error
	}
	ops := []op{
		{orderflow.ActionApprove, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.Approve(e.Ctx, adminEmail, id, "")
			return err
		}},
		{orderflow.ActionReturnToPending, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, id, "catatan")
			return err
		}},
		{orderflow.ActionRecover, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.Recover(e.Ctx, adminEmail, id, "")
			return err
		}},
		{orderflow.ActionProcess, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.Process(e.Ctx, adminEmail, id, "")
			return err
		}},
		{orderflow.ActionShip, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, id, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "X1"})
			return err
		}},
		{orderflow.ActionRefundRequired, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.RefundRequired(e.Ctx, adminEmail, id, "")
			return err
		}},
		{orderflow.ActionRefunded, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.Refunded(e.Ctx, adminEmail, id, "refund")
			return err
		}},
		{orderflow.ActionComplete, func(e *orderflowtest.Env, id uuid.UUID) error {
			_, err := e.Flow.Complete(e.Ctx, adminEmail, id, "")
			return err
		}},
	}
	for _, status := range orders.AllStatuses() {
		t.Run("[ORD-01] "+string(status), func(t *testing.T) {
			e := orderflowtest.NewStocked(t)
			o := e.Order()
			e.Exec(`UPDATE orders SET status = $2, paid_at = now() WHERE id = $1`, o.OrderID, string(status))
			a, err := e.Flow.AdminGet(e.Ctx, o.OrderID)
			if err != nil {
				t.Fatal(err)
			}
			got := slices.Clone(a.AllowedActions)
			slices.Sort(got)
			exp := slices.Clone(want[string(status)])
			slices.Sort(exp)
			if !slices.Equal(got, exp) && !(len(got) == 0 && len(exp) == 0) {
				t.Fatalf("allowed_actions = %v, want %v", got, exp)
			}
			for _, o2 := range ops {
				if slices.Contains(exp, o2.action) {
					continue // the allowed ones are exercised end to end by the tests above
				}
				if o2.action == orderflow.ActionShip && (status == orders.Shipped || status == orders.Completed) {
					continue // PATCH shipment also corrects a shipment after shipping (SHP-15); covered in TestShipment
				}
				if err := o2.run(e, o.OrderID); !errors.Is(err, orderflow.ErrInvalidTransition) {
					t.Errorf("%s from %s: error = %v, want ErrInvalidTransition", o2.action, status, err)
				}
				if e.Status(o.OrderID) != string(status) {
					t.Fatalf("%s from %s changed the status to %s", o2.action, status, e.Status(o.OrderID))
				}
			}
		})
	}
}

func TestAutoComplete(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	for _, step := range []func() error{
		func() error { _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); return err },
		func() error { _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); return err },
		func() error {
			_, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "A1"})
			return err
		},
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	shipped := e.Clk.Now()
	count := func() int {
		n, err := e.Flow.CompleteDue(e.Ctx)
		if err != nil {
			t.Fatalf("CompleteDue: %v", err)
		}
		return n
	}
	e.Clk.Set(shipped.Add(7*24*time.Hour - time.Second))
	if n := count(); n != 0 || e.Status(o.OrderID) != "SHIPPED" {
		t.Fatalf("[ORD-07] one second before 7 days: completed=%d status=%s", n, e.Status(o.OrderID))
	}
	e.Clk.Set(shipped.Add(7 * 24 * time.Hour))
	if n := count(); n != 1 || e.Status(o.OrderID) != "COMPLETED" {
		t.Fatalf("[ORD-07] at 7 days: completed=%d status=%s", n, e.Status(o.OrderID))
	}
	if logCount(e, o.OrderID, "SHIPPED", "COMPLETED", "SYSTEM") != 1 {
		t.Error("[ORD-07] no SYSTEM completion log")
	}
	if n := count(); n != 0 {
		t.Errorf("[ORD-07] second run completed %d", n)
	}
	t.Run("[ORD-07] follows completed_after_days", func(t *testing.T) {
		e := orderflowtest.NewStocked(t)
		e.Update(settings.Patch{CompletedAfterDays: ptr(2)})
		o := e.Order()
		for _, err := range []error{
			func() error { _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); return err }(),
			func() error { _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); return err }(),
			func() error {
				_, err := e.Flow.UpdateShipment(e.Ctx, adminEmail, o.OrderID, orderflow.ShipmentInput{Courier: "JNE", Service: "REG", TrackingNumber: "A1"})
				return err
			}(),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		e.Clk.Advance(2 * 24 * time.Hour)
		if n, err := e.Flow.CompleteDue(e.Ctx); err != nil || n != 1 {
			t.Errorf("completed=%d err=%v, want 1 after 2 days", n, err)
		}
	})
}
