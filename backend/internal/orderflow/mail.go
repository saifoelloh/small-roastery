package orderflow

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/notify"
)

// emailData loads the order as the notify templates need it (read on the transaction that changed it, so the
// mail matches what was committed).
func (s *Service) emailData(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (notify.OrderEmailData, error) {
	o, err := q.GetOrder(ctx, id)
	if err != nil {
		return notify.OrderEmailData{}, fmt.Errorf("load order for email: %w", err)
	}
	items, err := q.ListOrderItems(ctx, id)
	if err != nil {
		return notify.OrderEmailData{}, fmt.Errorf("load items for email: %w", err)
	}
	roasts, err := q.ListOrderItemRoastDates(ctx, id)
	if err != nil {
		return notify.OrderEmailData{}, fmt.Errorf("load roast dates for email: %w", err)
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return notify.OrderEmailData{}, fmt.Errorf("load settings for email: %w", err)
	}
	dates := map[uuid.UUID][]*time.Time{}
	for _, r := range roasts {
		var d *time.Time
		if r.RoastDate.Valid {
			d = &r.RoastDate.Time
		}
		dates[r.OrderItemID] = append(dates[r.OrderItemID], d)
	}
	d := notify.OrderEmailData{
		OrderNumber: o.OrderNumber, CustomerName: o.CustomerName, Email: o.Email, Lang: emailLang,
		Subtotal: o.SubtotalIdr, Discount: o.DiscountIdr, Shipping: o.ShippingCostIdr, UniqueCode: int64(o.UniqueCode),
		TransferAmount: o.TransferAmountIdr, ExpiresAt: o.ExpiresAt, ShipAddress: o.Address, PirtNumber: snap.PirtNumber,
	}
	for _, it := range items {
		d.Items = append(d.Items, notify.ItemLine{
			Name: it.NameSnapshot, Qty: int(it.Quantity), WeightG: int(it.WeightGSnapshot), UnitPrice: it.UnitPriceIdr, LineTotal: it.LineTotalIdr,
			RoastDate: notify.EarliestRoastDate(dates[it.ID]),
		})
	}
	if base := strings.TrimRight(s.d.PublicBaseURL, "/"); base != "" {
		d.TrackingURL = base + "/" + emailLang + "/order/" + o.TrackingToken
	}
	return d, nil
}
