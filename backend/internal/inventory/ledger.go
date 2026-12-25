package inventory

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/catalog"
	"smallroastery/internal/dbgen"
)

const maxNeedG = 10_000_000

func orderUUID(id uuid.UUID) pgtype.UUID { return pgtype.UUID{Bytes: id, Valid: true} }

// Reserve holds grams for an order, oldest roast first, inside the caller's transaction (all or nothing).
// Product rows are locked in id order; the caller must not hold lot or order locks taken earlier in the global order.
func (s *Service) Reserve(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, needs []Need) ([]Allocation, error) {
	if orderID == uuid.Nil {
		return nil, invalid("order id is required")
	}
	if len(needs) == 0 {
		return nil, invalid("at least one product is required")
	}
	merged := map[uuid.UUID]int{}
	for _, n := range needs {
		if n.Grams < 1 || n.Grams > maxNeedG {
			return nil, invalid("grams must be between 1 and %d", maxNeedG)
		}
		merged[n.ProductID] += n.Grams
	}
	ids := make([]uuid.UUID, 0, len(merged))
	for id := range merged {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })

	q := s.q.WithTx(tx)
	locked, err := q.LockProducts(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("lock products: %w", err)
	}
	if len(locked) != len(ids) {
		return nil, fmt.Errorf("%w: unknown product", ErrNotFound)
	}
	held, err := q.OrderOutstanding(ctx, orderUUID(orderID))
	if err != nil {
		return nil, fmt.Errorf("order outstanding: %w", err)
	}
	for _, h := range held {
		if h.HeldG > 0 {
			return nil, fmt.Errorf("%w: %w: order %s", ErrConflict, ErrAlreadyHeld, orderID)
		}
	}
	cutoff, err := s.restCutoff(ctx)
	if err != nil {
		return nil, err
	}

	var allocs []Allocation
	var short []Shortage
	for _, pid := range ids {
		batches, err := q.SellableBatches(ctx, dbgen.SellableBatchesParams{ProductID: pid, Column2: pgtype.Date{Time: cutoff, Valid: true}})
		if err != nil {
			return nil, fmt.Errorf("sellable batches: %w", err)
		}
		left, total := merged[pid], 0
		for _, b := range batches {
			total += int(b.AvailableG)
			if left == 0 {
				continue
			}
			take := min(left, int(b.AvailableG))
			allocs = append(allocs, Allocation{ProductID: pid, BatchID: b.BatchID, Grams: take})
			left -= take
		}
		if left > 0 {
			short = append(short, Shortage{ProductID: pid, RequestedG: merged[pid], AvailableG: total})
		}
	}
	if len(short) > 0 {
		return nil, &InsufficientError{Shortages: short}
	}
	for _, a := range allocs {
		err := q.InsertLedger(ctx, dbgen.InsertLedgerParams{BatchID: a.BatchID, OrderID: orderUUID(orderID), Kind: "reserve", AvailableDeltaG: -int32(a.Grams)})
		if err != nil {
			return nil, fmt.Errorf("ledger reserve: %w", mapErr(err))
		}
	}
	return allocs, nil
}

// Release returns every gram an order still holds to available. Calling it again, or after Sold, changes nothing.
func (s *Service) Release(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	return s.settle(ctx, tx, orderID, "release")
}

// Sold turns the grams an order still holds into a sale (on_hand drops, available stays). Idempotent like Release.
func (s *Service) Sold(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	return s.settle(ctx, tx, orderID, "sold")
}

func (s *Service) settle(ctx context.Context, tx pgx.Tx, orderID uuid.UUID, kind string) error {
	q := s.q.WithTx(tx)
	seen, err := q.OrderOutstanding(ctx, orderUUID(orderID))
	if err != nil {
		return fmt.Errorf("order outstanding: %w", err)
	}
	if len(seen) == 0 {
		return nil
	}
	// Lock the products first so concurrent settles of one order serialise, then read what is still held.
	ids := make([]uuid.UUID, 0, len(seen))
	for _, r := range seen {
		if !slices.Contains(ids, r.ProductID) {
			ids = append(ids, r.ProductID)
		}
	}
	if _, err := q.LockProducts(ctx, ids); err != nil {
		return fmt.Errorf("lock products: %w", err)
	}
	held, err := q.OrderOutstanding(ctx, orderUUID(orderID))
	if err != nil {
		return fmt.Errorf("order outstanding: %w", err)
	}
	slices.SortFunc(held, func(a, b dbgen.OrderOutstandingRow) int { return cmp.Compare(a.BatchID.String(), b.BatchID.String()) })
	for _, h := range held {
		if h.HeldG <= 0 {
			continue
		}
		p := dbgen.InsertLedgerParams{BatchID: h.BatchID, OrderID: orderUUID(orderID), Kind: kind}
		if kind == "release" {
			p.AvailableDeltaG = h.HeldG
		} else {
			p.OnHandDeltaG = -h.HeldG
		}
		if err := q.InsertLedger(ctx, p); err != nil {
			return fmt.Errorf("ledger %s: %w", kind, mapErr(err))
		}
	}
	return nil
}

// For reports whether a product has sellable roasted stock, how much, and the roast date of the batch that would ship.
func (s *Service) For(ctx context.Context, productID uuid.UUID) (catalog.Stock, error) {
	m, err := s.ForProducts(ctx, []uuid.UUID{productID})
	return m[productID], err
}

// ForProducts is For for many products in one query. Products without sellable stock are absent from the result.
func (s *Service) ForProducts(ctx context.Context, productIDs []uuid.UUID) (map[uuid.UUID]catalog.Stock, error) {
	out := make(map[uuid.UUID]catalog.Stock, len(productIDs))
	if len(productIDs) == 0 {
		return out, nil
	}
	cutoff, err := s.restCutoff(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.SellableGramsByProducts(ctx, dbgen.SellableGramsByProductsParams{ProductIds: productIDs, Cutoff: pgtype.Date{Time: cutoff, Valid: true}})
	if err != nil {
		return nil, fmt.Errorf("sellable grams: %w", err)
	}
	for _, r := range rows {
		d := r.RoastDate.Time
		out[r.ProductID] = catalog.Stock{Sellable: true, SellableG: int(r.AvailableG), RoastDate: &d}
	}
	return out, nil
}

// Report lists green remaining per lot and roasted stock per ROASTED batch (INV-13).
func (s *Service) Report(ctx context.Context, includeEmpty bool) (Report, error) {
	lots, err := s.q.ReportLots(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("report lots: %w", err)
	}
	batches, err := s.q.ReportBatches(ctx, includeEmpty)
	if err != nil {
		return Report{}, fmt.Errorf("report batches: %w", err)
	}
	r := Report{Lots: make([]LotLine, len(lots)), Batches: make([]BatchLine, len(batches))}
	for i, l := range lots {
		r.Lots[i] = LotLine{LotID: l.LotID, Supplier: l.Supplier, ReceivedAt: l.ReceivedAt.Time, WeightG: int(l.WeightG), CommittedG: int(l.CommittedG), RemainingG: int(l.WeightG - l.CommittedG)}
	}
	for i, b := range batches {
		r.Batches[i] = BatchLine{
			BatchID: b.BatchID, ProductID: b.ProductID, ProductName: b.ProductName, RoastDate: b.RoastDate.Time,
			GreenG: int(b.GreenG), RoastedG: int(*b.RoastedG), OnHandG: int(b.OnHandG), ReservedG: int(b.OnHandG - b.AvailableG),
			AvailableG: int(b.AvailableG), ShrinkPctActual: pct(b.ShrinkPctActual),
			CostIDR: BatchCost(int(b.GreenG), b.PricePerKgIdr),
		}
		r.Batches[i].CostPerKgRoastedIDR, _ = CostPerKgRoasted(int(b.GreenG), b.PricePerKgIdr, int(*b.RoastedG))
	}
	return r, nil
}
