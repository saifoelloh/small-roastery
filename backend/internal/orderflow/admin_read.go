package orderflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/orders"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	duplicateWindow = 30 * 24 * time.Hour // PAY-09
)

// AdminGet returns the full order with its timeline notes and amount-duplicate warning (PAY-09, ADM-04).
func (s *Service) AdminGet(ctx context.Context, id uuid.UUID) (AdminOrder, error) {
	return s.adminView(ctx, dbgen.New(s.d.Pool), id)
}

func (s *Service) adminView(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (AdminOrder, error) {
	o, err := q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: load order: %w", err)
	}
	items, err := q.ListOrderItems(ctx, id)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: load items: %w", err)
	}
	logs, err := q.ListOrderStatusLogs(ctx, id)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: load timeline: %w", err)
	}
	var ship struct {
		Courier string `json:"courier"`
		Service string `json:"service"`
		Class   string `json:"class"`
		CostIDR int64  `json:"cost_idr"`
		ETDText string `json:"etd_text"`
	}
	if err := json.Unmarshal(o.ShippingSnapshot, &ship); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: decode shipping snapshot of order %s: %w", id, err)
	}
	dups, err := s.duplicates(ctx, q, []uuid.UUID{id})
	if err != nil {
		return AdminOrder{}, err
	}

	a := AdminOrder{
		ID: o.ID, OrderNumber: o.OrderNumber, Status: orders.Status(o.Status), CustomerName: o.CustomerName, Phone: o.PhoneE164, Email: o.Email,
		Address: o.Address, PostalCode: o.PostalCode, DestinationAreaID: o.DestinationAreaID,
		DestLat: floatOf(o.DestLat), DestLng: floatOf(o.DestLng), Note: o.Note, TotalWeightG: int(o.TotalWeightG),
		SubtotalIDR: o.SubtotalIdr, DiscountIDR: o.DiscountIdr, ShippingCostIDR: o.ShippingCostIdr,
		UniqueCode: int(o.UniqueCode), TransferAmountIDR: o.TransferAmountIdr,
		Shipping:  ShippingView{Courier: ship.Courier, Service: ship.Service, Class: ship.Class, ETDText: ship.ETDText, CostIDR: ship.CostIDR},
		CreatedAt: o.CreatedAt, ExpiresAt: o.ExpiresAt, PaidAt: timeOf(o.PaidAt), EstShipDate: timeOf(pgtype.Timestamptz{Time: o.EstShipDate.Time, Valid: o.EstShipDate.Valid}),
		PaymentClaimedAt: timeOf(o.PaymentClaimedAt), ClaimCount: int(o.ClaimCount), ClaimSenderName: o.ClaimSenderName,
		ClaimedTransferAt: timeOf(o.ClaimedTransferAt), AmountDuplicates: dups[id], AllowedActions: allowedActions(orders.Status(o.Status)), EditActions: editActions(orders.Status(o.Status)),
	}
	if a.AmountDuplicates == nil {
		a.AmountDuplicates = []DuplicateRef{}
	}
	roasts, err := q.ListOrderItemRoastDates(ctx, id)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: load roast dates: %w", err)
	}
	dates := map[uuid.UUID][]time.Time{}
	for _, r := range roasts {
		dates[r.OrderItemID] = append(dates[r.OrderItemID], r.RoastDate.Time)
	}
	for _, it := range items {
		view := ViewItem{Name: it.NameSnapshot, WeightG: int(it.WeightGSnapshot), UnitPriceIDR: it.UnitPriceIdr, LineTotalIDR: it.LineTotalIdr, Quantity: int(it.Quantity)}
		a.Items = append(a.Items, AdminItem{ViewItem: view, RoastDates: dates[it.ID]})
	}
	for _, l := range logs {
		te := TimelineEntry{To: orders.Status(l.ToStatus), Actor: orders.Actor(l.Actor), CreatedAt: l.CreatedAt}
		if l.FromStatus != nil {
			f := orders.Status(*l.FromStatus)
			te.From = &f
		}
		a.Timeline = append(a.Timeline, AdminTimelineEntry{TimelineEntry: te, Note: l.Note})
	}
	if o.VoucherID.Valid {
		if v, err := q.GetVoucher(ctx, o.VoucherID.Bytes); err == nil {
			a.VoucherCode = &v.Code
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return AdminOrder{}, fmt.Errorf("orderflow: load voucher: %w", err)
		}
	}
	sh, err := q.GetShipment(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return AdminOrder{}, fmt.Errorf("orderflow: load shipment: %w", err)
	case sh.ShippedAt.Valid:
		a.Shipment = &ShipmentView{Courier: sh.Courier, Service: sh.Service, TrackingNumber: sh.TrackingNumber, ShippedAt: sh.ShippedAt.Time}
	}
	return a, nil
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func floatOf(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

func (s *Service) duplicates(ctx context.Context, q *dbgen.Queries, ids []uuid.UUID) (map[uuid.UUID][]DuplicateRef, error) {
	rows, err := q.ListAmountDuplicates(ctx, dbgen.ListAmountDuplicatesParams{Ids: ids, Since: s.d.Clock.Now().Add(-duplicateWindow)})
	if err != nil {
		return nil, fmt.Errorf("orderflow: list amount duplicates: %w", err)
	}
	out := map[uuid.UUID][]DuplicateRef{}
	for _, r := range rows {
		out[r.ForID] = append(out[r.ForID], DuplicateRef{ID: r.ID, OrderNumber: r.OrderNumber, Status: orders.Status(r.Status), CreatedAt: r.CreatedAt})
	}
	return out, nil
}

var nonDigits = regexp.MustCompile(`\D`)

// phoneChars are the separators people type inside a phone number.
var phoneChars = strings.NewReplacer(" ", "", "-", "", "+", "")

// likeEscaper makes the characters LIKE treats specially literal (the queries use ESCAPE '\').
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// AdminList is the order queue: PAYMENT_REVIEW first, then newest (PAY-07, ADM-09).
func (s *Service) AdminList(ctx context.Context, lq ListQuery) (ListResult, error) {
	page, size := lq.Page, lq.PageSize
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = defaultPageSize
	}
	if page < 1 || size < 1 || size > maxPageSize {
		return ListResult{}, fmt.Errorf("%w: page must be at least 1 and page_size between 1 and %d", ErrValidation, maxPageSize)
	}
	var status *string
	if lq.Status != nil {
		st := string(*lq.Status)
		status = &st
	}
	if err := checkText("q", lq.Q, false); err != nil {
		return ListResult{}, err
	}
	var text, phone *string
	if t := strings.TrimSpace(lq.Q); t != "" {
		esc := likeEscaper.Replace(t)
		text = &esc
		cleaned := phoneChars.Replace(t)
		if d := nonDigits.ReplaceAllString(cleaned, ""); len(d) >= 4 && d == cleaned {
			if strings.HasPrefix(d, "0") {
				d = "62" + d[1:]
			}
			phone = &d
		}
	}
	q := dbgen.New(s.d.Pool)
	total, err := q.AdminCountOrders(ctx, dbgen.AdminCountOrdersParams{Status: status, Amount: lq.Amount, Q: text, Phone: phone})
	if err != nil {
		return ListResult{}, fmt.Errorf("orderflow: count orders: %w", err)
	}
	rows, err := q.AdminListOrders(ctx, dbgen.AdminListOrdersParams{Status: status, Amount: lq.Amount, Q: text, Phone: phone, Lim: int32(size), Off: int32((page - 1) * size)})
	if err != nil {
		return ListResult{}, fmt.Errorf("orderflow: list orders: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	dups, err := s.duplicates(ctx, q, ids)
	if err != nil {
		return ListResult{}, err
	}
	res := ListResult{Total: int(total), Page: page, PageSize: size, Items: make([]Summary, len(rows))}
	for i, r := range rows {
		d := dups[r.ID]
		if d == nil {
			d = []DuplicateRef{}
		}
		res.Items[i] = Summary{
			ID: r.ID, OrderNumber: r.OrderNumber, Status: orders.Status(r.Status), CustomerName: r.CustomerName, TransferAmountIDR: r.TransferAmountIdr,
			ItemCount: int(r.ItemCount), CreatedAt: r.CreatedAt, ExpiresAt: r.ExpiresAt, PaymentClaimedAt: timeOf(r.PaymentClaimedAt), AmountDuplicates: d,
		}
	}
	return res, nil
}
