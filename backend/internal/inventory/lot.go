package inventory

import (
	"context"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"smallroastery/internal/audit"
	"smallroastery/internal/dbgen"
)

func (in LotInput) normalized() LotInput {
	in.Supplier = oneLine(in.Supplier)
	return in
}

func (in LotInput) validate() error {
	switch {
	case in.Supplier == "":
		return invalid("supplier is required")
	case !cleanText(in.Supplier, false) || !cleanText(in.Note, true):
		return invalid("supplier and note must not contain control characters")
	case utf8.RuneCountInString(in.Supplier) > maxSupplier:
		return invalid("supplier must be at most %d characters", maxSupplier)
	case utf8.RuneCountInString(in.Note) > maxNote:
		return invalid("note must be at most %d characters", maxNote)
	case in.WeightG < 1 || in.WeightG > maxLotG:
		return invalid("weight_g must be between 1 and %d", maxLotG)
	case in.PricePerKgIDR < 1 || in.PricePerKgIDR > maxPricePerKg:
		return invalid("price_per_kg_idr must be between 1 and %d", maxPricePerKg)
	case in.ReceivedAt.Year() < 2000 || in.ReceivedAt.Year() > 2100:
		return invalid("received_at is out of range")
	}
	return nil
}

func lotFrom(r dbgen.GetLotRow) Lot {
	return Lot{
		LotInput: LotInput{Supplier: r.Supplier, WeightG: int(r.WeightG), PricePerKgIDR: r.PricePerKgIdr, ReceivedAt: fromDate(r.ReceivedAt), Note: r.Note},
		ID:       r.ID, CommittedG: int(r.CommittedG), RemainingG: int(r.WeightG - r.CommittedG), CreatedAt: r.CreatedAt,
	}
}

func (s *Service) CreateLot(ctx context.Context, actor string, in LotInput) (Lot, error) {
	in = in.normalized()
	if err := in.validate(); err != nil {
		return Lot{}, err
	}
	var lot Lot
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		row, err := q.CreateLot(ctx, dbgen.CreateLotParams{Supplier: in.Supplier, WeightG: int32(in.WeightG), PricePerKgIdr: in.PricePerKgIDR, ReceivedAt: toDate(in.ReceivedAt), Note: in.Note})
		if err != nil {
			return mapErr(err)
		}
		lot = lotFrom(dbgen.GetLotRow{ID: row.ID, Supplier: row.Supplier, WeightG: row.WeightG, PricePerKgIdr: row.PricePerKgIdr, ReceivedAt: row.ReceivedAt, Note: row.Note, CreatedAt: row.CreatedAt})
		return audit.Record(ctx, tx, actor, "inventory.lot.create", "green_lot", lot.ID.String(), nil, lot)
	})
	return lot, err
}

func (s *Service) GetLot(ctx context.Context, id uuid.UUID) (Lot, error) {
	r, err := s.q.GetLot(ctx, id)
	if err != nil {
		return Lot{}, mapErr(err)
	}
	return lotFrom(r), nil
}

func (s *Service) ListLots(ctx context.Context, q string, page, pageSize int) (LotPage, error) {
	page, pageSize, err := pageArgs(page, pageSize)
	if err != nil {
		return LotPage{}, err
	}
	if utf8.RuneCountInString(q) > 100 {
		return LotPage{}, invalid("q must be at most 100 characters")
	}
	rows, err := s.q.ListLots(ctx, dbgen.ListLotsParams{Column1: q, Limit: int32(pageSize), Offset: int32((page - 1) * pageSize)})
	if err != nil {
		return LotPage{}, fmt.Errorf("list lots: %w", err)
	}
	total, err := s.q.CountLots(ctx, q)
	if err != nil {
		return LotPage{}, fmt.Errorf("count lots: %w", err)
	}
	out := LotPage{Items: make([]Lot, len(rows)), Total: int(total), Page: page, PageSize: pageSize}
	for i, r := range rows {
		out.Items[i] = lotFrom(dbgen.GetLotRow(r))
	}
	return out, nil
}

func (s *Service) UpdateLot(ctx context.Context, actor string, id uuid.UUID, in LotInput) (Lot, error) {
	in = in.normalized()
	if err := in.validate(); err != nil {
		return Lot{}, err
	}
	var after Lot
	err := s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		if _, err := q.LockLot(ctx, id); err != nil {
			return mapErr(err)
		}
		before, err := q.GetLot(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		if in.WeightG < int(before.CommittedG) {
			return fmt.Errorf("%w: weight_g %d is below the %d g already committed to batches", ErrConflict, in.WeightG, before.CommittedG)
		}
		if err := q.UpdateLot(ctx, dbgen.UpdateLotParams{ID: id, Supplier: in.Supplier, WeightG: int32(in.WeightG), PricePerKgIdr: in.PricePerKgIDR, ReceivedAt: toDate(in.ReceivedAt), Note: in.Note}); err != nil {
			return mapErr(err)
		}
		row, err := q.GetLot(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		after = lotFrom(row)
		return audit.Record(ctx, tx, actor, "inventory.lot.update", "green_lot", id.String(), lotFrom(before), after)
	})
	return after, err
}

func (s *Service) DeleteLot(ctx context.Context, actor string, id uuid.UUID) error {
	return s.withTx(ctx, func(q *dbgen.Queries, tx pgx.Tx) error {
		if _, err := q.LockLot(ctx, id); err != nil {
			return mapErr(err)
		}
		n, err := q.CountBatchesOfLot(ctx, id)
		if err != nil {
			return fmt.Errorf("count batches: %w", err)
		}
		if n > 0 {
			return fmt.Errorf("%w: the lot has %d batch(es)", ErrConflict, n)
		}
		before, err := q.GetLot(ctx, id)
		if err != nil {
			return mapErr(err)
		}
		if _, err := q.DeleteLot(ctx, id); err != nil {
			return mapErr(err)
		}
		return audit.Record(ctx, tx, actor, "inventory.lot.delete", "green_lot", id.String(), lotFrom(before), nil)
	})
}
