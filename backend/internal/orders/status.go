package orders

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

	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
)

// Status is an order status; the values are the nine from ORD-01 (there is no CANCELLED, ORD-04).
type Status string

const (
	AwaitingPayment Status = "AWAITING_PAYMENT"
	PaymentReview   Status = "PAYMENT_REVIEW"
	Paid            Status = "PAID"
	Processing      Status = "PROCESSING"
	Shipped         Status = "SHIPPED"
	Completed       Status = "COMPLETED"
	Expired         Status = "EXPIRED"
	RefundRequired  Status = "REFUND_REQUIRED"
	Refunded        Status = "REFUNDED"
)

// Actor is who performs a transition.
type Actor string

const (
	System Actor = "SYSTEM"
	Buyer  Actor = "BUYER"
	Admin  Actor = "ADMIN"
)

// MaxNoteLen mirrors the order_status_logs.note CHECK.
const MaxNoteLen = 500

// Rule is one row of the TRD section 5 table: From -> To is allowed for Actors; NoteRequiredFor lists the
// actors that must give a note.
type Rule struct {
	From, To        Status
	Actors          []Actor
	NoteRequiredFor []Actor
}

// rules is TRD section 5 as data. Terminal statuses (COMPLETED, REFUNDED) have no rows as From.
var rules = []Rule{
	{AwaitingPayment, Paid, []Actor{Admin}, nil},
	{PaymentReview, Paid, []Actor{Admin}, nil},
	{AwaitingPayment, Expired, []Actor{System}, nil},
	{PaymentReview, Expired, []Actor{System}, nil},
	{AwaitingPayment, PaymentReview, []Actor{Buyer}, nil},
	{PaymentReview, AwaitingPayment, []Actor{Buyer, Admin}, []Actor{Admin}},
	{Expired, Paid, []Actor{Admin}, nil},
	{Expired, RefundRequired, []Actor{Admin}, nil},
	{Paid, Processing, []Actor{Admin}, nil},
	{Processing, Shipped, []Actor{Admin}, nil},
	{Shipped, Completed, []Actor{Admin, System}, nil},
	{RefundRequired, Refunded, []Actor{Admin}, []Actor{Admin}},
}

var allStatuses = []Status{AwaitingPayment, PaymentReview, Paid, Processing, Shipped, Completed, Expired, RefundRequired, Refunded}

var (
	ErrInvalidTransition = errors.New("orders: transition not allowed")
	ErrNoteRequired      = errors.New("orders: note required")
	ErrNoteTooLong       = errors.New("orders: note too long")
	// ErrStale means the compare-and-set matched nothing: the order is not in From (another writer won, or a repeat).
	ErrStale    = errors.New("orders: order is not in the expected status")
	ErrNotFound = errors.New("orders: order not found")
)

// Rules returns a copy of the transition table.
func Rules() []Rule {
	out := make([]Rule, len(rules))
	for i, r := range rules {
		out[i] = Rule{r.From, r.To, slices.Clone(r.Actors), slices.Clone(r.NoteRequiredFor)}
	}
	return out
}

// AllStatuses returns the nine statuses.
func AllStatuses() []Status { return slices.Clone(allStatuses) }

func findRule(from, to Status, actor Actor) (Rule, bool) {
	for _, r := range rules {
		if r.From == from && r.To == to && slices.Contains(r.Actors, actor) {
			return r, true
		}
	}
	return Rule{}, false
}

// Service owns order status changes.
type Service struct{ clk clock.Clock }

func NewService(clk clock.Clock) *Service { return &Service{clk: clk} }

// TransitionInput names the expected current status so the update is a compare-and-set.
type TransitionInput struct {
	OrderID  uuid.UUID
	From, To Status
	Actor    Actor
	Note     string
}

type Result struct {
	From, To Status
	At       time.Time
}

// Transition is the only code path that changes orders.status. It validates against the table, then runs
// UPDATE ... WHERE status = From RETURNING and writes the log row on tx, so both commit or neither does.
// ErrStale means nothing changed and the caller must skip its side effects (stock, voucher, quota).
func (s *Service) Transition(ctx context.Context, tx pgx.Tx, in TransitionInput) (Result, error) {
	rule, ok := findRule(in.From, in.To, in.Actor)
	if !ok {
		return Result{}, fmt.Errorf("%w: %s -> %s by %s", ErrInvalidTransition, in.From, in.To, in.Actor)
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > MaxNoteLen {
		return Result{}, fmt.Errorf("%w: max %d characters", ErrNoteTooLong, MaxNoteLen)
	}
	if note == "" && slices.Contains(rule.NoteRequiredFor, in.Actor) {
		return Result{}, fmt.Errorf("%w: %s -> %s by %s", ErrNoteRequired, in.From, in.To, in.Actor)
	}

	now := s.clk.Now()
	q := dbgen.New(tx)
	_, err := q.TransitionOrderStatus(ctx, dbgen.TransitionOrderStatusParams{
		ID: in.OrderID, FromStatus: string(in.From), ToStatus: string(in.To), Now: now,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		cur, gerr := q.GetOrderStatus(ctx, in.OrderID)
		if errors.Is(gerr, pgx.ErrNoRows) {
			return Result{}, fmt.Errorf("%w: %s", ErrNotFound, in.OrderID)
		}
		if gerr != nil {
			return Result{}, fmt.Errorf("read order status: %w", gerr)
		}
		return Result{}, fmt.Errorf("%w: order %s is %s, expected %s", ErrStale, in.OrderID, cur.Status, in.From)
	}
	if err != nil {
		return Result{}, fmt.Errorf("transition order %s: %w", in.OrderID, err)
	}

	from := string(in.From)
	if err := q.InsertOrderStatusLog(ctx, dbgen.InsertOrderStatusLogParams{
		OrderID: in.OrderID, FromStatus: &from, ToStatus: string(in.To), Actor: string(in.Actor), Note: note, CreatedAt: now,
	}); err != nil {
		return Result{}, fmt.Errorf("log transition of order %s: %w", in.OrderID, err)
	}
	return Result{From: in.From, To: in.To, At: now}, nil
}

// RecordCreated writes the creation log row (from NULL to AWAITING_PAYMENT by the buyer) on the caller's tx.
func (s *Service) RecordCreated(ctx context.Context, tx pgx.Tx, orderID uuid.UUID) error {
	err := dbgen.New(tx).InsertOrderStatusLog(ctx, dbgen.InsertOrderStatusLogParams{
		OrderID: orderID, ToStatus: string(AwaitingPayment), Actor: string(Buyer), CreatedAt: s.clk.Now(),
	})
	if err != nil {
		return fmt.Errorf("log creation of order %s: %w", orderID, err)
	}
	return nil
}
