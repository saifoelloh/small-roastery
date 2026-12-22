package orderflow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"smallroastery/internal/dbgen"
	"smallroastery/internal/notify"
	"smallroastery/internal/orders"
	"smallroastery/internal/settings"
	"smallroastery/internal/textutil"
)

const (
	maxClaims      = 3                // PAY-14
	claimGap       = 10 * time.Minute // PAY-14
	maxSenderName  = 100
	alertBatchSize = 100
)

var (
	ErrClaimNotAllowed = errors.New("orderflow: claim not allowed in this status")
	ErrClaimLimit      = errors.New("orderflow: claim limit reached")
	ErrClaimTooSoon    = errors.New("orderflow: claim too soon after the previous one")
	ErrUndoNotAllowed  = errors.New("orderflow: undo not allowed")
)

// ClaimInput is the optional detail of "Saya sudah bayar".
type ClaimInput struct {
	SenderName    string
	TransferredAt *time.Time
}

// ClaimPayment is the buyer's "I have paid" button (PAY-13..15). On a pending order it moves to PAYMENT_REVIEW and
// the first claim extends the deadline. On an EXPIRED order, or one already at its deadline, it only alerts the
// admin so the late transfer can be recovered or refunded; the status stays.
func (s *Service) ClaimPayment(ctx context.Context, token string, in ClaimInput) (View, error) {
	if !textutil.Clean(token, false) {
		return View{}, ErrNotFound
	}
	name := strings.TrimSpace(in.SenderName)
	if utf8.RuneCountInString(name) > maxSenderName {
		return View{}, fmt.Errorf("%w: sender_name is at most %d characters", ErrValidation, maxSenderName)
	}
	if err := checkText("sender_name", name, false); err != nil {
		return View{}, err
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load settings: %w", err)
	}
	now := s.d.Clock.Now()

	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	o, err := q.GetOrderByTokenForUpdate(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, ErrNotFound
	}
	if err != nil {
		return View{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	status := orders.Status(o.Status)
	if status != orders.AwaitingPayment && status != orders.Expired {
		return View{}, fmt.Errorf("%w: order is %s", ErrClaimNotAllowed, status)
	}
	if o.ClaimCount >= maxClaims {
		return View{}, ErrClaimLimit
	}
	if o.PaymentClaimedAt.Valid && now.Before(o.PaymentClaimedAt.Time.Add(claimGap)) {
		return View{}, fmt.Errorf("%w: next claim at %s", ErrClaimTooSoon, o.PaymentClaimedAt.Time.Add(claimGap).Format(time.RFC3339))
	}

	alertOnly := status == orders.Expired || !now.Before(o.ExpiresAt)
	params := dbgen.RecordClaimParams{ID: o.ID, Now: now, ExpiresAt: o.ExpiresAt}
	if name != "" {
		params.Sender = &name
	}
	if in.TransferredAt != nil {
		params.TransferredAt = pgtype.Timestamptz{Time: *in.TransferredAt, Valid: true}
	}
	if !alertOnly {
		if _, err := s.d.Orders.Transition(ctx, tx, orders.TransitionInput{OrderID: o.ID, From: orders.AwaitingPayment, To: orders.PaymentReview, Actor: orders.Buyer}); err != nil {
			return View{}, fmt.Errorf("orderflow: claim transition: %w", err)
		}
		if !o.ClaimExtendedAt.Valid {
			params.ExpiresAt = o.ExpiresAt.Add(time.Duration(snap.ClaimExtensionHours) * time.Hour)
			params.ExtendedAt = pgtype.Timestamptz{Time: now, Valid: true}
		}
	}
	if err := q.RecordClaim(ctx, params); err != nil {
		return View{}, fmt.Errorf("orderflow: record claim: %w", err)
	}
	var alertData *notify.OrderEmailData
	if alertOnly {
		d, err := s.emailData(ctx, q, o.ID)
		if err != nil {
			return View{}, err
		}
		alertData = &d
	}
	if err := tx.Commit(ctx); err != nil {
		return View{}, fmt.Errorf("orderflow: commit claim: %w", err)
	}
	if alertData != nil {
		s.afterCommit(ctx, "claim alert", o.OrderNumber, func(ctx context.Context) error { return s.d.Notifier.AlertPaymentClaim(ctx, *alertData) })
	}
	return s.Track(ctx, token)
}

// UndoClaim takes a claim back within claim_undo_seconds, once (PAY-17). The deadline extension stays.
func (s *Service) UndoClaim(ctx context.Context, token string) (View, error) {
	if !textutil.Clean(token, false) {
		return View{}, ErrNotFound
	}
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: load settings: %w", err)
	}
	now := s.d.Clock.Now()
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return View{}, fmt.Errorf("orderflow: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	o, err := q.GetOrderByTokenForUpdate(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return View{}, ErrNotFound
	}
	if err != nil {
		return View{}, fmt.Errorf("orderflow: lock order: %w", err)
	}
	if !undoAllowed(o, snap, now) {
		return View{}, fmt.Errorf("%w: order is %s", ErrUndoNotAllowed, o.Status)
	}
	if _, err := s.d.Orders.Transition(ctx, tx, orders.TransitionInput{OrderID: o.ID, From: orders.PaymentReview, To: orders.AwaitingPayment, Actor: orders.Buyer}); err != nil {
		return View{}, fmt.Errorf("orderflow: undo transition: %w", err)
	}
	if err := q.RecordUndo(ctx, dbgen.RecordUndoParams{ID: o.ID, Now: now}); err != nil {
		return View{}, fmt.Errorf("orderflow: record undo: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return View{}, fmt.Errorf("orderflow: commit undo: %w", err)
	}
	return s.Track(ctx, token)
}

// undoAllowed is PAY-17: PAYMENT_REVIEW, never undone before, still inside the window (inclusive).
func undoAllowed(o dbgen.Order, snap settings.Snapshot, now time.Time) bool {
	return orders.Status(o.Status) == orders.PaymentReview && !o.ClaimUndoneAt.Valid && o.PaymentClaimedAt.Valid &&
		!now.After(o.PaymentClaimedAt.Time.Add(time.Duration(snap.ClaimUndoSeconds)*time.Second))
}

// claimState is what the buyer's page offers (PAY-13, PAY-14, PAY-17).
func claimState(o dbgen.Order, snap settings.Snapshot, now time.Time, adminNote *string) ClaimState {
	c := ClaimState{ClaimCount: int(o.ClaimCount), AdminNote: adminNote, Extended: o.ClaimExtendedAt.Valid}
	status := orders.Status(o.Status)
	if undoAllowed(o, snap, now) {
		c.CanUndo = true
		d := o.PaymentClaimedAt.Time.Add(time.Duration(snap.ClaimUndoSeconds) * time.Second)
		c.UndoDeadline = &d
	}
	if (status == orders.AwaitingPayment || status == orders.Expired) && o.ClaimCount < maxClaims {
		c.CanClaim = true
		if o.PaymentClaimedAt.Valid {
			if next := o.PaymentClaimedAt.Time.Add(claimGap); now.Before(next) {
				c.CanClaim = false
				c.NextClaimAt = &next
			}
		}
	}
	return c
}

// AlertClaims tells the admin about claims whose undo window has passed, once each (NTF-09). A claim that was
// undone is back in AWAITING_PAYMENT and never matches.
func (s *Service) AlertClaims(ctx context.Context) (int, error) {
	snap, err := s.d.Settings.Get(ctx)
	if err != nil {
		return 0, fmt.Errorf("orderflow: load settings: %w", err)
	}
	now := s.d.Clock.Now()
	cutoff := now.Add(-time.Duration(snap.ClaimUndoSeconds) * time.Second)
	ids, err := dbgen.New(s.d.Pool).ListClaimAlertCandidates(ctx, dbgen.ListClaimAlertCandidatesParams{Cutoff: cutoff, Lim: alertBatchSize})
	if err != nil {
		return 0, fmt.Errorf("orderflow: list claims to alert: %w", err)
	}
	var errs []error
	sent := 0
	for _, id := range ids {
		ok, err := s.alertOne(ctx, id, now, cutoff)
		if err != nil {
			errs = append(errs, fmt.Errorf("alert order %s: %w", id, err))
			continue
		}
		if ok {
			sent++
		}
	}
	return sent, errors.Join(errs...)
}

func (s *Service) alertOne(ctx context.Context, id uuid.UUID, now, cutoff time.Time) (bool, error) {
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	q := dbgen.New(tx)
	if _, err := q.MarkClaimAlertSent(ctx, dbgen.MarkClaimAlertSentParams{ID: id, Now: now, Cutoff: cutoff}); errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("mark alert sent: %w", err)
	}
	d, err := s.emailData(ctx, q, id)
	if err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit: %w", err)
	}
	// The flag is set before sending, so a failure is never repeated; the outbox keeps it for a resend (NTF-05).
	s.afterCommit(ctx, "claim alert", d.OrderNumber, func(ctx context.Context) error { return s.d.Notifier.AlertPaymentClaim(ctx, d) })
	return true, nil
}
