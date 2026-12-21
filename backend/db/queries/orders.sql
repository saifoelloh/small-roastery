-- name: InsertOrder :one
INSERT INTO orders (
    order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, idempotency_key, courier_class, dest_lat, dest_lng,
    est_ship_date, created_at)
VALUES ($1, $2, 'AWAITING_PAYMENT', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20,
        $21, $22, $23, $24)
RETURNING id, order_number, tracking_token, status, transfer_amount_idr;

-- name: GetOrderStatus :one
SELECT id, status FROM orders WHERE id = $1;

-- name: TransitionOrderStatus :one
-- Compare-and-set: no row means the order was not in from_status, so the caller must have no side effect.
UPDATE orders
SET status = @to_status::text,
    paid_at = CASE WHEN @to_status::text = 'PAID' THEN @now::timestamptz ELSE paid_at END
WHERE id = @id AND status = @from_status::text
RETURNING id, status, paid_at;

-- name: InsertOrderStatusLog :exec
INSERT INTO order_status_logs (order_id, from_status, to_status, actor, note, created_at)
VALUES (@order_id, sqlc.narg('from_status')::text, @to_status::text, @actor::text, @note::text, @created_at::timestamptz);

-- name: ListOrderStatusLogs :many
SELECT from_status, to_status, actor, note, created_at
FROM order_status_logs WHERE order_id = $1 ORDER BY id;
