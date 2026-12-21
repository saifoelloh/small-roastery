// Package payment allocates the unique transfer code (PAY-01..04).
package payment

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// UniqueIndex is the partial unique index that guarantees one active order per transfer amount (PAY-02).
const UniqueIndex = "uq_active_transfer_amount"

// DefaultAttempts is the number of random picks per range (TRD section 7).
const DefaultAttempts = 20

var ErrExhausted = errors.New("payment: no free unique code")

// Range is an inclusive code range; the zero value means "not configured".
type Range struct{ Min, Max int }

func (r Range) set() bool { return r != Range{} }

// Config holds the ranges from settings; Attempts and Intn default to 20 and math/rand/v2.
type Config struct {
	Primary, Extended Range
	Attempts          int
	Intn              func(n int) int
}

type Allocation struct {
	Code     int
	Amount   int64
	Extended bool
	// Attempts counts every insert tried, across both ranges.
	Attempts int
}

// InsertFunc inserts the order with the given code and amount using tx, which is a savepoint of the caller's
// transaction. It must return the database error unchanged (wrapping is fine) so a collision can be recognised.
type InsertFunc func(ctx context.Context, tx pgx.Tx, code int, amount int64) error

// AllocateUniqueCode picks a random code in the primary range and tries insert in a SAVEPOINT; a violation of
// uq_active_transfer_amount rolls back to the savepoint and picks again. After Attempts failures it does the same
// in the extended range, then returns ErrExhausted (API 503 unique_code_exhausted). The database constraint is the
// guarantee; the random pick only reduces retries.
func AllocateUniqueCode(ctx context.Context, tx pgx.Tx, base int64, cfg Config, insert InsertFunc) (Allocation, error) {
	if base < 0 {
		return Allocation{}, errors.New("payment: base amount must not be negative")
	}
	if err := validRange(cfg.Primary); err != nil {
		return Allocation{}, fmt.Errorf("primary range: %w", err)
	}
	if cfg.Extended.set() {
		if err := validRange(cfg.Extended); err != nil {
			return Allocation{}, fmt.Errorf("extended range: %w", err)
		}
	}
	attempts := cfg.Attempts
	if attempts <= 0 {
		attempts = DefaultAttempts
	}
	intn := cfg.Intn
	if intn == nil {
		intn = rand.IntN
	}

	tried := 0
	ranges := []Range{cfg.Primary}
	if cfg.Extended.set() {
		ranges = append(ranges, cfg.Extended)
	}
	for i, r := range ranges {
		for range attempts {
			if err := ctx.Err(); err != nil {
				return Allocation{}, fmt.Errorf("allocate unique code: %w", err)
			}
			code := r.Min + intn(r.Max-r.Min+1)
			amount := base + int64(code)
			tried++
			collided, err := attempt(ctx, tx, code, amount, insert)
			if err != nil {
				return Allocation{}, err
			}
			if !collided {
				return Allocation{Code: code, Amount: amount, Extended: i > 0, Attempts: tried}, nil
			}
		}
	}
	return Allocation{}, fmt.Errorf("%w after %d attempts", ErrExhausted, tried)
}

func validRange(r Range) error {
	if r.Min < 1 || r.Max < r.Min {
		return fmt.Errorf("invalid code range %d..%d", r.Min, r.Max)
	}
	return nil
}

// attempt runs insert in a savepoint. collided is true only for uq_active_transfer_amount violations.
func attempt(ctx context.Context, tx pgx.Tx, code int, amount int64, insert InsertFunc) (collided bool, err error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("unique code savepoint: %w", err)
	}
	err = insert(ctx, sp, code, amount)
	if err == nil {
		if err := sp.Commit(ctx); err != nil {
			return false, fmt.Errorf("release unique code savepoint: %w", err)
		}
		return false, nil
	}
	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return false, fmt.Errorf("rollback unique code savepoint: %w", errors.Join(err, rbErr))
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == UniqueIndex {
		return true, nil
	}
	return false, err
}
