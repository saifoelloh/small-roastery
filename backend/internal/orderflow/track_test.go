package orderflow_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
)

func mustTrack(t *testing.T, e *orderflowtest.Env, token string) orderflow.View {
	t.Helper()
	v, err := e.Flow.Track(e.Ctx, token)
	if err != nil {
		t.Fatalf("Track: %v", err)
	}
	return v
}

func tokenOf(t *testing.T, e *orderflowtest.Env, number string) string {
	t.Helper()
	var tok string
	if err := e.Pool.QueryRow(e.Ctx, `SELECT tracking_token FROM orders WHERE order_number = $1`, number).Scan(&tok); err != nil {
		t.Fatal(err)
	}
	return tok
}

func TestTrackView(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	v := mustTrack(t, e, o.TrackingToken)

	t.Run("[ORD-05] status, amounts and items come from the order", func(t *testing.T) {
		if v.OrderNumber != o.OrderNumber || v.Status != orders.AwaitingPayment {
			t.Errorf("number/status = %s/%s", v.OrderNumber, v.Status)
		}
		if v.SubtotalIDR != 210000 || v.DiscountIDR != 0 || v.ShippingCostIDR != 15000 || v.TransferAmountIDR != 225000+int64(o.UniqueCode) || v.UniqueCode != o.UniqueCode {
			t.Errorf("amounts = %d/%d/%d/%d code %d", v.SubtotalIDR, v.DiscountIDR, v.ShippingCostIDR, v.TransferAmountIDR, v.UniqueCode)
		}
		want := []orderflow.ViewItem{
			{Name: "Gayo Honey", WeightG: 100, UnitPriceIDR: 50000, LineTotalIDR: 100000, Quantity: 2},
			{Name: "Gayo Honey", WeightG: 250, UnitPriceIDR: 110000, LineTotalIDR: 110000, Quantity: 1},
		}
		if len(v.Items) != 2 || v.Items[0] != want[0] || v.Items[1] != want[1] {
			t.Errorf("items = %+v, want %+v", v.Items, want)
		}
		if !v.ExpiresAt.Equal(o.ExpiresAt) || v.PaidAt != nil || v.Shipment != nil {
			t.Errorf("expires=%v paid=%v shipment=%v", v.ExpiresAt, v.PaidAt, v.Shipment)
		}
		if v.EstShipDate == nil || !v.EstShipDate.Equal(o.EstShipDate) {
			t.Errorf("est ship date = %v, want %v", v.EstShipDate, o.EstShipDate)
		}
		if len(v.BankAccounts) != 1 || v.BankAccounts[0].AccountNumber != "1234567890" {
			t.Errorf("bank accounts = %+v", v.BankAccounts)
		}
		if v.Shipping.Courier != "JNE" || v.Shipping.Service != "REG" || v.Shipping.Class != "REGULAR" || v.Shipping.CostIDR != 15000 || v.Shipping.ETDText != "2 - 3 days" {
			t.Errorf("shipping = %+v", v.Shipping)
		}
	})
	t.Run("[ORD-05] personal data is masked", func(t *testing.T) {
		if v.CustomerName != "Budi Santoso" || v.PhoneMasked != "****7890" || v.EmailMasked != "b***@example.com" || v.AddressMasked != "12430" {
			t.Errorf("customer=%q phone=%q email=%q address=%q", v.CustomerName, v.PhoneMasked, v.EmailMasked, v.AddressMasked)
		}
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"Jl. Kopi", "RT 02", "081234567890", "6281234567890", "812345678", "budi@example.com", "Budi@Example.com", "FAKE-JKT-CILANDAK", "203.0.113.7", o.TrackingToken} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("[ORD-05] the page leaks %q: %s", secret, raw)
			}
		}
	})
	t.Run("[ORD-11] timeline starts with the creation entry", func(t *testing.T) {
		if len(v.Timeline) != 1 {
			t.Fatalf("timeline = %+v", v.Timeline)
		}
		en := v.Timeline[0]
		if en.From != nil || en.To != orders.AwaitingPayment || en.Actor != orders.Buyer || !en.CreatedAt.Equal(orderflowtest.T0) {
			t.Errorf("entry = %+v", en)
		}
	})
	t.Run("claim state of a fresh order", func(t *testing.T) {
		c := v.Claim
		if !c.CanClaim || c.CanUndo || c.UndoDeadline != nil || c.ClaimCount != 0 || c.NextClaimAt != nil || c.AdminNote != nil {
			t.Errorf("claim = %+v", c)
		}
	})
}

func TestTrackTimelineAndNotes(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	e.Clk.Advance(time.Hour)
	e.Exec(`UPDATE orders SET status = 'PAYMENT_REVIEW' WHERE id = $1`, o.OrderID)
	e.Exec(`INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note, created_at) VALUES ($1, 'AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'BUYER', 'buyer secret note', $2)`, o.OrderID, e.Clk.Now())
	e.Clk.Advance(time.Hour)
	e.Exec(`INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note, created_at) VALUES ($1, 'PAYMENT_REVIEW', 'AWAITING_PAYMENT', 'ADMIN', 'mutasi belum masuk', $2)`, o.OrderID, e.Clk.Now())
	e.Exec(`UPDATE orders SET status = 'AWAITING_PAYMENT' WHERE id = $1`, o.OrderID)
	e.Clk.Advance(time.Hour)
	e.Exec(`INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note, created_at) VALUES ($1, 'AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'BUYER', '', $2)`, o.OrderID, e.Clk.Now())
	e.Clk.Advance(time.Hour)
	e.Exec(`INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note, created_at) VALUES ($1, 'PAYMENT_REVIEW', 'AWAITING_PAYMENT', 'BUYER', 'buyer undo secret', $2)`, o.OrderID, e.Clk.Now())
	e.Clk.Advance(time.Hour)
	if !approveRaw(t, e, o.OrderID) {
		t.Fatal("approve failed")
	}
	e.Exec(`UPDATE order_status_logs SET note = 'internal-only approve note' WHERE order_id = $1 AND to_status = 'PAID'`, o.OrderID)

	v := mustTrack(t, e, o.TrackingToken)
	t.Run("[ORD-11] timeline lists every transition oldest first with actor kind only", func(t *testing.T) {
		type step struct {
			from  string
			to    orders.Status
			actor orders.Actor
		}
		want := []step{
			{"", orders.AwaitingPayment, orders.Buyer},
			{"AWAITING_PAYMENT", orders.PaymentReview, orders.Buyer},
			{"PAYMENT_REVIEW", orders.AwaitingPayment, orders.Admin},
			{"AWAITING_PAYMENT", orders.PaymentReview, orders.Buyer},
			{"PAYMENT_REVIEW", orders.AwaitingPayment, orders.Buyer},
			{"AWAITING_PAYMENT", orders.Paid, orders.Admin},
		}
		if len(v.Timeline) != len(want) {
			t.Fatalf("timeline = %+v", v.Timeline)
		}
		for i, w := range want {
			got := step{"", v.Timeline[i].To, v.Timeline[i].Actor}
			if v.Timeline[i].From != nil {
				got.from = string(*v.Timeline[i].From)
			}
			if got != w {
				t.Errorf("entry %d = %+v, want %+v", i, got, w)
			}
			if i > 0 && !v.Timeline[i].CreatedAt.After(v.Timeline[i-1].CreatedAt) {
				t.Errorf("entry %d is not after entry %d", i, i-1)
			}
		}
	})
	t.Run("[PAY-18] only the return-to-pending note is shown, as claim.admin_note", func(t *testing.T) {
		if v.Claim.AdminNote == nil || *v.Claim.AdminNote != "mutasi belum masuk" {
			t.Errorf("admin note = %v, want mutasi belum masuk", v.Claim.AdminNote)
		}
		raw, _ := json.Marshal(v)
		for _, secret := range []string{"buyer secret note", "internal-only approve note", "buyer undo secret"} {
			if strings.Contains(string(raw), secret) {
				t.Errorf("[ORD-05] internal note %q leaked: %s", secret, raw)
			}
		}
	})
	t.Run("[ORD-11] paid order shows paid_at", func(t *testing.T) {
		if v.Status != orders.Paid || v.PaidAt == nil || !v.PaidAt.Equal(e.Clk.Now()) {
			t.Errorf("status=%s paid_at=%v, want PAID at %v", v.Status, v.PaidAt, e.Clk.Now())
		}
	})
}

func TestTrackShipment(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	if v := mustTrack(t, e, o.TrackingToken); v.Shipment != nil {
		t.Fatalf("[ORD-11] shipment before shipping = %+v, want nil", v.Shipment)
	}
	shipped := e.Clk.Now().Add(48 * time.Hour)
	e.Exec(`INSERT INTO shipments (order_id, provider, courier, service, tracking_number, shipped_at) VALUES ($1, 'MANUAL', 'JNE', 'REG', 'JNE1234567890', $2)`, o.OrderID, shipped)
	v := mustTrack(t, e, o.TrackingToken)
	if v.Shipment == nil || v.Shipment.Courier != "JNE" || v.Shipment.Service != "REG" || v.Shipment.TrackingNumber != "JNE1234567890" || !v.Shipment.ShippedAt.Equal(shipped) {
		t.Errorf("[ORD-11] shipment = %+v", v.Shipment)
	}
}

func TestTrackUnknownTokens(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	flip := o.TrackingToken[:len(o.TrackingToken)-1] + map[bool]string{true: "A", false: "B"}[o.TrackingToken[len(o.TrackingToken)-1] != 'A']
	for name, tok := range map[string]string{
		"order number":    o.OrderNumber,
		"order id":        o.OrderID.String(),
		"empty":           "",
		"truncated":       o.TrackingToken[:20],
		"last char wrong": flip,
		"extra char":      o.TrackingToken + "x",
		"sql-ish":         "' OR '1'='1",
	} {
		t.Run("[ORD-06] "+name, func(t *testing.T) {
			if _, err := e.Flow.Track(e.Ctx, tok); !errors.Is(err, orderflow.ErrNotFound) {
				t.Errorf("Track(%q) error = %v, want ErrNotFound", tok, err)
			}
		})
	}
	if _, err := e.Flow.Track(e.Ctx, o.TrackingToken); err != nil {
		t.Errorf("[ORD-06] control: the real token must work: %v", err)
	}
}

func TestLookup(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	g := e.Order(func(in *checkout.Input) { in.Email, in.Phone = "Budi.S+shop@Gmail.com", "0813-1111-2222" })
	lookup := func(number, email, last4 string) (string, error) { return e.Flow.Lookup(e.Ctx, number, email, last4) }

	t.Run("[ORD-10] number plus email opens the order", func(t *testing.T) {
		if tok, err := lookup(o.OrderNumber, "budi@example.com", ""); err != nil || tok != o.TrackingToken {
			t.Errorf("token=%q err=%v", tok, err)
		}
	})
	t.Run("[ORD-10] email case and spaces do not matter", func(t *testing.T) {
		if tok, err := lookup(" "+strings.ToLower(o.OrderNumber)+" ", " BUDI@Example.COM ", ""); err != nil || tok != o.TrackingToken {
			t.Errorf("token=%q err=%v", tok, err)
		}
	})
	t.Run("[ORD-10] number plus last four phone digits opens the order", func(t *testing.T) {
		if tok, err := lookup(o.OrderNumber, "", "7890"); err != nil || tok != o.TrackingToken {
			t.Errorf("token=%q err=%v", tok, err)
		}
	})
	t.Run("[ORD-10] a Gmail alias counts as the same email", func(t *testing.T) {
		if tok, err := lookup(g.OrderNumber, "budis@gmail.com", ""); err != nil || tok != g.TrackingToken {
			t.Errorf("token=%q err=%v", tok, err)
		}
	})
	t.Run("[ORD-10] the token never opens another buyer's order", func(t *testing.T) {
		if tok, _ := lookup(o.OrderNumber, "budi@example.com", ""); tok == g.TrackingToken {
			t.Error("lookup returned the other order's token")
		}
	})

	wrong := map[string][3]string{
		"wrong email":            {o.OrderNumber, "someone@example.com", ""},
		"wrong last four digits": {o.OrderNumber, "", "7891"},
		"unknown order number":   {"RST-261222-ZZZZ", "budi@example.com", ""},
		"unknown number, phone":  {"RST-261222-ZZZZ", "", "7890"},
		"email of another order": {o.OrderNumber, "budis@gmail.com", ""},
		"last four of another":   {o.OrderNumber, "", "2222"},
	}
	var first error
	for name, a := range wrong {
		t.Run("[ORD-10] "+name+" gives the uniform not-found", func(t *testing.T) {
			tok, err := lookup(a[0], a[1], a[2])
			if !errors.Is(err, orderflow.ErrNotFound) || tok != "" {
				t.Fatalf("token=%q err=%v, want ErrNotFound", tok, err)
			}
			if first == nil {
				first = err
			} else if err.Error() != first.Error() {
				t.Errorf("error text %q differs from %q: the answer must not tell cases apart", err, first)
			}
		})
	}
	for name, a := range map[string][3]string{
		"neither email nor phone": {o.OrderNumber, "", ""},
		"both email and phone":    {o.OrderNumber, "budi@example.com", "7890"},
		"malformed last four":     {o.OrderNumber, "", "78x0"},
		"short last four":         {o.OrderNumber, "", "890"},
		"malformed email":         {o.OrderNumber, "not-an-email", ""},
		"empty order number":      {"", "budi@example.com", ""},
	} {
		t.Run("[ORD-10] "+name+" is a validation error", func(t *testing.T) {
			if _, err := lookup(a[0], a[1], a[2]); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("error = %v, want ErrValidation", err)
			}
		})
	}
}
