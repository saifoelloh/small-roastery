package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"reflect"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"smallroastery/internal/clock"
)

// CacheTTL bounds how long another process may serve a stale snapshot; writes from this
// process invalidate at once.
const CacheTTL = 5 * time.Second

const lockKey = "settings" // transaction-level advisory lock serializing updates

// Service reads and writes settings.
type Service struct {
	pool *pgxpool.Pool
	clk  clock.Clock

	mu      sync.Mutex
	cached  *Snapshot
	expires time.Time
	gen     uint64
}

func NewService(pool *pgxpool.Pool, clk clock.Clock) *Service {
	return &Service{pool: pool, clk: clk}
}

// Get returns every setting with defaults applied. The result is a private copy.
func (s *Service) Get(ctx context.Context) (Snapshot, error) {
	s.mu.Lock()
	if s.cached != nil && s.clk.Now().Before(s.expires) {
		out := s.cached.Clone()
		s.mu.Unlock()
		return out, nil
	}
	gen := s.gen
	s.mu.Unlock()

	rows, err := s.pool.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return Snapshot{}, fmt.Errorf("load settings: %w", err)
	}
	snap, err := decodeRows(ctx, rows)
	if err != nil {
		return Snapshot{}, err
	}
	s.mu.Lock()
	if s.gen == gen { // an Update during the load makes this read possibly stale: do not cache it
		c := snap.Clone()
		s.cached, s.expires = &c, s.clk.Now().Add(CacheTTL)
	}
	s.mu.Unlock()
	return snap, nil
}

func (s *Service) invalidate() {
	s.mu.Lock()
	s.cached = nil
	s.gen++
	s.mu.Unlock()
}

// decodeRows folds stored rows over the defaults, skipping unknown keys and invalid values.
func decodeRows(ctx context.Context, rows pgx.Rows) (Snapshot, error) {
	defer rows.Close()
	snap := Defaults()
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return Snapshot{}, fmt.Errorf("read settings: %w", err)
		}
		k, _ := json.Marshal(key)
		p, err := ParsePatch([]byte(`{` + string(k) + `:` + string(raw) + `}`))
		if err == nil {
			p, err = Normalize(p)
		}
		if err != nil {
			slog.WarnContext(ctx, "ignoring stored setting", "key", key, "err", err)
			continue
		}
		snap.apply(p)
	}
	if err := rows.Err(); err != nil {
		return Snapshot{}, fmt.Errorf("read settings: %w", err)
	}
	return snap, nil
}

func (s *Snapshot) apply(p Patch) {
	if p.BankAccounts != nil {
		s.BankAccounts = *p.BankAccounts
	}
	if p.Origin != nil {
		s.Origin = *p.Origin
	}
	if p.PackagingTareG != nil {
		s.PackagingTareG = *p.PackagingTareG
	}
	if p.BoxDims != nil {
		s.BoxDims = *p.BoxDims
	}
	if p.PaymentTTLHours != nil {
		s.PaymentTTLHours = *p.PaymentTTLHours
	}
	if p.DailyOrderCap != nil {
		s.DailyOrderCap = *p.DailyOrderCap
	}
	if p.ShrinkDefaultPct != nil {
		s.ShrinkDefaultPct = *p.ShrinkDefaultPct
	}
	if p.RestDays != nil {
		s.RestDays = *p.RestDays
	}
	if p.StoreOpen != nil {
		s.StoreOpen = *p.StoreOpen
	}
	if p.Announcement != nil {
		s.Announcement = *p.Announcement
	}
	if p.AnnouncementEN != nil {
		s.AnnouncementEN = *p.AnnouncementEN
	}
	if p.FlatRateFallback != nil {
		s.FlatRateFallback = *p.FlatRateFallback
	}
	if p.ShippingPromise != nil {
		s.ShippingPromise = *p.ShippingPromise
	}
	if p.InstantRounding != nil {
		s.InstantRounding = *p.InstantRounding
	}
	if p.ClaimExtensionHours != nil {
		s.ClaimExtensionHours = *p.ClaimExtensionHours
	}
	if p.ClaimUndoSeconds != nil {
		s.ClaimUndoSeconds = *p.ClaimUndoSeconds
	}
	if p.OrderPrefix != nil {
		s.OrderPrefix = *p.OrderPrefix
	}
	if p.WhatsappNumber != nil {
		s.WhatsappNumber = *p.WhatsappNumber
	}
	if p.PirtNumber != nil {
		s.PirtNumber = *p.PirtNumber
	}
	if p.CompletedAfterDays != nil {
		s.CompletedAfterDays = *p.CompletedAfterDays
	}
	if p.RateCacheTTLH != nil {
		s.RateCacheTTLH = *p.RateCacheTTLH
	}
	if p.UniqueCodeRange != nil {
		s.UniqueCodeRange = *p.UniqueCodeRange
	}
}

func asMap(v any) (map[string]json.RawMessage, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	return m, json.Unmarshal(b, &m)
}

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// Update validates and applies the patch atomically and returns the new snapshot. A patch with
// any invalid value (ErrInvalid) changes nothing. actor is recorded in the audit log.
func (s *Service) Update(ctx context.Context, actor string, p Patch) (Snapshot, error) {
	np, err := Normalize(p)
	if err != nil {
		return Snapshot{}, err
	}
	want, err := asMap(np)
	if err != nil {
		return Snapshot{}, fmt.Errorf("encode settings patch: %w", err)
	}
	if len(want) == 0 {
		return s.Get(ctx)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Snapshot{}, fmt.Errorf("begin settings update: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return Snapshot{}, fmt.Errorf("lock settings: %w", err)
	}

	// The value in effect before: stored if valid, else the default.
	rows, err := tx.Query(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return Snapshot{}, fmt.Errorf("read settings: %w", err)
	}
	cur, err := decodeRows(ctx, rows)
	if err != nil {
		return Snapshot{}, err
	}
	curMap, err := asMap(cur)
	if err != nil {
		return Snapshot{}, fmt.Errorf("encode current settings: %w", err)
	}

	before, after := map[string]json.RawMessage{}, map[string]json.RawMessage{}
	for key, val := range want {
		if sameJSON(curMap[key], val) {
			continue
		}
		before[key], after[key] = curMap[key], val
		if _, err := tx.Exec(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, $3)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = EXCLUDED.updated_at`, key, []byte(val), s.clk.Now()); err != nil {
			return Snapshot{}, fmt.Errorf("write setting %s: %w", key, err)
		}
	}
	if len(after) > 0 {
		b, _ := json.Marshal(before)
		a, _ := json.Marshal(after)
		if _, err := tx.Exec(ctx, `INSERT INTO audit_logs (actor, action, entity, entity_id, before, after, created_at)
			VALUES ($1, 'update', 'settings', NULL, $2, $3, $4)`, actor, b, a, s.clk.Now()); err != nil {
			return Snapshot{}, fmt.Errorf("audit settings update: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Snapshot{}, fmt.Errorf("commit settings update: %w", err)
	}
	s.invalidate()
	return s.Get(ctx)
}
