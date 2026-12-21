package discount

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/pricing"
)

const (
	maxMoney     = 100_000_000
	maxMinSpend  = 1_000_000_000
	maxTotalUses = 1_000_000
	maxPerBuyer  = 1000
	maxCartLines = 20
	maxLineQty   = 20
	defaultPage  = 20
	maxPageSize  = 100
	maxSearchLen = 100
	auditCreate  = "voucher.create"
	auditUpdate  = "voucher.update"
	auditDelete  = "voucher.delete"
)

func (f Fields) normalized() Fields {
	f.Code = normalizeCode(f.Code)
	return f
}

func inRange(v *int64, lo, hi int64) bool { return v == nil || (*v >= lo && *v <= hi) }

func (f Fields) validate() error {
	if !codeRe.MatchString(f.Code) {
		return invalid("code must be 3-32 characters of A-Z, 0-9, _ or -")
	}
	if !inRange(f.MaxDiscountIDR, 1, maxMoney) {
		return invalid("max_discount_idr must be between 1 and %d", int64(maxMoney))
	}
	if !inRange(f.AmountIDR, 1, maxMoney) {
		return invalid("amount_idr must be between 1 and %d", int64(maxMoney))
	}
	switch f.Kind {
	case pricing.DiscountPercent:
		if f.Percent == nil || *f.Percent < 1 || *f.Percent > 100 {
			return invalid("percent must be between 1 and 100 for PERCENT")
		}
		if f.AmountIDR != nil {
			return invalid("amount_idr is only for FIXED")
		}
	case pricing.DiscountFixed:
		if f.AmountIDR == nil {
			return invalid("amount_idr is required for FIXED")
		}
		if f.Percent != nil || f.MaxDiscountIDR != nil {
			return invalid("percent and max_discount_idr do not apply to FIXED")
		}
	case pricing.DiscountShipping:
		if f.Percent != nil || f.AmountIDR != nil {
			return invalid("percent and amount_idr do not apply to SHIPPING")
		}
	default:
		return invalid("type must be PERCENT, FIXED or SHIPPING")
	}
	if f.MinSpendIDR < 0 || f.MinSpendIDR > maxMinSpend {
		return invalid("min_spend_idr must be between 0 and %d", int64(maxMinSpend))
	}
	if f.StartsAt != nil && f.EndsAt != nil && !f.StartsAt.Before(*f.EndsAt) {
		return invalid("ends_at must be after starts_at")
	}
	if f.MaxTotalUses != nil && (*f.MaxTotalUses < 1 || *f.MaxTotalUses > maxTotalUses) {
		return invalid("max_total_uses must be between 1 and %d", maxTotalUses)
	}
	if f.MaxPerBuyer != nil && (*f.MaxPerBuyer < 1 || *f.MaxPerBuyer > maxPerBuyer) {
		return invalid("max_per_buyer must be between 1 and %d", maxPerBuyer)
	}
	return nil
}

func toInt(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func toInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func toTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func toTs(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func voucherFrom(r dbgen.Voucher) Voucher {
	return Voucher{
		ID: r.ID, UsedCount: int(r.UsedCount), CreatedAt: r.CreatedAt,
		Fields: Fields{
			Code: r.Code, Kind: pricing.DiscountKind(r.Kind), Percent: toInt(r.Percent), AmountIDR: r.ValueIdr,
			MaxDiscountIDR: r.MaxDiscountIdr, MinSpendIDR: r.MinSpendIdr, StartsAt: toTime(r.StartsAt), EndsAt: toTime(r.EndsAt),
			MaxTotalUses: toInt(r.MaxTotalUses), MaxPerBuyer: toInt(r.MaxPerBuyer), IsActive: r.IsActive,
		},
	}
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if isUnique(err) {
		return fmt.Errorf("%w: code already exists", ErrConflict)
	}
	return err
}

type snapshot struct {
	ID             uuid.UUID  `json:"id"`
	Code           string     `json:"code"`
	Type           string     `json:"type"`
	Percent        *int       `json:"percent"`
	AmountIDR      *int64     `json:"amount_idr"`
	MaxDiscountIDR *int64     `json:"max_discount_idr"`
	MinSpendIDR    int64      `json:"min_spend_idr"`
	StartsAt       *time.Time `json:"starts_at"`
	EndsAt         *time.Time `json:"ends_at"`
	MaxTotalUses   *int       `json:"max_total_uses"`
	MaxPerBuyer    *int       `json:"max_per_buyer"`
	IsActive       bool       `json:"is_active"`
	UsedCount      int        `json:"used_count"`
}

func snap(v Voucher) []byte {
	b, _ := json.Marshal(snapshot{
		ID: v.ID, Code: v.Code, Type: string(v.Kind), Percent: v.Percent, AmountIDR: v.AmountIDR, MaxDiscountIDR: v.MaxDiscountIDR,
		MinSpendIDR: v.MinSpendIDR, StartsAt: v.StartsAt, EndsAt: v.EndsAt, MaxTotalUses: v.MaxTotalUses, MaxPerBuyer: v.MaxPerBuyer,
		IsActive: v.IsActive, UsedCount: v.UsedCount,
	})
	return b
}

func (s *Service) audit(ctx context.Context, q *dbgen.Queries, actor, action string, id uuid.UUID, before, after []byte) error {
	eid := id.String()
	if err := q.InsertVoucherAudit(ctx, dbgen.InsertVoucherAuditParams{
		Actor: actor, Action: action, EntityID: &eid, Before: before, After: after, CreatedAt: s.clk.Now(),
	}); err != nil {
		return fmt.Errorf("discount: audit: %w", err)
	}
	return nil
}

// Create stores a voucher and audits it. A duplicate code (any case) is ErrConflict.
func (s *Service) Create(ctx context.Context, actor string, f Fields) (Voucher, error) {
	f = f.normalized()
	if err := f.validate(); err != nil {
		return Voucher{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Voucher{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)
	row, err := q.CreateVoucher(ctx, dbgen.CreateVoucherParams{
		Code: f.Code, Kind: string(f.Kind), Percent: toInt32(f.Percent), MaxDiscountIdr: f.MaxDiscountIDR, ValueIdr: f.AmountIDR,
		MinSpendIdr: f.MinSpendIDR, StartsAt: toTs(f.StartsAt), EndsAt: toTs(f.EndsAt), MaxTotalUses: toInt32(f.MaxTotalUses),
		MaxPerBuyer: toInt32(f.MaxPerBuyer), IsActive: f.IsActive, CreatedAt: s.clk.Now(),
	})
	if err != nil {
		return Voucher{}, mapErr(err)
	}
	v := voucherFrom(row)
	if err := s.audit(ctx, q, actor, auditCreate, v.ID, nil, snap(v)); err != nil {
		return Voucher{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Voucher{}, err
	}
	return v, nil
}

// Update replaces a voucher. Once used, its code and type are frozen and the quota cannot drop below
// used_count (ErrConflict).
func (s *Service) Update(ctx context.Context, actor string, id uuid.UUID, f Fields) (Voucher, error) {
	f = f.normalized()
	if err := f.validate(); err != nil {
		return Voucher{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Voucher{}, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)
	cur, err := q.GetVoucherForUpdate(ctx, id)
	if err != nil {
		return Voucher{}, mapErr(err)
	}
	before := voucherFrom(cur)
	if before.UsedCount > 0 && (f.Code != before.Code || f.Kind != before.Kind) {
		return Voucher{}, fmt.Errorf("%w: code and type cannot change after the voucher was used", ErrConflict)
	}
	if f.MaxTotalUses != nil && *f.MaxTotalUses < before.UsedCount {
		return Voucher{}, fmt.Errorf("%w: max_total_uses is below used_count %d", ErrConflict, before.UsedCount)
	}
	row, err := q.UpdateVoucher(ctx, dbgen.UpdateVoucherParams{
		ID: id, Code: f.Code, Kind: string(f.Kind), Percent: toInt32(f.Percent), MaxDiscountIdr: f.MaxDiscountIDR, ValueIdr: f.AmountIDR,
		MinSpendIdr: f.MinSpendIDR, StartsAt: toTs(f.StartsAt), EndsAt: toTs(f.EndsAt), MaxTotalUses: toInt32(f.MaxTotalUses),
		MaxPerBuyer: toInt32(f.MaxPerBuyer), IsActive: f.IsActive, UpdatedAt: s.clk.Now(),
	})
	if err != nil {
		return Voucher{}, mapErr(err)
	}
	after := voucherFrom(row)
	if err := s.audit(ctx, q, actor, auditUpdate, id, snap(before), snap(after)); err != nil {
		return Voucher{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Voucher{}, err
	}
	return after, nil
}

// Delete removes an unused voucher; used ones can only be deactivated (ErrConflict).
func (s *Service) Delete(ctx context.Context, actor string, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := s.q.WithTx(tx)
	cur, err := q.GetVoucherForUpdate(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if cur.UsedCount > 0 {
		return fmt.Errorf("%w: voucher was used; deactivate it instead", ErrConflict)
	}
	if n, err := q.DeleteVoucher(ctx, id); err != nil {
		return mapErr(err)
	} else if n == 0 {
		return ErrNotFound
	}
	if err := s.audit(ctx, q, actor, auditDelete, id, snap(voucherFrom(cur)), nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Voucher, error) {
	row, err := s.q.GetVoucher(ctx, id)
	if err != nil {
		return Voucher{}, mapErr(err)
	}
	return voucherFrom(row), nil
}

// ListQuery filters the admin list; zero Page/PageSize mean defaults, negative values are invalid.
type ListQuery struct {
	Q        string
	IsActive *bool
	Page     int
	PageSize int
}

type ListResult struct {
	Items    []Voucher
	Total    int
	Page     int
	PageSize int
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func (s *Service) List(ctx context.Context, lq ListQuery) (ListResult, error) {
	if lq.Page < 0 || lq.PageSize < 0 || lq.PageSize > maxPageSize || len(lq.Q) > maxSearchLen {
		return ListResult{}, invalid("page, page_size or q out of range")
	}
	if lq.Page == 0 {
		lq.Page = 1
	}
	if lq.PageSize == 0 {
		lq.PageSize = defaultPage
	}
	var qp *string
	if t := normalizeCode(lq.Q); t != "" {
		t = likeEscaper.Replace(t)
		qp = &t
	}
	total, err := s.q.CountVouchers(ctx, dbgen.CountVouchersParams{Q: qp, IsActive: lq.IsActive})
	if err != nil {
		return ListResult{}, fmt.Errorf("discount: count: %w", err)
	}
	rows, err := s.q.ListVouchers(ctx, dbgen.ListVouchersParams{
		Q: qp, IsActive: lq.IsActive, Lim: int32(lq.PageSize), Off: int32((lq.Page - 1) * lq.PageSize),
	})
	if err != nil {
		return ListResult{}, fmt.Errorf("discount: list: %w", err)
	}
	res := ListResult{Items: make([]Voucher, len(rows)), Total: int(total), Page: lq.Page, PageSize: lq.PageSize}
	for i, r := range rows {
		res.Items[i] = voucherFrom(r)
	}
	return res, nil
}

// CartItem is one cart line for server-side pricing.
type CartItem struct {
	VariantID uuid.UUID
	Qty       int
}

// Subtotal prices a cart from active variants, so the preview never trusts client prices.
func (s *Service) Subtotal(ctx context.Context, items []CartItem) (int64, error) {
	if len(items) < 1 || len(items) > maxCartLines {
		return 0, invalid("cart must have 1-%d lines", maxCartLines)
	}
	lines := make([]pricing.Line, len(items))
	for i, it := range items {
		if it.Qty < 1 || it.Qty > maxLineQty {
			return 0, invalid("qty must be between 1 and %d", maxLineQty)
		}
		v, err := s.q.GetVariant(ctx, it.VariantID)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !v.IsActive) {
			return 0, invalid("unknown or inactive variant")
		}
		if err != nil {
			return 0, fmt.Errorf("discount: get variant: %w", err)
		}
		lines[i] = pricing.Line{UnitPriceIDR: v.PriceIdr, Qty: it.Qty}
	}
	sub, err := pricing.Subtotal(lines)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return sub, nil
}
