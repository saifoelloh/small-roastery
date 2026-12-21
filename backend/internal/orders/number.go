package orders

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
	_ "time/tzdata" // Asia/Jakarta must resolve on hosts without a zoneinfo database

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"smallroastery/internal/clock"
)

// NumberAlphabet is 32 characters without 0, O, 1, I (ORD-09).
const NumberAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

const (
	numberSuffixLen     = 4
	maxNumberAttempts   = 10
	orderNumberUniqueIx = "orders_order_number_key"
)

var ErrNumberExhausted = errors.New("orders: order number retries exhausted")

var jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err) // tzdata is embedded, so this cannot happen
	}
	return loc
}()

// NumberGenerator builds {PREFIX}-{YYMMDD}-{4 chars} (ORD-09); Intn is injectable for tests.
type NumberGenerator struct {
	Prefix string
	Clock  clock.Clock
	Intn   func(n int) int
}

func NewNumberGenerator(prefix string, clk clock.Clock) *NumberGenerator {
	return &NumberGenerator{Prefix: prefix, Clock: clk}
}

// Next returns a candidate number; uniqueness is enforced by the database, not here.
func (g *NumberGenerator) Next() string {
	intn := g.Intn
	if intn == nil {
		intn = rand.IntN
	}
	var suffix [numberSuffixLen]byte
	for i := range suffix {
		suffix[i] = NumberAlphabet[intn(len(NumberAlphabet))]
	}
	return g.Prefix + "-" + g.Clock.Now().In(jakarta).Format("060102") + "-" + string(suffix[:])
}

// InsertWithUniqueNumber calls insert with a fresh number inside a savepoint per attempt and retries only when
// the attempt violates the order_number UNIQUE constraint. Any other error is returned as is.
func InsertWithUniqueNumber(ctx context.Context, tx pgx.Tx, g *NumberGenerator, insert func(ctx context.Context, tx pgx.Tx, number string) error) (string, error) {
	for range maxNumberAttempts {
		if err := ctx.Err(); err != nil {
			return "", fmt.Errorf("order number: %w", err)
		}
		number := g.Next()
		sp, err := tx.Begin(ctx)
		if err != nil {
			return "", fmt.Errorf("order number savepoint: %w", err)
		}
		err = insert(ctx, sp, number)
		if err == nil {
			if err := sp.Commit(ctx); err != nil {
				return "", fmt.Errorf("release order number savepoint: %w", err)
			}
			return number, nil
		}
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return "", fmt.Errorf("rollback order number savepoint: %w", errors.Join(err, rbErr))
		}
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23505" || pg.ConstraintName != orderNumberUniqueIx {
			return "", err
		}
	}
	return "", fmt.Errorf("%w after %d attempts", ErrNumberExhausted, maxNumberAttempts)
}
