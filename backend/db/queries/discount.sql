-- name: CreateVoucher :one
INSERT INTO vouchers (code, kind, percent, max_discount_idr, value_idr, min_spend_idr, starts_at, ends_at,
                      max_total_uses, max_per_buyer, is_active, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
RETURNING *;

-- name: UpdateVoucher :one
UPDATE vouchers SET code = $2, kind = $3, percent = $4, max_discount_idr = $5, value_idr = $6, min_spend_idr = $7,
                    starts_at = $8, ends_at = $9, max_total_uses = $10, max_per_buyer = $11, is_active = $12,
                    updated_at = $13
WHERE id = $1
RETURNING *;

-- name: GetVoucher :one
SELECT * FROM vouchers WHERE id = $1;

-- name: GetVoucherForUpdate :one
SELECT * FROM vouchers WHERE id = $1 FOR UPDATE;

-- name: GetVoucherByCode :one
SELECT * FROM vouchers WHERE upper(code) = upper($1);

-- name: DeleteVoucher :execrows
DELETE FROM vouchers WHERE id = $1 AND used_count = 0;

-- name: ListVouchers :many
SELECT * FROM vouchers
WHERE (sqlc.narg('q')::text IS NULL OR code LIKE '%' || sqlc.narg('q') || '%')
  AND (sqlc.narg('is_active')::bool IS NULL OR is_active = sqlc.narg('is_active'))
ORDER BY created_at DESC, id
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountVouchers :one
SELECT count(*) FROM vouchers
WHERE (sqlc.narg('q')::text IS NULL OR code LIKE '%' || sqlc.narg('q') || '%')
  AND (sqlc.narg('is_active')::bool IS NULL OR is_active = sqlc.narg('is_active'));

-- name: TakeVoucherQuota :one
UPDATE vouchers SET used_count = used_count + 1
WHERE id = $1 AND (max_total_uses IS NULL OR used_count < max_total_uses)
RETURNING used_count;

-- name: ForceTakeVoucherQuota :exec
UPDATE vouchers SET used_count = used_count + 1, max_total_uses = $2 WHERE id = $1;

-- name: CountVoucherUsesByBuyer :one
SELECT count(*) FROM voucher_usages
WHERE voucher_id = $1
  AND ((sqlc.narg('email')::text IS NOT NULL AND email_normalized = sqlc.narg('email'))
    OR (sqlc.narg('phone')::text IS NOT NULL AND phone_e164 = sqlc.narg('phone')));

-- name: InsertVoucherUsage :exec
INSERT INTO voucher_usages (voucher_id, order_id, email_normalized, phone_e164, created_at)
VALUES ($1, $2, $3, $4, $5);

-- name: VoucherUsageExists :one
SELECT EXISTS (SELECT 1 FROM voucher_usages WHERE order_id = $1);

-- name: ReleaseVoucherUsage :execrows
WITH d AS (
    DELETE FROM voucher_usages WHERE order_id = $1 RETURNING voucher_id
)
UPDATE vouchers v SET used_count = v.used_count - c.n
FROM (SELECT voucher_id, count(*)::int AS n FROM d GROUP BY voucher_id) c
WHERE v.id = c.voucher_id;

-- name: InsertVoucherAudit :exec
INSERT INTO audit_logs (actor, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, 'voucher', $3, $4, $5, $6);
