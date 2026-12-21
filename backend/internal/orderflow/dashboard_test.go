package orderflow_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/checkout"
	"smallroastery/internal/orderflow"
	"smallroastery/internal/orderflow/orderflowtest"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/shipping"
)

func dash(t *testing.T, e *orderflowtest.Env) orderflow.Dashboard {
	t.Helper()
	d, err := e.Flow.Dashboard(e.Ctx)
	if err != nil {
		t.Fatalf("Dashboard: %v", err)
	}
	return d
}

func approve(t *testing.T, e *orderflowtest.Env, o checkout.Created) {
	t.Helper()
	if _, err := e.Flow.Approve(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
		t.Fatalf("approve %s: %v", o.OrderNumber, err)
	}
}

func TestDashboardCounts(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	e.Roasted(e.Gayo, 3000, orderflowtest.Date(2026, 12, 21)) // 7 orders x 450 g need more than the default 2000 g
	e.Order()                                                 // awaiting 1
	e.Order()                                                 // awaiting 2
	review := e.Order()
	paid, processing, shipped, expired := e.Order(), e.Order(), e.Order(), e.Order()
	if _, err := e.Flow.ClaimPayment(e.Ctx, review.TrackingToken, orderflow.ClaimInput{}); err != nil {
		t.Fatal(err)
	}
	for _, o := range []checkout.Created{paid, processing, shipped} {
		approve(t, e, o)
	}
	if _, err := e.Flow.Process(e.Ctx, adminEmail, processing.OrderID, ""); err != nil {
		t.Fatal(err)
	}
	e.Exec(`UPDATE orders SET status = 'SHIPPED' WHERE id = $1`, shipped.OrderID)
	e.Exec(`UPDATE orders SET status = 'EXPIRED' WHERE id = $1`, expired.OrderID)

	d := dash(t, e)
	if d.AwaitingPayment != 2 {
		t.Errorf("[ADM-03] awaiting = %d, want 2 (7 orders: 2 awaiting, 1 review, 1 paid, 1 processing, 1 shipped, 1 expired)", d.AwaitingPayment)
	}
	if d.PaymentReview != 1 {
		t.Errorf("[ADM-03] payment review = %d, want 1", d.PaymentReview)
	}
	if d.ToProcess != 1 {
		t.Errorf("[ADM-03] to process = %d, want 1 (PAID only; PROCESSING and SHIPPED do not count)", d.ToProcess)
	}
}

func TestDashboardEmpty(t *testing.T) {
	e := orderflowtest.New(t)
	d := dash(t, e)
	if d.AwaitingPayment != 0 || d.PaymentReview != 0 || d.ToProcess != 0 || d.LateCount != 0 || len(d.Late) != 0 || len(d.Stock) != 0 || d.Quota.Used != 0 {
		t.Errorf("[ADM-03] empty shop dashboard = %+v", d)
	}
}

func TestDashboardLateShipping(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	o := e.Order()
	approve(t, e, o) // paid Tue 2026-12-22 10:00 Jakarta, before the 15:00 cut-off: ships 2026-12-22
	unpaid := e.Order()
	_ = unpaid

	t.Run("[SHP-12] on the promised ship day the order is not late, even at 23:59:59 Jakarta", func(t *testing.T) {
		e.Clk.Set(time.Date(2026, 12, 22, 16, 59, 59, 0, time.UTC))
		if d := dash(t, e); d.LateCount != 0 || len(d.Late) != 0 {
			t.Errorf("late = %d %+v, want none", d.LateCount, d.Late)
		}
	})

	e.Clk.Set(time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC)) // 00:00 Wed Jakarta
	t.Run("[SHP-12] from midnight after the ship day the paid order is late with its promise", func(t *testing.T) {
		d := dash(t, e)
		if d.LateCount != 1 || len(d.Late) != 1 {
			t.Fatalf("late = %d %+v, want exactly the paid order", d.LateCount, d.Late)
		}
		l := d.Late[0]
		if l.ID != o.OrderID || l.OrderNumber != o.OrderNumber || l.Status != orders.Paid || l.PaidAt == nil ||
			!l.PaidAt.Equal(time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)) || l.PromisedShipDate.Format("2006-01-02") != "2026-12-22" {
			t.Errorf("late order = %+v", l)
		}
	})
	t.Run("[SHP-12] agrees with the pure shipping.IsLate rule", func(t *testing.T) {
		snap, err := e.Settings.Get(e.Ctx)
		if err != nil {
			t.Fatal(err)
		}
		p, err := snap.Promise()
		if err != nil {
			t.Fatal(err)
		}
		paid := time.Date(2026, 12, 22, 3, 0, 0, 0, time.UTC)
		for _, now := range []time.Time{time.Date(2026, 12, 22, 16, 59, 59, 0, time.UTC), time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC)} {
			e.Clk.Set(now)
			want := shipping.IsLate(paid, now, shipping.ClassRegular, p)
			if got := dash(t, e).LateCount == 1; got != want {
				t.Errorf("at %s dashboard late=%v, IsLate=%v", now, got, want)
			}
		}
		e.Clk.Set(time.Date(2026, 12, 22, 17, 0, 0, 0, time.UTC))
	})
	t.Run("[SHP-12] unpaid orders are never late, even after their est ship date", func(t *testing.T) {
		if d := dash(t, e); d.LateCount != 1 {
			t.Errorf("late count = %d, want 1 (the unpaid order must not count)", d.LateCount)
		}
	})
	t.Run("[SHP-12] PROCESSING is still unshipped and late; SHIPPED is not", func(t *testing.T) {
		if _, err := e.Flow.Process(e.Ctx, adminEmail, o.OrderID, ""); err != nil {
			t.Fatal(err)
		}
		d := dash(t, e)
		if d.LateCount != 1 || d.Late[0].Status != orders.Processing || d.ToProcess != 0 {
			t.Errorf("processing: late=%d %+v toProcess=%d", d.LateCount, d.Late, d.ToProcess)
		}
		e.Exec(`UPDATE orders SET status = 'SHIPPED' WHERE id = $1`, o.OrderID)
		if d := dash(t, e); d.LateCount != 0 || len(d.Late) != 0 {
			t.Errorf("shipped order still late: %d %+v", d.LateCount, d.Late)
		}
	})
}

func TestDashboardLateOrderAndCap(t *testing.T) {
	e := orderflowtest.New(t)
	e.Roasted(e.Gayo, 40000, orderflowtest.Date(2026, 12, 20))
	e.Update(settings.Patch{DailyOrderCap: ptr(200)})
	const n = maxLate + 1
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = e.Order().OrderID
		approve(t, e, checkout.Created{OrderID: ids[i]})
	}
	// order i promises 2026-10-01 + i days (all past), except the last one, deliberately the oldest.
	for i, id := range ids {
		e.Exec(`UPDATE orders SET est_ship_date = $2 WHERE id = $1`, id, orderflowtest.Date(2026, 10, 1).AddDate(0, 0, i))
	}
	e.Exec(`UPDATE orders SET est_ship_date = '2026-09-01' WHERE id = $1`, ids[n-1])

	d := dash(t, e)
	if d.LateCount != n {
		t.Errorf("[SHP-12] late count = %d, want %d (exact, not capped)", d.LateCount, n)
	}
	if len(d.Late) != maxLate {
		t.Fatalf("[SHP-12] listed = %d, want the %d oldest", len(d.Late), maxLate)
	}
	if d.Late[0].ID != ids[n-1] || d.Late[0].PromisedShipDate.Format("2006-01-02") != "2026-09-01" || d.Late[1].ID != ids[0] {
		t.Errorf("[SHP-12] not oldest first: %v %v", d.Late[0].PromisedShipDate, d.Late[1].PromisedShipDate)
	}
	for i := 1; i < len(d.Late); i++ {
		if d.Late[i].PromisedShipDate.Before(d.Late[i-1].PromisedShipDate) {
			t.Fatalf("[SHP-12] late list not sorted at %d", i)
		}
	}
	if last := d.Late[len(d.Late)-1].ID; last != ids[maxLate-2] {
		t.Errorf("[SHP-12] last listed = %s, want ids[%d]; the order with the newest promise (ids[%d]) is the one cut off", last, maxLate-2, maxLate-1)
	}
}

const maxLate = 50 // contract: late_shipping maxItems

func TestDashboardRoastedStock(t *testing.T) {
	e := orderflowtest.New(t)
	b := e.Roasted(e.Gayo, 2000, orderflowtest.Date(2026, 12, 20))
	e.Roasted(e.Gayo, 500, orderflowtest.Date(2026, 12, 21))
	var other uuid.UUID
	if err := e.Pool.QueryRow(e.Ctx, `INSERT INTO products (slug, name, type, series, is_active) VALUES ('brazil', 'Brazil', 'ESPRESSO', 'DAILY', false) RETURNING id`).Scan(&other); err != nil {
		t.Fatal(err)
	}
	sold := e.Roasted(other, 300, orderflowtest.Date(2026, 12, 20))
	if _, err := e.Inv.Adjust(e.Ctx, adminEmail, sold, -300, "rusak semua"); err != nil {
		t.Fatal(err)
	}
	_ = b

	find := func(d orderflow.Dashboard, id uuid.UUID) *orderflow.ProductStock {
		for i := range d.Stock {
			if d.Stock[i].ProductID == id {
				return &d.Stock[i]
			}
		}
		return nil
	}

	d := dash(t, e)
	g := find(d, e.Gayo)
	if g == nil || g.Name != "Gayo Honey" || g.OnHandG != 2500 || g.ReservedG != 0 || g.AvailableG != 2500 {
		t.Errorf("[ADM-03] gayo stock = %+v, want 2500/0/2500 summed over both batches", g)
	}
	if o := find(d, other); o == nil || o.Name != "Brazil" || o.OnHandG != 0 || o.ReservedG != 0 || o.AvailableG != 0 {
		t.Errorf("[ADM-03] a sold-out product must still be listed with zeros: %+v", o)
	}
	if len(d.Stock) != 2 || d.Stock[0].Name != "Brazil" || d.Stock[1].Name != "Gayo Honey" {
		t.Errorf("[ADM-03] stock list = %+v, want Brazil then Gayo Honey (by name)", d.Stock)
	}

	o := e.Order() // 2 x 100 g + 1 x 250 g = 450 g reserved
	d = dash(t, e)
	if g := find(d, e.Gayo); g.OnHandG != 2500 || g.ReservedG != 450 || g.AvailableG != 2050 {
		t.Errorf("[ADM-03] after reserve: %+v, want 2500/450/2050", g)
	}
	approve(t, e, o)
	d = dash(t, e)
	if g := find(d, e.Gayo); g.OnHandG != 2050 || g.ReservedG != 0 || g.AvailableG != 2050 {
		t.Errorf("[ADM-03] after sold: %+v, want 2050/0/2050", g)
	}
}

func TestDashboardTodayQuota(t *testing.T) {
	e := orderflowtest.NewStocked(t)
	e.Update(settings.Patch{DailyOrderCap: ptr(5)})
	e.Order()
	e.Order()

	q := dash(t, e).Quota
	if q.Cap != 5 || q.Used != 2 || q.Date.Format("2006-01-02") != "2026-12-22" {
		t.Errorf("[CAP-01] quota = %+v, want 2/5 on 2026-12-22", q)
	}

	e.Clk.Set(time.Date(2026, 12, 22, 17, 30, 0, 0, time.UTC)) // 00:30 on the 23rd in Jakarta, still the 22nd in UTC
	q = dash(t, e).Quota
	if q.Cap != 5 || q.Used != 0 || q.Date.Format("2006-01-02") != "2026-12-23" {
		t.Errorf("[CAP-02] next Jakarta day quota = %+v, want 0/5 on 2026-12-23", q)
	}
}
