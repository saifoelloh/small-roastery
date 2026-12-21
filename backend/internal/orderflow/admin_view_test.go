package orderflow_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
)

// sameAmount makes order b carry the transfer amount of order a (both have the same base, so only the unique code
// differs); legal once a is no longer active.
func sameAmount(e *orderflowtest.Env, a, b checkout.Created) {
	e.T.Helper()
	e.Exec(`UPDATE orders SET unique_code = $2, transfer_amount_idr = $3 WHERE id = $1`, b.OrderID, a.UniqueCode, a.TransferAmountIDR)
}

func TestAdminGet(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	v := e.Voucher(nil)
	o := e.Order(func(in *checkout.Input) {
		in.VoucherCode = v.Code
		in.DestLat, in.DestLng = ptr(-6.289), ptr(106.799)
	})
	claim(t, e, o.TrackingToken)
	a, err := e.Flow.AdminGet(e.Ctx, o.OrderID)
	if err != nil {
		t.Fatalf("AdminGet: %v", err)
	}
	t.Run("[ADM-04] the admin sees the unmasked order", func(t *testing.T) {
		if a.ID != o.OrderID || a.OrderNumber != o.OrderNumber || a.Status != orders.PaymentReview {
			t.Errorf("id/number/status = %s/%s/%s", a.ID, a.OrderNumber, a.Status)
		}
		if a.CustomerName != "Budi Santoso" || a.Phone != "6281234567890" || a.Email != "budi@example.com" {
			t.Errorf("customer = %q %q %q", a.CustomerName, a.Phone, a.Email)
		}
		if a.Address != "Jl. Kopi No. 1, RT 02/RW 03" || a.PostalCode != "12430" || a.DestinationAreaID != "FAKE-JKT-CILANDAK" {
			t.Errorf("address = %q %q %q", a.Address, a.PostalCode, a.DestinationAreaID)
		}
		if a.DestLat == nil || a.DestLng == nil || *a.DestLat < -6.2891 || *a.DestLat > -6.2889 || *a.DestLng < 106.7989 || *a.DestLng > 106.7991 {
			t.Errorf("coordinates = %v %v", a.DestLat, a.DestLng)
		}
		snap, _ := e.Settings.Get(e.Ctx)
		if a.TotalWeightG != 450+snap.PackagingTareG {
			t.Errorf("total weight = %d, want 450 + tare %d", a.TotalWeightG, snap.PackagingTareG)
		}
		if a.SubtotalIDR != 210000 || a.DiscountIDR != 21000 || a.ShippingCostIDR != 15000 || a.UniqueCode != o.UniqueCode || a.TransferAmountIDR != o.TransferAmountIDR {
			t.Errorf("amounts = %d %d %d %d %d", a.SubtotalIDR, a.DiscountIDR, a.ShippingCostIDR, a.UniqueCode, a.TransferAmountIDR)
		}
		if a.VoucherCode == nil || *a.VoucherCode != v.Code {
			t.Errorf("voucher_code = %v, want %s", a.VoucherCode, v.Code)
		}
		if len(a.Items) != 2 || a.Items[0].WeightG != 100 || a.Items[0].Quantity != 2 {
			t.Errorf("items = %+v", a.Items)
		}
		if a.Shipping.Courier != "JNE" || a.Shipping.Class != "REGULAR" || a.Shipment != nil || a.PaidAt != nil {
			t.Errorf("shipping=%+v shipment=%v paid=%v", a.Shipping, a.Shipment, a.PaidAt)
		}
	})
	t.Run("[PAY-13] the claim detail is there", func(t *testing.T) {
		if a.PaymentClaimedAt == nil || !a.PaymentClaimedAt.Equal(e.Clk.Now()) || a.ClaimCount != 1 {
			t.Errorf("claim = %v count %d", a.PaymentClaimedAt, a.ClaimCount)
		}
	})
	t.Run("[ORD-02] the timeline carries notes", func(t *testing.T) {
		if _, err := e.Flow.ReturnToPending(e.Ctx, adminEmail, o.OrderID, "belum masuk"); err != nil {
			t.Fatal(err)
		}
		a2, _ := e.Flow.AdminGet(e.Ctx, o.OrderID)
		last := a2.Timeline[len(a2.Timeline)-1]
		if len(a2.Timeline) != 3 || last.Note != "belum masuk" || last.Actor != orders.Admin || last.To != orders.AwaitingPayment {
			t.Errorf("timeline = %+v", a2.Timeline)
		}
	})
	t.Run("an unknown id is not found", func(t *testing.T) {
		if _, err := e.Flow.AdminGet(e.Ctx, uuid.New()); !errors.Is(err, orderflow.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
	})
}

func TestAmountDuplicates(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 20000, orderflowtest.Date(2026, 12, 20))
	old := expired(t, e)
	e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-0001", "gap@example.com" }) // keeps the day busy
	fresh := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-0002", "fresh@example.com" })
	sameAmount(e, old, fresh)

	dupsOf := func(id uuid.UUID) []orderflow.DuplicateRef {
		a, err := e.Flow.AdminGet(e.Ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return a.AmountDuplicates
	}
	t.Run("[PAY-09] an active order lists the expired one with the same amount", func(t *testing.T) {
		d := dupsOf(fresh.OrderID)
		if len(d) != 1 || d[0].ID != old.OrderID || d[0].OrderNumber != old.OrderNumber || d[0].Status != orders.Expired {
			t.Errorf("duplicates = %+v, want the expired order", d)
		}
	})
	t.Run("[PAY-09] and the other way round; never itself", func(t *testing.T) {
		d := dupsOf(old.OrderID)
		if len(d) != 1 || d[0].ID != fresh.OrderID || d[0].Status != orders.AwaitingPayment {
			t.Errorf("duplicates = %+v, want the active order", d)
		}
	})
	t.Run("[PAY-09] the list shows the same warning", func(t *testing.T) {
		res, err := e.Flow.AdminList(e.Ctx, orderflow.ListQuery{Amount: ptr(old.TransferAmountIDR)})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 2 {
			t.Fatalf("total = %d, want the two orders with that amount", res.Total)
		}
		for _, s := range res.Items {
			if len(s.AmountDuplicates) != 1 {
				t.Errorf("order %s duplicates = %+v", s.OrderNumber, s.AmountDuplicates)
			}
		}
	})
	t.Run("[PAY-09] an unrelated amount has no duplicates", func(t *testing.T) {
		other := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-0003", "other@example.com" })
		if d := dupsOf(other.OrderID); len(d) != 0 {
			t.Errorf("duplicates = %+v, want none", d)
		}
	})
	t.Run("[PAY-09] a paid order with the same amount is not a warning", func(t *testing.T) {
		paid := e.Order(func(in *checkout.Input) { in.Phone, in.Email = "0813-1111-0004", "paid@example.com" })
		if _, err := e.Flow.Approve(e.Ctx, adminEmail, paid.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		sameAmount(e, paid, fresh)
		for _, d := range dupsOf(fresh.OrderID) {
			if d.ID == paid.OrderID {
				t.Errorf("a PAID order was listed as a duplicate: %+v", d)
			}
		}
		sameAmount(e, old, fresh) // restore
	})
	t.Run("[PAY-09] an order that expired more than 30 days ago drops out", func(t *testing.T) {
		e.Clk.Advance(30 * 24 * time.Hour)
		if d := dupsOf(fresh.OrderID); len(d) != 1 {
			t.Errorf("after exactly 30 days: %+v, want the expired order still listed", d)
		}
		e.Clk.Advance(time.Second)
		if d := dupsOf(fresh.OrderID); len(d) != 0 {
			t.Errorf("one second past 30 days: %+v, want none", d)
		}
	})
}

func TestAdminList(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 30000, orderflowtest.Date(2026, 12, 20))
	mk := func(i int, name string) checkout.Created {
		o := e.Order(func(in *checkout.Input) {
			in.CustomerName = name
			in.Phone, in.Email = fmt.Sprintf("08134%06d", i), fmt.Sprintf("buyer%d@example.com", i)
		})
		e.Clk.Advance(time.Minute)
		return o
	}
	o1 := mk(1, "Ani Wijaya")
	o2 := mk(2, "Budi Santoso")
	o3 := mk(3, "Citra Dewi")
	o4 := mk(4, "Dedi_100%")
	claim(t, e, o1.TrackingToken) // o1 is the oldest, yet PAYMENT_REVIEW sorts first
	if _, err := e.Flow.Approve(e.Ctx, adminEmail, o3.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	list := func(q orderflow.ListQuery) orderflow.ListResult {
		t.Helper()
		r, err := e.Flow.AdminList(e.Ctx, q)
		if err != nil {
			t.Fatalf("AdminList: %v", err)
		}
		return r
	}
	numbers := func(r orderflow.ListResult) []string {
		var out []string
		for _, s := range r.Items {
			out = append(out, s.OrderNumber)
		}
		return out
	}
	eq := func(got, want []string) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	t.Run("[PAY-07] PAYMENT_REVIEW first, then newest first", func(t *testing.T) {
		r := list(orderflow.ListQuery{})
		want := []string{o1.OrderNumber, o4.OrderNumber, o3.OrderNumber, o2.OrderNumber}
		if !eq(numbers(r), want) || r.Total != 4 || r.Page != 1 || r.PageSize != 20 {
			t.Errorf("order = %v total=%d page=%d size=%d, want %v 4 1 20", numbers(r), r.Total, r.Page, r.PageSize, want)
		}
	})
	t.Run("[PAY-07] summary fields", func(t *testing.T) {
		r := list(orderflow.ListQuery{Q: o1.OrderNumber})
		if len(r.Items) != 1 {
			t.Fatalf("items = %d", len(r.Items))
		}
		s := r.Items[0]
		if s.ID != o1.OrderID || s.Status != orders.PaymentReview || s.CustomerName != "Ani Wijaya" || s.TransferAmountIDR != o1.TransferAmountIDR || s.ItemCount != 2 || s.PaymentClaimedAt == nil {
			t.Errorf("summary = %+v", s)
		}
	})
	t.Run("[PAY-07] filter by status", func(t *testing.T) {
		r := list(orderflow.ListQuery{Status: ptr(orders.Paid)})
		if !eq(numbers(r), []string{o3.OrderNumber}) || r.Total != 1 {
			t.Errorf("paid = %v", numbers(r))
		}
		if r := list(orderflow.ListQuery{Status: ptr(orders.Expired)}); r.Total != 0 || len(r.Items) != 0 {
			t.Errorf("expired = %v, want none", numbers(r))
		}
	})
	t.Run("[PAY-07] filter by the exact amount", func(t *testing.T) {
		r := list(orderflow.ListQuery{Amount: ptr(o2.TransferAmountIDR)})
		if !eq(numbers(r), []string{o2.OrderNumber}) {
			t.Errorf("by amount = %v", numbers(r))
		}
		if r := list(orderflow.ListQuery{Amount: ptr(o2.TransferAmountIDR + 1)}); r.Total != 0 {
			t.Errorf("amount+1 matched %v", numbers(r))
		}
	})
	t.Run("[ADM-04] search by number, name, email and phone", func(t *testing.T) {
		for name, q := range map[string]struct {
			q    string
			want string
		}{
			"order number lower case": {"  " + lower(o2.OrderNumber) + " ", o2.OrderNumber},
			"name part":               {"citra", o3.OrderNumber},
			"email":                   {"buyer4@example.com", o4.OrderNumber},
			"phone national":          {"0813400" + "0001", o1.OrderNumber},
			"phone e164":              {"62813400" + "0002", o2.OrderNumber},
		} {
			if r := list(orderflow.ListQuery{Q: q.q}); !eq(numbers(r), []string{q.want}) {
				t.Errorf("%s: %q -> %v, want %s", name, q.q, numbers(r), q.want)
			}
		}
		if r := list(orderflow.ListQuery{Q: "nobody-here"}); r.Total != 0 {
			t.Errorf("no match returned %v", numbers(r))
		}
	})
	t.Run("[ADM-04] LIKE wildcards in the search are literal", func(t *testing.T) {
		if r := list(orderflow.ListQuery{Q: "%"}); !eq(numbers(r), []string{o4.OrderNumber}) {
			t.Errorf(`"%%" -> %v, want only the name containing a literal %%`, numbers(r))
		}
		if r := list(orderflow.ListQuery{Q: "_"}); !eq(numbers(r), []string{o4.OrderNumber}) {
			t.Errorf(`"_" -> %v, want only the name containing a literal _`, numbers(r))
		}
	})
	t.Run("[ADM-09] paging", func(t *testing.T) {
		r := list(orderflow.ListQuery{Page: 2, PageSize: 3})
		if r.Total != 4 || r.Page != 2 || r.PageSize != 3 || !eq(numbers(r), []string{o2.OrderNumber}) {
			t.Errorf("page 2 size 3 = %v total %d", numbers(r), r.Total)
		}
		if r := list(orderflow.ListQuery{Page: 9, PageSize: 3}); len(r.Items) != 0 || r.Total != 4 {
			t.Errorf("page 9 = %v total %d", numbers(r), r.Total)
		}
	})
	t.Run("[ADM-09] page size above 100 or page below 1 is a validation error", func(t *testing.T) {
		for _, q := range []orderflow.ListQuery{{PageSize: 101}, {Page: -1}, {PageSize: -5}} {
			if _, err := e.Flow.AdminList(e.Ctx, q); !errors.Is(err, orderflow.ErrValidation) {
				t.Errorf("%+v: error = %v, want ErrValidation", q, err)
			}
		}
		if r := list(orderflow.ListQuery{PageSize: 100}); r.PageSize != 100 {
			t.Errorf("page size 100 = %d", r.PageSize)
		}
	})
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}
