package orderflow

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/orders"
)

// maxLateListed bounds the late-shipping list on the dashboard; the count stays exact.
const maxLateListed = 50

// LateOrder is a paid, unshipped order past its shipping promise (SHP-12).
type LateOrder struct {
	ID               uuid.UUID
	OrderNumber      string
	Status           orders.Status
	PaidAt           *time.Time
	PromisedShipDate time.Time // Jakarta date at UTC midnight
}

// ProductStock is the roasted stock of one product summed over its ROASTED batches (grams).
type ProductStock struct {
	ProductID                      uuid.UUID
	Name                           string
	OnHandG, ReservedG, AvailableG int
}

// Quota is today's daily order quota (CAP-01, CAP-02); Date is the Jakarta date at UTC midnight.
type Quota struct {
	Date      time.Time
	Used, Cap int
}

// Dashboard is the admin overview (ADM-03, SHP-12).
type Dashboard struct {
	AwaitingPayment, PaymentReview, ToProcess int
	LateCount                                 int
	Late                                      []LateOrder
	Stock                                     []ProductStock
	Quota                                     Quota
	ProductsWithoutPhoto                      int // active products with no photo
}

// Dashboard builds the admin overview from the current state. A product's stock is the sum over its ROASTED
// batches, sold-out products included; late means the promised ship day (Jakarta, est_ship_date) is over.
func (s *Service) Dashboard(ctx context.Context) (Dashboard, error) {
	today := dateOf(s.d.Clock.Now())
	day := pgtype.Date{Time: today, Valid: true}
	q := dbgen.New(s.d.Pool)
	var out Dashboard

	counts, err := q.DashboardStatusCounts(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard counts: %w", err)
	}
	for _, c := range counts {
		switch orders.Status(c.Status) {
		case orders.AwaitingPayment:
			out.AwaitingPayment = int(c.N)
		case orders.PaymentReview:
			out.PaymentReview = int(c.N)
		case orders.Paid:
			out.ToProcess = int(c.N)
		}
	}

	late, err := q.DashboardLateOrders(ctx, dbgen.DashboardLateOrdersParams{Today: day, Lim: maxLateListed})
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard late orders: %w", err)
	}
	out.Late = make([]LateOrder, len(late))
	for i, l := range late {
		out.Late[i] = LateOrder{ID: l.ID, OrderNumber: l.OrderNumber, Status: orders.Status(l.Status), PaidAt: timeOf(l.PaidAt), PromisedShipDate: l.EstShipDate.Time}
		out.LateCount = int(l.Total)
	}

	report, err := s.d.Inventory.Report(ctx, true)
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard stock: %w", err)
	}
	byProduct := map[uuid.UUID]*ProductStock{}
	for _, b := range report.Batches {
		ps, ok := byProduct[b.ProductID]
		if !ok {
			ps = &ProductStock{ProductID: b.ProductID, Name: b.ProductName}
			byProduct[b.ProductID] = ps
		}
		ps.OnHandG += b.OnHandG
		ps.ReservedG += b.ReservedG
		ps.AvailableG += b.AvailableG
	}
	out.Stock = make([]ProductStock, 0, len(byProduct))
	for _, ps := range byProduct {
		out.Stock = append(out.Stock, *ps)
	}
	slices.SortFunc(out.Stock, func(a, b ProductStock) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ProductID.String(), b.ProductID.String()))
	})

	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard settings: %w", err)
	}
	used, err := q.DailyCount(ctx, day)
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard quota: %w", err)
	}
	out.Quota = Quota{Date: today, Used: int(used), Cap: snap.DailyOrderCap}

	products, err := q.AdminProductSummary(ctx)
	if err != nil {
		return Dashboard{}, fmt.Errorf("orderflow: dashboard products: %w", err)
	}
	out.ProductsWithoutPhoto = int(products.WithoutPhoto)
	return out, nil
}
