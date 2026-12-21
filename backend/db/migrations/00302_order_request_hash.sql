-- +goose Up
-- CHK-05: fingerprint of the create request, so the same Idempotency-Key with a different body is a conflict.
ALTER TABLE orders ADD COLUMN request_hash text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE orders DROP COLUMN request_hash;
