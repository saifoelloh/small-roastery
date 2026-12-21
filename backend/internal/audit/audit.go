// Package audit appends rows to audit_logs; callers pass their own transaction so the entry commits or rolls back with the change.
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Execer is satisfied by pgx.Tx and *pgxpool.Pool.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

var _ Execer = pgx.Tx(nil)

// Record writes one audit entry; before and after are marshalled to JSON and may be nil.
func Record(ctx context.Context, db Execer, actor, action, entity, entityID string, before, after any) error {
	b, err := marshal(before)
	if err != nil {
		return err
	}
	a, err := marshal(after)
	if err != nil {
		return err
	}
	if _, err := db.Exec(ctx, `INSERT INTO audit_logs (actor, action, entity, entity_id, before, after) VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6)`,
		actor, action, entity, entityID, b, a); err != nil {
		return fmt.Errorf("record audit %s: %w", action, err)
	}
	return nil
}

func marshal(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("marshal audit payload: %w", err)
	}
	return b, nil
}
