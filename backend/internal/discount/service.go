package discount

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
	"smallroastery/internal/pricing"
)

var codeRe = regexp.MustCompile(`^[A-Z0-9_-]{3,32}$`)

type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
	clk  clock.Clock
}

func NewService(pool *pgxpool.Pool, clk clock.Clock) *Service {
	return &Service{pool: pool, q: dbgen.New(pool), clk: clk}
}

func normalizeCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }

func (s *Service) withNow(in Input) Input {
	if in.Now.IsZero() {
		in.Now = s.clk.Now()
	}
	return in
}

// discountFor computes the promo amount with the shared pricing function (DSC-06, DSC-07).
func discountFor(v Voucher, subtotal, shipping int64) (int64, error) {
	p := pricing.DiscountParams{Kind: v.Kind}
	if v.Percent != nil {
		p.Percent = int64(*v.Percent)
	}
	if v.MaxDiscountIDR != nil {
		p.MaxDiscountIDR = *v.MaxDiscountIDR
	}
	switch v.Kind {
	case pricing.DiscountFixed:
		if v.AmountIDR != nil {
			p.ValueIDR = *v.AmountIDR
		}
	case pricing.DiscountShipping:
		p.ValueIDR = math.MaxInt64
		if v.MaxDiscountIDR != nil {
			p.ValueIDR = *v.MaxDiscountIDR
		}
	}
	d, err := pricing.Discount(p, subtotal, shipping)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return d, nil
}

// check is the single rule set behind both preview and order creation. buyerUses is how many
// earlier usages match the buyer's email or phone.
func check(v Voucher, buyerUses int, in Input) (Result, error) {
	reject := func(r Reason) (Result, error) { return Result{Reason: r, VoucherID: v.ID}, nil }
	switch {
	case !v.IsActive:
		return reject(ReasonInactive)
	case v.StartsAt != nil && in.Now.Before(*v.StartsAt):
		return reject(ReasonNotStarted)
	case v.EndsAt != nil && !in.Now.Before(*v.EndsAt):
		return reject(ReasonExpired)
	case in.Subtotal < v.MinSpendIDR:
		return Result{Reason: ReasonMinSpend, MinSpendIDR: v.MinSpendIDR, VoucherID: v.ID}, nil
	case v.MaxTotalUses != nil && v.UsedCount >= *v.MaxTotalUses:
		return reject(ReasonQuotaExhausted)
	case v.MaxPerBuyer != nil && buyerUses >= *v.MaxPerBuyer:
		return reject(ReasonPerBuyerLimit)
	}
	d, err := discountFor(v, in.Subtotal, in.ShippingCost)
	if err != nil {
		return Result{}, err
	}
	return Result{Valid: true, DiscountIDR: d, VoucherID: v.ID}, nil
}

// lookup finds a voucher by code; ok is false when no voucher matches.
func lookup(ctx context.Context, q *dbgen.Queries, code string) (v Voucher, ok bool, err error) {
	code = normalizeCode(code)
	if !codeRe.MatchString(code) {
		return Voucher{}, false, nil
	}
	row, err := q.GetVoucherByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return Voucher{}, false, nil
	}
	if err != nil {
		return Voucher{}, false, fmt.Errorf("discount: get voucher by code: %w", err)
	}
	return voucherFrom(row), true, nil
}

func buyerUses(ctx context.Context, q *dbgen.Queries, id uuid.UUID, email, phone string) (int, error) {
	p := dbgen.CountVoucherUsesByBuyerParams{VoucherID: id}
	if email != "" {
		p.Email = &email
	}
	if phone != "" {
		p.Phone = &phone
	}
	n, err := q.CountVoucherUsesByBuyer(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("discount: count buyer uses: %w", err)
	}
	return int(n), nil
}

// Validate previews a voucher without writing. A buyer identity that cannot be normalized is ignored
// (the form may not be filled in yet); Apply requires both.
func (s *Service) Validate(ctx context.Context, in Input) (Result, error) {
	in = s.withNow(in)
	v, ok, err := lookup(ctx, s.q, in.Code)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{Reason: ReasonNotFound}, nil
	}
	email, _ := NormalizeEmail(in.Email)
	phone, _ := NormalizePhone(in.Phone)
	uses, err := buyerUses(ctx, s.q, v.ID, email, phone)
	if err != nil {
		return Result{}, err
	}
	return check(v, uses, in)
}

func buyerIdentity(in Input) (email, phone string, err error) {
	if email, err = NormalizeEmail(in.Email); err != nil {
		return "", "", err
	}
	if phone, err = NormalizePhone(in.Phone); err != nil {
		return "", "", err
	}
	return email, phone, nil
}

func isUnique(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (s *Service) usageExists(ctx context.Context, q *dbgen.Queries, orderID uuid.UUID) (bool, error) {
	exists, err := q.VoucherUsageExists(ctx, orderID)
	if err != nil {
		return false, fmt.Errorf("discount: usage exists: %w", err)
	}
	return exists, nil
}

// Apply re-validates the voucher and records its usage for orderID inside tx (DSC-05). The quota is
// taken with a guarded UPDATE, so concurrent orders cannot exceed it; a rejected voucher is returned as a
// Result with Valid=false and leaves tx untouched.
func (s *Service) Apply(ctx context.Context, tx pgx.Tx, in Input, orderID uuid.UUID) (Result, error) {
	in = s.withNow(in)
	email, phone, err := buyerIdentity(in)
	if err != nil {
		return Result{}, err
	}
	q := s.q.WithTx(tx)
	v, ok, err := lookup(ctx, q, in.Code)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{Reason: ReasonNotFound}, nil
	}
	if exists, err := s.usageExists(ctx, q, orderID); err != nil {
		return Result{}, err
	} else if exists {
		return Result{}, fmt.Errorf("%w: order already has a voucher usage", ErrConflict)
	}
	uses, err := buyerUses(ctx, q, v.ID, email, phone)
	if err != nil {
		return Result{}, err
	}
	res, err := check(v, uses, in)
	if err != nil || !res.Valid {
		return res, err
	}

	sp, err := tx.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("discount: savepoint: %w", err)
	}
	defer sp.Rollback(ctx) //nolint:errcheck // no-op after commit
	spq := s.q.WithTx(sp)
	if _, err := spq.TakeVoucherQuota(ctx, v.ID); errors.Is(err, pgx.ErrNoRows) {
		return Result{Reason: ReasonQuotaExhausted, VoucherID: v.ID}, nil
	} else if err != nil {
		return Result{}, fmt.Errorf("discount: take quota: %w", err)
	}
	// The row lock from the UPDATE serializes buyers; count again to see usages committed meanwhile.
	if uses, err = buyerUses(ctx, spq, v.ID, email, phone); err != nil {
		return Result{}, err
	}
	if v.MaxPerBuyer != nil && uses >= *v.MaxPerBuyer {
		return Result{Reason: ReasonPerBuyerLimit, VoucherID: v.ID}, nil
	}
	if err := insertUsage(ctx, spq, v.ID, orderID, email, phone, in.Now); err != nil {
		return Result{}, err
	}
	if err := sp.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("discount: release savepoint: %w", err)
	}
	return res, nil
}

func insertUsage(ctx context.Context, q *dbgen.Queries, voucherID, orderID uuid.UUID, email, phone string, now time.Time) error {
	err := q.InsertVoucherUsage(ctx, dbgen.InsertVoucherUsageParams{
		VoucherID: voucherID, OrderID: orderID, EmailNormalized: &email, PhoneE164: &phone, CreatedAt: now,
	})
	if isUnique(err) {
		return fmt.Errorf("%w: order already has a voucher usage", ErrConflict)
	}
	if err != nil {
		return fmt.Errorf("discount: insert usage: %w", err)
	}
	return nil
}

// Release gives back the usage of orderID (order EXPIRED, DSC-05). It reports whether anything was
// released, so calling it twice restores the quota once.
func (s *Service) Release(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) (bool, error) {
	n, err := s.q.WithTx(tx).ReleaseVoucherUsage(ctx, orderID)
	if err != nil {
		return false, fmt.Errorf("discount: release usage: %w", err)
	}
	return n > 0, nil
}

// Retake records the usage again for a recovered order, overriding every limit (DSC-08). When the quota
// is full, max_total_uses grows by one and Result.QuotaExtended is set so the caller can audit it.
// Calling it for an order that already holds a usage changes nothing.
func (s *Service) Retake(ctx context.Context, tx pgx.Tx, in Input, orderID uuid.UUID) (Result, error) {
	in = s.withNow(in)
	email, phone, err := buyerIdentity(in)
	if err != nil {
		return Result{}, err
	}
	q := s.q.WithTx(tx)
	v, ok, err := lookup(ctx, q, in.Code)
	if err != nil {
		return Result{}, err
	}
	if !ok {
		return Result{Reason: ReasonNotFound}, nil
	}
	d, err := discountFor(v, in.Subtotal, in.ShippingCost)
	if err != nil {
		return Result{}, err
	}
	res := Result{Valid: true, DiscountIDR: d, VoucherID: v.ID}
	if exists, err := s.usageExists(ctx, q, orderID); err != nil || exists {
		return res, err
	}
	locked, err := q.GetVoucherForUpdate(ctx, v.ID)
	if err != nil {
		return Result{}, fmt.Errorf("discount: lock voucher: %w", err)
	}
	maxUses := locked.MaxTotalUses
	if maxUses != nil && locked.UsedCount >= *maxUses {
		grown := locked.UsedCount + 1
		maxUses, res.QuotaExtended = &grown, true
	}
	if err := q.ForceTakeVoucherQuota(ctx, dbgen.ForceTakeVoucherQuotaParams{ID: v.ID, MaxTotalUses: maxUses}); err != nil {
		return Result{}, fmt.Errorf("discount: retake quota: %w", err)
	}
	if err := insertUsage(ctx, q, v.ID, orderID, email, phone, in.Now); err != nil {
		return Result{}, err
	}
	return res, nil
}
