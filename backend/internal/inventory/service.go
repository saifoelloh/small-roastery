package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // Asia/Jakarta must resolve on hosts without a zoneinfo database
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/catalog"
	"smallroastery/internal/clock"
	"smallroastery/internal/dbgen"
)

// Config injects settings owned by other modules. Nil functions fall back to 15% shrink and 0 rest days.
type Config struct {
	// ShrinkBP returns the default shrink in basis points (1500 = 15%) for a product type (FILTER or ESPRESSO).
	ShrinkBP func(ctx context.Context, productType string) (int, error)
	// RestDays returns the days a roasted batch rests before it can be sold.
	RestDays func(ctx context.Context) (int, error)
}

type Service struct {
	pool *pgxpool.Pool
	q    *dbgen.Queries
	clk  clock.Clock
	cfg  Config
}

var _ catalog.Availability = (*Service)(nil)
var _ catalog.BatchAvailability = (*Service)(nil)

func New(pool *pgxpool.Pool, clk clock.Clock, cfg Config) *Service {
	return &Service{pool: pool, q: dbgen.New(pool), clk: clk, cfg: cfg}
}

var jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err) // tzdata is embedded, so this cannot happen
	}
	return loc
}()

// withTx runs fn in a transaction that commits only when fn returns nil.
func (s *Service) withTx(ctx context.Context, fn func(q *dbgen.Queries, tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit
	if err := fn(s.q.WithTx(tx), tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// mapErr converts database errors the API cares about.
func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23514": // check_violation
			return fmt.Errorf("%w: %s", ErrInvalid, pgErr.ConstraintName)
		case "23503": // foreign_key_violation
			return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
		}
	}
	return err
}

func toDate(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func fromDate(d pgtype.Date) time.Time { return d.Time }

func fromDatePtr(d pgtype.Date) *time.Time {
	if !d.Valid {
		return nil
	}
	t := d.Time
	return &t
}

func pct(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	return &f.Float64
}

// cleanText reports whether s is valid UTF-8 without control characters; multiline text may keep \n, \r, and \t.
func cleanText(s string, multiline bool) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if multiline && (r == '\n' || r == '\r' || r == '\t') {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

func pageArgs(page, size int) (int, int, error) {
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = defaultPage
	}
	if page < 1 {
		return 0, 0, invalid("page must be 1 or more")
	}
	if size < 1 || size > maxPageSize {
		return 0, 0, invalid("page_size must be between 1 and %d", maxPageSize)
	}
	return page, size, nil
}

func (s *Service) restDays(ctx context.Context) (int, error) {
	if s.cfg.RestDays == nil {
		return 0, nil
	}
	d, err := s.cfg.RestDays(ctx)
	if err != nil {
		return 0, fmt.Errorf("rest days setting: %w", err)
	}
	if d < 0 {
		return 0, fmt.Errorf("rest days setting is negative: %d", d)
	}
	return d, nil
}

// restCutoff is the newest roast date that has finished resting today (Asia/Jakarta).
func (s *Service) restCutoff(ctx context.Context) (time.Time, error) {
	rest, err := s.restDays(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return toDate(s.clk.Now().In(jakarta)).Time.AddDate(0, 0, -rest), nil
}

func (s *Service) shrinkBP(ctx context.Context, productType string) (int, error) {
	if s.cfg.ShrinkBP == nil {
		return defaultShrinkB, nil
	}
	bp, err := s.cfg.ShrinkBP(ctx, productType)
	if err != nil {
		return 0, fmt.Errorf("shrink setting: %w", err)
	}
	if bp < 0 || bp > 10000 {
		return 0, fmt.Errorf("shrink setting out of range: %d", bp)
	}
	return bp, nil
}
