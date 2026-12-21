package orderflow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/orders"
)

// expireBatch bounds one pass; the next pass picks up the rest.
const expireBatch = 200

// ExpireDue expires every pending order past its deadline (ORD-03) and reports how many it expired. One failing
// order does not stop the others; the errors are joined.
func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	now := s.d.Clock.Now()
	ids, err := dbgen.New(s.d.Pool).ListDueOrders(ctx, dbgen.ListDueOrdersParams{Now: now, Lim: expireBatch})
	if err != nil {
		return 0, fmt.Errorf("orderflow: list due orders: %w", err)
	}
	var errs []error
	done := 0
	for _, id := range ids {
		ok, err := s.expireOne(ctx, id, now)
		if err != nil {
			errs = append(errs, fmt.Errorf("expire order %s: %w", id, err))
			continue
		}
		if ok {
			done++
		}
	}
	return done, errors.Join(errs...)
}

// expireOne follows the global lock order: daily counter, then the order row, then product rows (inside
// Release). Every effect hangs on the status compare-and-set, so a repeat or a lost race is a no-op.
func (s *Service) expireOne(ctx context.Context, id uuid.UUID, now time.Time) (bool, error) {
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)

	capInfo, err := q.GetOrderCap(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read cap date: %w", err)
	}
	if !capInfo.CapReleasedAt.Valid {
		if err := q.LockDailyCounter(ctx, capInfo.CapDate); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, fmt.Errorf("lock daily counter: %w", err)
		}
	}

	// The deadline is checked again under the row lock: a payment claim may have extended it after the listing.
	cur, err := q.LockOrderForUpdate(ctx, id)
	if err != nil {
		return false, fmt.Errorf("lock order: %w", err)
	}
	from := orders.Status(cur.Status)
	if (from != orders.AwaitingPayment && from != orders.PaymentReview) || cur.ExpiresAt.After(now) {
		return false, nil
	}
	if _, err := s.d.Orders.Transition(ctx, tx, orders.TransitionInput{OrderID: id, From: from, To: orders.Expired, Actor: orders.System}); err != nil {
		if errors.Is(err, orders.ErrStale) {
			return false, nil
		}
		return false, fmt.Errorf("transition: %w", err)
	}

	if err := s.d.Inventory.Release(ctx, tx, id); err != nil {
		return false, fmt.Errorf("release stock: %w", err)
	}
	if _, err := s.d.Discount.Release(ctx, tx, id); err != nil {
		return false, fmt.Errorf("return voucher: %w", err)
	}
	day, err := q.MarkCapReleased(ctx, dbgen.MarkCapReleasedParams{ID: id, Now: now})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return false, fmt.Errorf("mark slot released: %w", err)
	default:
		if _, err := q.DecrementDailyCounter(ctx, day); err != nil {
			return false, fmt.Errorf("release daily slot: %w", err)
		}
	}
	email, err := s.emailData(ctx, q, id)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	s.afterCommit(ctx, "expired", email.OrderNumber, func(ctx context.Context) error { return s.d.Notifier.SendExpired(ctx, email) })
	return true, nil
}
