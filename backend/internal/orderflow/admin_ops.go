package orderflow

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/audit"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/discount"
	"smallroastery/internal/inventory"
	"smallroastery/internal/notify"
	"smallroastery/internal/orders"
	"smallroastery/internal/shipping"
	"smallroastery/internal/textutil"
)

const (
	maxCourierLen  = 60
	maxTrackingLen = 100
	minAddressLen  = 10
	maxAddressLen  = 500
	completeBatch  = 200
)

// opSpec is one admin status change: lock the order, compare-and-set the status, run the side effects of the
// operation in the same transaction, write the audit row, then notify after commit.
type opSpec struct {
	actor  string
	id     uuid.UUID
	action Action
	froms  []orders.Status
	to     orders.Status
	note   string
	// noteRequired is checked before the order is read, so a missing note is a request error whatever the status.
	noteRequired bool
	// effects runs after the status changed; the map is merged into the audit "after".
	effects func(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, o dbgen.Order) (map[string]any, error)
	// mail builds the post-commit notification from the order data; nil sends nothing.
	mail func(d notify.OrderEmailData) func(ctx context.Context) error
}

func (s *Service) op(ctx context.Context, sp opSpec) (AdminOrder, error) {
	if sp.noteRequired && strings.TrimSpace(sp.note) == "" {
		return AdminOrder{}, fmt.Errorf("%w: a note is required for %s", ErrValidation, sp.action)
	}
	if err := checkText("note", sp.note, true); err != nil {
		return AdminOrder{}, err
	}
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	o, err := q.AdminLockOrder(ctx, sp.id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	from := orders.Status(o.Status)
	if !slices.Contains(sp.froms, from) {
		return AdminOrder{}, fmt.Errorf("%w: %s from %s", ErrInvalidTransition, sp.action, from)
	}
	if err := s.transition(ctx, tx, sp.id, from, sp.to, sp.note); err != nil {
		return AdminOrder{}, err
	}
	after := map[string]any{"status": string(sp.to)}
	if note := strings.TrimSpace(sp.note); note != "" {
		after["note"] = note
	}
	if sp.effects != nil {
		extra, err := sp.effects(ctx, tx, q, o)
		if err != nil {
			return AdminOrder{}, err
		}
		for k, v := range extra {
			after[k] = v
		}
	}
	if err := audit.Record(ctx, tx, sp.actor, "order."+string(sp.action), "order", sp.id.String(), map[string]any{"status": string(from)}, after); err != nil {
		return AdminOrder{}, err
	}
	var send func(context.Context) error
	var number string
	if sp.mail != nil {
		d, err := s.emailData(ctx, q, sp.id)
		if err != nil {
			return AdminOrder{}, err
		}
		number, send = d.OrderNumber, sp.mail(d)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: commit %s: %w", sp.action, err)
	}
	if send != nil {
		s.afterCommit(ctx, string(sp.action), number, send)
	}
	return s.AdminGet(ctx, sp.id)
}

// checkText refuses control characters; Postgres rejects a NUL byte, which would surface as a server error.
func checkText(field, s string, multiline bool) error {
	if !textutil.Clean(s, multiline) {
		return fmt.Errorf("%w: %s has characters that are not allowed", ErrValidation, field)
	}
	return nil
}

// transition runs orders.Transition as the admin and maps its errors to this package's.
func (s *Service) transition(ctx context.Context, tx pgx.Tx, id uuid.UUID, from, to orders.Status, note string) error {
	_, err := s.d.Orders.Transition(ctx, tx, orders.TransitionInput{OrderID: id, From: from, To: to, Actor: orders.Admin, Note: note})
	switch {
	case err == nil:
		return nil
	case errors.Is(err, orders.ErrNoteRequired), errors.Is(err, orders.ErrNoteTooLong):
		return fmt.Errorf("%w: %w", ErrValidation, err)
	case errors.Is(err, orders.ErrStale), errors.Is(err, orders.ErrInvalidTransition):
		return fmt.Errorf("%w: %w", ErrInvalidTransition, err)
	case errors.Is(err, orders.ErrNotFound):
		return ErrNotFound
	}
	return fmt.Errorf("orderflow: transition: %w", err)
}

// dateOf is the Jakarta calendar day of t as a UTC-midnight date, the shape the date columns use.
func dateOf(t time.Time) time.Time {
	l := t.In(shipping.Jakarta())
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *Service) estShipDate(ctx context.Context, o dbgen.Order, paidAt time.Time) (pgtype.Date, error) {
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return pgtype.Date{}, fmt.Errorf("orderflow: load settings: %w", err)
	}
	promise, err := snap.Promise()
	if err != nil {
		return pgtype.Date{}, fmt.Errorf("orderflow: stored shipping promise: %w", err)
	}
	return pgtype.Date{Time: dateOf(shipping.EstShipDate(paidAt, shipping.Class(o.CourierClass), promise)), Valid: true}, nil
}

func paymentMail(s *Service) func(d notify.OrderEmailData) func(context.Context) error {
	return func(d notify.OrderEmailData) func(context.Context) error {
		return func(ctx context.Context) error { return s.d.Notifier.SendPaymentReceived(ctx, d) }
	}
}

// Approve marks the order paid from AWAITING_PAYMENT or PAYMENT_REVIEW: the reservation becomes sold and the
// shipping date is recomputed from the payment time (PAY-08, SHP-16).
func (s *Service) Approve(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{
		actor: actor, id: id, action: ActionApprove, froms: []orders.Status{orders.AwaitingPayment, orders.PaymentReview}, to: orders.Paid, note: note,
		effects: func(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, o dbgen.Order) (map[string]any, error) {
			if err := s.d.Inventory.Sold(ctx, tx, o.ID); err != nil {
				return nil, fmt.Errorf("orderflow: mark stock sold: %w", err)
			}
			est, err := s.estShipDate(ctx, o, s.d.Clock.Now())
			if err != nil {
				return nil, err
			}
			if err := q.SetEstShipDate(ctx, dbgen.SetEstShipDateParams{ID: o.ID, Est: est}); err != nil {
				return nil, fmt.Errorf("orderflow: set est ship date: %w", err)
			}
			return map[string]any{"est_ship_date": est.Time.Format("2006-01-02")}, nil
		},
		mail: paymentMail(s),
	})
}

// ReturnToPending sends a claimed order back to AWAITING_PAYMENT; the note is required and shown to the buyer (PAY-18).
func (s *Service) ReturnToPending(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{actor: actor, id: id, action: ActionReturnToPending, froms: []orders.Status{orders.PaymentReview}, to: orders.AwaitingPayment, note: note, noteRequired: true})
}

func (s *Service) Process(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{actor: actor, id: id, action: ActionProcess, froms: []orders.Status{orders.Paid}, to: orders.Processing, note: note})
}

func (s *Service) Complete(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{actor: actor, id: id, action: ActionComplete, froms: []orders.Status{orders.Shipped}, to: orders.Completed, note: note})
}

// RefundRequired is reachable only from EXPIRED; stock is not touched (PAY-10).
func (s *Service) RefundRequired(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{actor: actor, id: id, action: ActionRefundRequired, froms: []orders.Status{orders.Expired}, to: orders.RefundRequired, note: note})
}

// Refunded records the manual refund; the note is required (PAY-11).
func (s *Service) Refunded(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	return s.op(ctx, opSpec{actor: actor, id: id, action: ActionRefunded, froms: []orders.Status{orders.RefundRequired}, to: orders.Refunded, note: note, noteRequired: true})
}

// Recover turns an EXPIRED order into PAID when the stock is still there (PAY-10, CAP-06, DSC-08). Lock order:
// daily counter (taken by the slot upsert), order row, product rows. A failure rolls everything back, so a refused
// recover leaves no slot, ledger row or voucher use behind.
func (s *Service) Recover(ctx context.Context, actor string, id uuid.UUID, note string) (AdminOrder, error) {
	if err := checkText("note", note, true); err != nil {
		return AdminOrder{}, err
	}
	now := s.d.Clock.Now()
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)

	cur, err := q.GetOrderStatus(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: read status: %w", err)
	}
	if orders.Status(cur.Status) != orders.Expired {
		return AdminOrder{}, fmt.Errorf("%w: recover from %s", ErrInvalidTransition, cur.Status)
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: load settings: %w", err)
	}
	today := dateOf(now)
	count, err := q.OverrideDailySlot(ctx, pgtype.Date{Time: today, Valid: true})
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: take recover slot: %w", err)
	}
	o, err := q.AdminLockOrder(ctx, id)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	if orders.Status(o.Status) != orders.Expired {
		return AdminOrder{}, fmt.Errorf("%w: recover from %s", ErrInvalidTransition, o.Status)
	}

	if err := s.reserveAgain(ctx, tx, q, o.ID); err != nil {
		return AdminOrder{}, err
	}
	if err := s.d.Inventory.Sold(ctx, tx, o.ID); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: mark stock sold: %w", err)
	}
	if err := s.transition(ctx, tx, o.ID, orders.Expired, orders.Paid, note); err != nil {
		return AdminOrder{}, err
	}
	after := map[string]any{"status": string(orders.Paid), "cap_date": today.Format("2006-01-02"), "cap_override": int(count) > snap.DailyOrderCap}
	if n := strings.TrimSpace(note); n != "" {
		after["note"] = n
	}
	if o.VoucherID.Valid {
		v, err := q.GetVoucher(ctx, o.VoucherID.Bytes)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			after["voucher_retaken"] = false
		case err != nil:
			return AdminOrder{}, fmt.Errorf("orderflow: load voucher: %w", err)
		default:
			res, err := s.d.Discount.Retake(ctx, tx, discount.Input{Code: v.Code, Subtotal: o.SubtotalIdr, ShippingCost: o.ShippingCostIdr, Email: o.Email, Phone: o.PhoneE164, Now: now}, o.ID)
			if err != nil {
				return AdminOrder{}, fmt.Errorf("orderflow: retake voucher: %w", err)
			}
			after["voucher_retaken"] = res.Valid
			after["voucher_quota_extended"] = res.QuotaExtended
		}
	}
	est, err := s.estShipDate(ctx, o, now)
	if err != nil {
		return AdminOrder{}, err
	}
	if err := q.MoveOrderSlot(ctx, dbgen.MoveOrderSlotParams{ID: o.ID, CapDate: pgtype.Date{Time: today, Valid: true}, Est: est}); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: move order slot: %w", err)
	}
	after["est_ship_date"] = est.Time.Format("2006-01-02")
	if err := audit.Record(ctx, tx, actor, "order.recover", "order", id.String(),
		map[string]any{"status": string(orders.Expired), "cap_date": o.CapDate.Time.Format("2006-01-02")}, after); err != nil {
		return AdminOrder{}, err
	}
	d, err := s.emailData(ctx, q, o.ID)
	if err != nil {
		return AdminOrder{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: commit recover: %w", err)
	}
	s.afterCommit(ctx, "recover", d.OrderNumber, func(ctx context.Context) error { return s.d.Notifier.SendPaymentReceived(ctx, d) })
	return s.AdminGet(ctx, id)
}

// reserveAgain holds the order's grams once more and replaces the stored allocations with the new FIFO split.
func (s *Service) reserveAgain(ctx context.Context, tx pgx.Tx, q *dbgen.Queries, orderID uuid.UUID) error {
	items, err := q.ListOrderItemsForStock(ctx, orderID)
	if err != nil {
		return fmt.Errorf("orderflow: load items: %w", err)
	}
	grams := map[uuid.UUID]int{}
	var products []uuid.UUID
	for _, it := range items {
		if _, seen := grams[it.ProductID]; !seen {
			products = append(products, it.ProductID)
		}
		grams[it.ProductID] += int(it.WeightGSnapshot) * int(it.Quantity)
	}
	needs := make([]inventory.Need, len(products))
	for i, p := range products {
		needs[i] = inventory.Need{ProductID: p, Grams: grams[p]}
	}
	allocs, err := s.d.Inventory.Reserve(ctx, tx, orderID, needs)
	var short *inventory.InsufficientError
	if errors.As(err, &short) {
		return fmt.Errorf("%w: %w", ErrOutOfStock, err)
	}
	if err != nil {
		return fmt.Errorf("orderflow: reserve stock again: %w", err)
	}
	type slice struct {
		batch uuid.UUID
		grams int
	}
	queue := map[uuid.UUID][]slice{}
	for _, a := range allocs {
		queue[a.ProductID] = append(queue[a.ProductID], slice{a.BatchID, a.Grams})
	}
	if err := q.DeleteOrderAllocations(ctx, orderID); err != nil {
		return fmt.Errorf("orderflow: clear allocations: %w", err)
	}
	for _, it := range items {
		need := int(it.WeightGSnapshot) * int(it.Quantity)
		fifo := queue[it.ProductID]
		for need > 0 {
			if len(fifo) == 0 {
				return errors.New("orderflow: allocation is shorter than the reservation")
			}
			take := min(need, fifo[0].grams)
			if err := q.InsertOrderAllocation(ctx, dbgen.InsertOrderAllocationParams{OrderItemID: it.ID, BatchID: fifo[0].batch, Grams: int32(take)}); err != nil {
				return fmt.Errorf("orderflow: insert allocation: %w", err)
			}
			need -= take
			if fifo[0].grams -= take; fifo[0].grams == 0 {
				fifo = fifo[1:]
			}
		}
		queue[it.ProductID] = fifo
	}
	return nil
}

// UpdateShipment records the courier and tracking number: from PROCESSING it ships the order, on SHIPPED or
// COMPLETED it only corrects the shipment (SHP-08, SHP-15).
func (s *Service) UpdateShipment(ctx context.Context, actor string, id uuid.UUID, in ShipmentInput) (AdminOrder, error) {
	// The tracking number is pasted into courier sites, which refuse the spaces it is often printed with.
	in = ShipmentInput{Courier: strings.TrimSpace(in.Courier), Service: strings.TrimSpace(in.Service), TrackingNumber: strings.Join(strings.Fields(in.TrackingNumber), "")}
	switch {
	case in.Courier == "" || in.Service == "" || in.TrackingNumber == "":
		return AdminOrder{}, fmt.Errorf("%w: courier, service and tracking number are required", ErrValidation)
	case utf8.RuneCountInString(in.Courier) > maxCourierLen || utf8.RuneCountInString(in.Service) > maxCourierLen:
		return AdminOrder{}, fmt.Errorf("%w: courier and service are at most %d characters", ErrValidation, maxCourierLen)
	case utf8.RuneCountInString(in.TrackingNumber) > maxTrackingLen:
		return AdminOrder{}, fmt.Errorf("%w: tracking number is at most %d characters", ErrValidation, maxTrackingLen)
	}
	if err := checkText("shipment", in.Courier+in.Service+in.TrackingNumber, false); err != nil {
		return AdminOrder{}, err
	}
	now := s.d.Clock.Now()
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	o, err := q.AdminLockOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	status := orders.Status(o.Status)
	action := Action("shipment_edit")
	switch {
	case status == orders.Processing:
		action = ActionShip
		if err := s.transition(ctx, tx, id, orders.Processing, orders.Shipped, ""); err != nil {
			return AdminOrder{}, err
		}
	case canCorrectShipment(status):
	default:
		return AdminOrder{}, fmt.Errorf("%w: shipment from %s", ErrInvalidTransition, status)
	}
	if err := q.UpsertShipment(ctx, dbgen.UpsertShipmentParams{OrderID: id, Courier: in.Courier, Service: in.Service, TrackingNumber: in.TrackingNumber, ShippedAt: now}); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: save shipment: %w", err)
	}
	if err := audit.Record(ctx, tx, actor, "order."+string(action), "order", id.String(), map[string]any{"status": string(status)},
		map[string]any{"status": string(orders.Shipped), "courier": in.Courier, "service": in.Service, "tracking_number": in.TrackingNumber}); err != nil {
		return AdminOrder{}, err
	}
	var mail *notify.OrderEmailData
	if action == ActionShip {
		d, err := s.emailData(ctx, q, id)
		if err != nil {
			return AdminOrder{}, err
		}
		d.Courier, d.TrackingNo = in.Courier, in.TrackingNumber
		mail = &d
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: commit shipment: %w", err)
	}
	if mail != nil {
		s.afterCommit(ctx, "shipped", mail.OrderNumber, func(ctx context.Context) error { return s.d.Notifier.SendShipped(ctx, *mail) })
	}
	return s.AdminGet(ctx, id)
}

// UpdateAddress edits the address text before the order ships; the area, postal code and coordinates stay (ORD-12).
func (s *Service) UpdateAddress(ctx context.Context, actor string, id uuid.UUID, text string) (AdminOrder, error) {
	text = strings.TrimSpace(text)
	if n := utf8.RuneCountInString(text); n < minAddressLen || n > maxAddressLen {
		return AdminOrder{}, fmt.Errorf("%w: address must be %d to %d characters", ErrValidation, minAddressLen, maxAddressLen)
	}
	if err := checkText("address", text, true); err != nil {
		return AdminOrder{}, err
	}
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	o, err := q.AdminLockOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return AdminOrder{}, ErrNotFound
	}
	if err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	if !canEditAddress(orders.Status(o.Status)) {
		return AdminOrder{}, fmt.Errorf("%w: order is %s", ErrAddressLocked, o.Status)
	}
	if err := q.SetOrderAddress(ctx, dbgen.SetOrderAddressParams{ID: id, Address: text}); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: save address: %w", err)
	}
	if err := audit.Record(ctx, tx, actor, "order.address", "order", id.String(), map[string]any{"address": o.Address}, map[string]any{"address": text}); err != nil {
		return AdminOrder{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminOrder{}, fmt.Errorf("orderflow: commit address: %w", err)
	}
	return s.AdminGet(ctx, id)
}

// CompleteDue completes SHIPPED orders completed_after_days after shipping (ORD-07).
func (s *Service) CompleteDue(ctx context.Context) (int, error) {
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("orderflow: load settings: %w", err)
	}
	cutoff := s.d.Clock.Now().Add(-time.Duration(snap.CompletedAfterDays) * 24 * time.Hour)
	ids, err := dbgen.New(s.d.Pool).ListShippedDue(ctx, dbgen.ListShippedDueParams{Cutoff: cutoff, Lim: completeBatch})
	if err != nil {
		return 0, fmt.Errorf("orderflow: list shipped orders: %w", err)
	}
	var errs []error
	done := 0
	for _, id := range ids {
		ok, err := s.completeOne(ctx, id)
		if err != nil {
			errs = append(errs, fmt.Errorf("complete order %s: %w", id, err))
			continue
		}
		if ok {
			done++
		}
	}
	return done, errors.Join(errs...)
}

func (s *Service) completeOne(ctx context.Context, id uuid.UUID) (bool, error) {
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	o, err := dbgen.New(tx).AdminLockOrder(ctx, id)
	if err != nil {
		return false, fmt.Errorf("lock order: %w", err)
	}
	if orders.Status(o.Status) != orders.Shipped {
		return false, nil
	}
	if _, err := s.d.Orders.Transition(ctx, tx, orders.TransitionInput{OrderID: id, From: orders.Shipped, To: orders.Completed, Actor: orders.System}); err != nil {
		if errors.Is(err, orders.ErrStale) {
			return false, nil
		}
		return false, fmt.Errorf("transition: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	return true, nil
}
