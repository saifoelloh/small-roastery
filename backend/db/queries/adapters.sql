-- name: InsertOutbox :one
INSERT INTO notification_outbox (kind, ref, recipient, subject, body_text, body_html, status, attempts, error, sent_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING id;

-- name: GetOutbox :one
SELECT id, kind, ref, recipient, subject, body_text, body_html, status, attempts, error
FROM notification_outbox WHERE id = $1;

-- name: UpdateOutbox :execrows
UPDATE notification_outbox
SET status = $2, error = $3, attempts = $4,
    sent_at = CASE WHEN $2::text = 'SENT' THEN sqlc.arg(sent_at)::timestamptz ELSE NULL END
WHERE id = $1;

-- name: ListOutbox :many
SELECT id, kind, ref, recipient, subject, body_text, body_html, status, attempts, error
FROM notification_outbox ORDER BY id DESC LIMIT $1;

-- name: GetRateCache :one
SELECT payload FROM shipping_rate_cache WHERE key = $1 AND expires_at > $2;

-- name: UpsertRateCache :exec
INSERT INTO shipping_rate_cache (key, payload, expires_at) VALUES ($1, $2, $3)
ON CONFLICT (key) DO UPDATE SET payload = EXCLUDED.payload, expires_at = EXCLUDED.expires_at;

-- name: DeleteExpiredRateCache :execrows
DELETE FROM shipping_rate_cache WHERE expires_at <= $1;
