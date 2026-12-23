package orderflow

import (
	"context"
	"fmt"
	"strings"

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
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return notify.OrderEmailData{}, fmt.Errorf("load settings for email: %w", err)
	}
	d := notify.OrderEmailData{
		OrderNumber: o.OrderNumber, CustomerName: o.CustomerName, Email: o.Email, Lang: emailLang,
		Subtotal: o.SubtotalIdr, Discount: o.DiscountIdr, Shipping: o.ShippingCostIdr, UniqueCode: int64(o.UniqueCode),
		TransferAmount: o.TransferAmountIdr, ExpiresAt: o.ExpiresAt, ShipAddress: o.Address, PirtNumber: snap.PirtNumber,
	}
	for _, it := range items {
		d.Items = append(d.Items, notify.ItemLine{
			Name: it.NameSnapshot, Qty: int(it.Quantity), WeightG: int(it.WeightGSnapshot), UnitPrice: it.UnitPriceIdr, LineTotal: it.LineTotalIdr,
		})
	}
	if base := strings.TrimRight(s.d.PublicBaseURL, "/"); base != "" {
		d.TrackingURL = base + "/" + emailLang + "/order/" + o.TrackingToken
	}
	return d, nil
}
