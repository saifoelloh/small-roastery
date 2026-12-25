-- name: CreateLot :one
INSERT INTO green_lots (supplier, weight_g, price_per_kg_idr, received_at, note)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetLot :one
SELECT l.*, COALESCE((SELECT SUM(b.green_g) FROM roast_batches b WHERE b.green_lot_id = l.id AND b.status <> 'CANCELLED'), 0)::int AS committed_g
FROM green_lots l WHERE l.id = $1;

-- name: LockLot :one
SELECT id, weight_g FROM green_lots WHERE id = $1 FOR UPDATE;

-- name: LotCommitted :one
SELECT COALESCE(SUM(green_g), 0)::int FROM roast_batches WHERE green_lot_id = $1 AND status <> 'CANCELLED';

-- name: UpdateLot :exec
UPDATE green_lots SET supplier = $2, weight_g = $3, price_per_kg_idr = $4, received_at = $5, note = $6 WHERE id = $1;

-- name: CountBatchesOfLot :one
SELECT count(*) FROM roast_batches WHERE green_lot_id = $1;

-- name: DeleteLot :execrows
DELETE FROM green_lots WHERE id = $1;

-- name: ListLots :many
SELECT l.*, COALESCE((SELECT SUM(b.green_g) FROM roast_batches b WHERE b.green_lot_id = l.id AND b.status <> 'CANCELLED'), 0)::int AS committed_g
FROM green_lots l
WHERE ($1::text = '' OR l.supplier ILIKE '%' || $1 || '%')
ORDER BY l.received_at DESC, l.created_at DESC, l.id
LIMIT $2 OFFSET $3;

-- name: CountLots :one
SELECT count(*) FROM green_lots WHERE ($1::text = '' OR supplier ILIKE '%' || $1 || '%');

-- name: LockProducts :many
SELECT id FROM products WHERE id = ANY($1::uuid[]) ORDER BY id FOR UPDATE;

-- name: GetProductType :one
SELECT type FROM products WHERE id = $1;

-- name: InsertBatch :one
INSERT INTO roast_batches (green_lot_id, product_id, status, green_g, expected_roasted_g, profile, planned_for)
VALUES ($1, $2, 'PLANNED', $3, $4, $5, $6)
RETURNING id;

-- name: GetBatch :one
SELECT b.id, b.green_lot_id, b.product_id, p.name AS product_name, p.type AS product_type, b.status, b.green_g,
       b.expected_roasted_g, b.roasted_g, b.shrink_pct_actual, b.roast_date, b.profile, b.planned_for, b.created_at,
       l.price_per_kg_idr
FROM roast_batches b JOIN products p ON p.id = b.product_id JOIN green_lots l ON l.id = b.green_lot_id
WHERE b.id = $1;

-- name: LockBatch :one
SELECT id, status, green_g, product_id, green_lot_id FROM roast_batches WHERE id = $1 FOR UPDATE;

-- name: MarkBatchRoasted :execrows
UPDATE roast_batches
SET status = 'ROASTED', roasted_g = $2, roast_date = $3,
    shrink_pct_actual = round((green_g - $2::int) * 100.0 / green_g, 2)
WHERE id = $1 AND status = 'PLANNED';

-- name: MarkBatchCancelled :execrows
UPDATE roast_batches SET status = 'CANCELLED' WHERE id = $1 AND status = 'PLANNED';

-- name: ListBatches :many
SELECT b.id, b.green_lot_id, b.product_id, p.name AS product_name, p.type AS product_type, b.status, b.green_g,
       b.expected_roasted_g, b.roasted_g, b.shrink_pct_actual, b.roast_date, b.profile, b.planned_for, b.created_at,
       l.price_per_kg_idr
FROM roast_batches b JOIN products p ON p.id = b.product_id JOIN green_lots l ON l.id = b.green_lot_id
WHERE (sqlc.narg('status')::text IS NULL OR b.status = sqlc.narg('status'))
  AND (sqlc.narg('lot_id')::uuid IS NULL OR b.green_lot_id = sqlc.narg('lot_id'))
  AND (sqlc.narg('product_id')::uuid IS NULL OR b.product_id = sqlc.narg('product_id'))
ORDER BY b.created_at DESC, b.id
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountBatches :one
SELECT count(*) FROM roast_batches b
WHERE (sqlc.narg('status')::text IS NULL OR b.status = sqlc.narg('status'))
  AND (sqlc.narg('lot_id')::uuid IS NULL OR b.green_lot_id = sqlc.narg('lot_id'))
  AND (sqlc.narg('product_id')::uuid IS NULL OR b.product_id = sqlc.narg('product_id'));

-- name: InsertLedger :exec
INSERT INTO stock_ledger (batch_id, order_id, kind, available_delta_g, on_hand_delta_g, note)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: BatchStock :one
SELECT COALESCE(SUM(on_hand_delta_g), 0)::int AS on_hand_g, COALESCE(SUM(available_delta_g), 0)::int AS available_g
FROM stock_ledger WHERE batch_id = $1;

-- name: SellableBatches :many
-- ROASTED batches of one product that finished resting, oldest roast first, with their available grams.
SELECT b.id AS batch_id, b.roast_date, COALESCE(SUM(l.available_delta_g), 0)::int AS available_g
FROM roast_batches b
JOIN stock_ledger l ON l.batch_id = b.id
WHERE b.product_id = $1 AND b.status = 'ROASTED' AND b.roast_date <= $2::date
GROUP BY b.id, b.roast_date, b.created_at
HAVING COALESCE(SUM(l.available_delta_g), 0) > 0
ORDER BY b.roast_date, b.created_at, b.id;

-- name: SellableGramsByProducts :many
-- Sellable grams per product by the same rule as SellableBatches, with the oldest roast date that still has some.
SELECT product_id, MIN(roast_date)::date AS roast_date, SUM(available_g)::int AS available_g
FROM (
    SELECT b.product_id, b.roast_date, SUM(l.available_delta_g) AS available_g
    FROM roast_batches b
    JOIN stock_ledger l ON l.batch_id = b.id
    WHERE b.product_id = ANY(sqlc.arg('product_ids')::uuid[]) AND b.status = 'ROASTED' AND b.roast_date <= sqlc.arg('cutoff')::date
    GROUP BY b.id, b.product_id, b.roast_date
    HAVING SUM(l.available_delta_g) > 0
) per_batch
GROUP BY product_id;

-- name: OrderOutstanding :many
-- Grams still held by an order per batch: reserve minus release minus sold.
SELECT l.batch_id, b.product_id, SUM(l.on_hand_delta_g - l.available_delta_g)::int AS held_g
FROM stock_ledger l JOIN roast_batches b ON b.id = l.batch_id
WHERE l.order_id = $1 AND l.kind IN ('reserve', 'release', 'sold')
GROUP BY l.batch_id, b.product_id
ORDER BY b.product_id, l.batch_id;

-- name: ReportLots :many
SELECT l.id AS lot_id, l.supplier, l.received_at, l.weight_g,
       COALESCE((SELECT SUM(b.green_g) FROM roast_batches b WHERE b.green_lot_id = l.id AND b.status <> 'CANCELLED'), 0)::int AS committed_g
FROM green_lots l ORDER BY l.received_at, l.created_at, l.id;

-- name: ReportBatches :many
SELECT b.id AS batch_id, b.product_id, p.name AS product_name, b.roast_date, b.roasted_g, b.green_g,
       b.shrink_pct_actual, g.price_per_kg_idr,
       COALESCE(SUM(l.on_hand_delta_g), 0)::int AS on_hand_g,
       COALESCE(SUM(l.available_delta_g), 0)::int AS available_g
FROM roast_batches b
JOIN products p ON p.id = b.product_id
JOIN green_lots g ON g.id = b.green_lot_id
LEFT JOIN stock_ledger l ON l.batch_id = b.id
WHERE b.status = 'ROASTED'
GROUP BY b.id, p.name, g.price_per_kg_idr
HAVING $1::bool OR COALESCE(SUM(l.on_hand_delta_g), 0) > 0
ORDER BY b.roast_date, b.created_at, b.id;
