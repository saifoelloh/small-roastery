package main

import (
	"context"
	"testing"

	"smallroastery/internal/testutil"
)

func TestCleanupJob(t *testing.T) {
	pool := testutil.NewMigratedDB(t)
	ctx := t.Context()
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO admin_users (email, password_hash) VALUES ('a@test.id', 'x')`)
	exec(`INSERT INTO admin_sessions (admin_id, token_hash, csrf_token, expires_at)
		SELECT id, decode(h, 'hex'), 'c', now() + d FROM admin_users, (VALUES ('01', interval '-1 hour'), ('02', interval '1 hour')) v(h, d)`)
	exec(`INSERT INTO shipping_rate_cache (key, payload, expires_at) VALUES ('old', '[]', now() - interval '1 hour'), ('live', '[]', now() + interval '1 hour')`)

	var run func(context.Context) error
	for _, j := range workerJobs(nil, pool) {
		if j.Name == "cleanup-expired" {
			run = j.Run
		}
	}
	if run == nil {
		t.Fatal("[ADM-01] no cleanup-expired job")
	}
	if err := run(ctx); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct{ name, sql, want string }{
		{"[ADM-01] sessions left", `SELECT string_agg(encode(token_hash, 'hex'), ',') FROM admin_sessions`, "02"},
		{"[SHP-05] rates left", `SELECT string_agg(key, ',') FROM shipping_rate_cache`, "live"},
	} {
		var got string
		if err := pool.QueryRow(ctx, c.sql).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s = %q, want only %q", c.name, got, c.want)
		}
	}
}
