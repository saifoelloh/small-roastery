package inventory

import (
	"context"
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
)

func batchFrom(r dbgen.GetBatchRow) Batch {
	b := Batch{
		ID: r.ID, LotID: r.GreenLotID, ProductID: r.ProductID, ProductName: r.ProductName, Status: r.Status,
		GreenG: int(r.GreenG), ExpectedRoastedG: int(r.ExpectedRoastedG), ShrinkPctActual: pct(r.ShrinkPctActual),
		RoastDate: fromDatePtr(r.RoastDate), Profile: r.Profile, PlannedFor: fromDate(r.PlannedFor), CreatedAt: r.CreatedAt,
	}
	b.CostIDR = BatchCost(b.GreenG, r.PricePerKgIdr)
	if r.RoastedG != nil {
		g := int(*r.RoastedG)
		b.RoastedG = &g
		if c, ok := CostPerKgRoasted(b.GreenG, r.PricePerKgIdr, g); ok {
			b.CostPerKgRoastedIDR = &c
		}
	}
	return b
}

func (s *Service) PlanBatch(ctx context.Context, actor string, p BatchPlan) (Batch, error) {
	p.Profile = oneLine(p.Profile)
	switch {
	case p.GreenG < 1 || p.GreenG > maxBatchG:
		return Batch{}, invalid("green_g must be between 1 and %d", maxBatchG)
	case !cleanText(p.Profile, false) || utf8.RuneCountInString(p.Profile) > maxProfile:
		return Batch{}, invalid("profile must be at most %d characters without control characters", maxProfile)
	case p.PlannedFor.Year() < 2000 || p.PlannedFor.Year() > 2100:
		return Batch{}, invalid("planned_for is out of range")
	}
	var out Batch
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		typ, err := q.GetProductType(ctx, p.ProductID)
		if err != nil {
			return mapErr(err)
		}
		bp, err := s.shrinkBP(ctx, typ)
		if err != nil {
			return err
		}
		// The lot row lock serialises concurrent plans of one lot (INV-15).
		lot, err := q.LockLot(ctx, p.LotID)
		if err != nil {
			return mapErr(err)
		}
		committed, err := q.LotCommitted(ctx, p.LotID)
		if err != nil {
			return fmt.Errorf("lot committed: %w", err)
		}
		if int(committed)+p.GreenG > int(lot.WeightG) {
			return fmt.Errorf("%w: %w: %d g committed + %d g > lot weight %d g", ErrConflict, ErrLotExceeded, committed, p.GreenG, lot.WeightG)
		}
		id, err := q.InsertBatch(ctx, dbgen.InsertBatchParams{
			GreenLotID: p.LotID, ProductID: p.ProductID, GreenG: int32(p.GreenG),
			ExpectedRoastedG: int32(p.GreenG * (10000 - bp) / 10000), Profile: p.Profile, PlannedFor: toDate(p.PlannedFor),
		})
		if err != nil {
			return mapErr(err)
		}
		out, err = loadBatch(ctx, q, id)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, actor, "inventory.batch.plan", "roast_batch", id.String(), nil, out)
	})
	return out, err
}

func loadBatch(ctx context.Context, q *dbgen.Queries, id uuid.UUID) (Batch, error) {
	r, err := q.GetBatch(ctx, id)
	if err != nil {
		return Batch{}, mapErr(err)
	}
	return batchFrom(r), nil
}

// CompleteBatch marks a PLANNED batch ROASTED and books its roasted grams into the ledger in one transaction (INV-05).
// Locks follow the global order: product, then lot, then the batch row.
func (s *Service) CompleteBatch(ctx context.Context, actor string, id uuid.UUID, roastedG int, roastDate time.Time) (Batch, error) {
	switch {
	case roastedG < 1 || roastedG > maxBatchG:
		return Batch{}, invalid("roasted_g must be between 1 and %d", maxBatchG)
	case roastDate.Year() < 2000 || roastDate.Year() > 2100:
		return Batch{}, invalid("roast_date is out of range")
	}
	var out Batch
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		pre, err := q.GetBatch(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		if _, err := q.LockProducts(ctx, []uuid.UUID{pre.ProductID}); err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		if _, err := q.LockLot(ctx, pre.GreenLotID); err != nil {
			return mapErr(err)
		}
		locked, err := q.LockBatch(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		if locked.Status != StatusPlanned {
			return fmt.Errorf("%w: batch is %s, only PLANNED batches can be completed", ErrConflict, locked.Status)
		}
		if roastedG > int(locked.GreenG) {
			return invalid("roasted_g %d is above the batch green_g %d", roastedG, locked.GreenG)
		}
		g := int32(roastedG)
		n, err := q.MarkBatchRoasted(ctx, dbgen.MarkBatchRoastedParams{ID: id, RoastedG: &g, RoastDate: toDate(roastDate)})
		if err != nil {
			return mapErr(err)
		}
		if n != 1 {
			return fmt.Errorf("%w: batch is no longer PLANNED", ErrConflict)
		}
		if err := q.InsertLedger(ctx, dbgen.InsertLedgerParams{BatchID: id, Kind: "roast_in", AvailableDeltaG: g, OnHandDeltaG: g}); err != nil {
			return fmt.Errorf("ledger roast_in: %w", mapErr(err))
		}
		out, err = loadBatch(ctx, q, id)
		if err != nil {
			return err
		}
		return audit.Record(ctx, tx, actor, "inventory.batch.complete", "roast_batch", id.String(), batchFrom(pre), out)
	})
	return out, err
}

func (s *Service) CancelBatch(ctx context.Context, actor string, id uuid.UUID) (Batch, error) {
	var out Batch
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		locked, err := q.LockBatch(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		if locked.Status != StatusPlanned {
			return fmt.Errorf("%w: batch is %s, only PLANNED batches can be cancelled", ErrConflict, locked.Status)
		}
		if n, err := q.MarkBatchCancelled(ctx, id); err != nil {
			return mapErr(err)
		} else if n != 1 {
			return fmt.Errorf("%w: batch is no longer PLANNED", ErrConflict)
		}
		if out, err = loadBatch(ctx, q, id); err != nil {
			return err
		}
		return audit.Record(ctx, tx, actor, "inventory.batch.cancel", "roast_batch", id.String(), map[string]string{"status": StatusPlanned}, out)
	})
	return out, err
}

func (s *Service) ListBatches(ctx context.Context, f BatchFilter) (BatchPage, error) {
	page, size, err := pageArgs(f.Page, f.PageSize)
	if err != nil {
		return BatchPage{}, err
	}
	var status *string
	if f.Status != "" {
		if !slices.Contains([]string{StatusPlanned, StatusRoasted, StatusCancelled}, f.Status) {
			return BatchPage{}, invalid("unknown status %q", f.Status)
		}
		status = &f.Status
	}
	uid := func(u *uuid.UUID) pgtype.UUID {
		if u == nil {
			return pgtype.UUID{}
		}
		return pgtype.UUID{Bytes: *u, Valid: true}
	}
	rows, err := s.q.ListBatches(ctx, dbgen.ListBatchesParams{Status: status, LotID: uid(f.LotID), ProductID: uid(f.ProductID), Lim: int32(size), Off: int32((page - 1) * size)})
	if err != nil {
		return BatchPage{}, fmt.Errorf("list batches: %w", err)
	}
	total, err := s.q.CountBatches(ctx, dbgen.CountBatchesParams{Status: status, LotID: uid(f.LotID), ProductID: uid(f.ProductID)})
	if err != nil {
		return BatchPage{}, fmt.Errorf("count batches: %w", err)
	}
	out := BatchPage{Items: make([]Batch, len(rows)), Total: int(total), Page: page, PageSize: size}
	for i, r := range rows {
		out.Items[i] = batchFrom(dbgen.GetBatchRow(r))
	}
	return out, nil
}

// Adjust appends an adjustment to a ROASTED batch; on_hand and available both move by grams and neither may go negative (INV-09).
func (s *Service) Adjust(ctx context.Context, actor string, batchID uuid.UUID, grams int, reason string) (Stock, error) {
	reason = strings.TrimSpace(reason)
	switch {
	case grams == 0 || grams < -maxAdjustG || grams > maxAdjustG:
		return Stock{}, invalid("grams must be non-zero and within +-%d", maxAdjustG)
	case !cleanText(reason, false) || utf8.RuneCountInString(reason) < minReason || utf8.RuneCountInString(reason) > maxReason:
		return Stock{}, invalid("reason must be %d to %d characters without control characters", minReason, maxReason)
	}
	var out Stock
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		b, err := q.GetBatch(ctx, batchID)
		if err != nil {
			return mapErr(err)
		}
		if b.Status != StatusRoasted {
			return fmt.Errorf("%w: only ROASTED batches hold stock (batch is %s)", ErrConflict, b.Status)
		}
		if _, err := q.LockProducts(ctx, []uuid.UUID{b.ProductID}); err != nil {
			return fmt.Errorf("lock product: %w", err)
		}
		cur, err := q.BatchStock(ctx, batchID)
		if err != nil {
			return fmt.Errorf("batch stock: %w", err)
		}
		if int(cur.OnHandG)+grams < 0 || int(cur.AvailableG)+grams < 0 {
			return fmt.Errorf("%w: adjustment %d g would make stock negative (on hand %d g, available %d g)", ErrConflict, grams, cur.OnHandG, cur.AvailableG)
		}
		if err := q.InsertLedger(ctx, dbgen.InsertLedgerParams{BatchID: batchID, Kind: "adjustment", AvailableDeltaG: int32(grams), OnHandDeltaG: int32(grams), Note: reason}); err != nil {
			return fmt.Errorf("ledger adjustment: %w", mapErr(err))
		}
		out = stockOf(batchID, int(cur.OnHandG)+grams, int(cur.AvailableG)+grams)
		return audit.Record(ctx, tx, actor, "inventory.stock.adjust", "roast_batch", batchID.String(),
			stockOf(batchID, int(cur.OnHandG), int(cur.AvailableG)), map[string]any{"grams": grams, "reason": reason, "stock": out})
	})
	return out, err
}

func stockOf(id uuid.UUID, onHand, available int) Stock {
	return Stock{BatchID: id, OnHandG: onHand, ReservedG: onHand - available, AvailableG: available}
}
