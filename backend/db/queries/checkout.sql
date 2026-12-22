-- name: LockIdempotencyKey :exec
-- Serialises concurrent creates with one Idempotency-Key until commit; taken before any other checkout lock.
SELECT pg_advisory_xact_lock(hashtextextended('checkout:' || @key::text, 0));

-- name: GetOrderByIdempotencyKey :one
SELECT id, order_number, tracking_token, status, subtotal_idr, discount_idr, shipping_cost_idr, unique_code,
       transfer_amount_idr, expires_at, est_ship_date, request_hash
FROM orders WHERE idempotency_key = $1;

-- name: TakeDailySlot :one
-- CAP-02/05: one guarded upsert. No row means the day is full (or the cap is below 1).
INSERT INTO daily_order_counter (cap_date, count)
SELECT @cap_date::date, 1 WHERE @cap::int >= 1
ON CONFLICT (cap_date) DO UPDATE SET count = daily_order_counter.count + 1
WHERE daily_order_counter.count < @cap::int
RETURNING count;

-- name: DailyCount :one
SELECT COALESCE((SELECT count FROM daily_order_counter WHERE cap_date = $1), 0)::int;

-- name: CheckoutVariants :many
SELECT v.id AS variant_id, v.product_id, v.weight_g, v.price_idr, v.is_active AS variant_active,
       p.name AS product_name, p.is_active AS product_active, p.is_archived
FROM product_variants v JOIN products p ON p.id = v.product_id
WHERE v.id = ANY(@ids::uuid[]);

-- name: CreateCheckoutOrder :one
INSERT INTO orders (
    id, order_number, tracking_token, status, customer_name, email, email_normalized, phone_e164, address,
    destination_area_id, postal_code, subtotal_idr, discount_idr, shipping_cost_idr, unique_code, transfer_amount_idr,
    total_weight_g, shipping_snapshot, cap_date, expires_at, idempotency_key, courier_class, dest_lat, dest_lng,
    est_ship_date, request_hash, created_at, voucher_id, note, area_label)
VALUES (@id, @order_number, @tracking_token, 'AWAITING_PAYMENT', @customer_name, @email, @email_normalized, @phone_e164,
        @address, @destination_area_id, @postal_code, @subtotal_idr, @discount_idr, @shipping_cost_idr, @unique_code,
        @transfer_amount_idr, @total_weight_g, @shipping_snapshot, @cap_date, @expires_at, @idempotency_key,
        @courier_class, @dest_lat, @dest_lng, @est_ship_date, @request_hash, @created_at, sqlc.narg('voucher_id'), sqlc.narg('note'),
        @area_label)
RETURNING id;

-- name: InsertOrderItem :one
INSERT INTO order_items (order_id, variant_id, name_snapshot, weight_g_snapshot, unit_price_idr, quantity, line_total_idr)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id;

-- name: InsertOrderAllocation :exec
INSERT INTO order_item_allocations (order_item_id, batch_id, grams) VALUES ($1, $2, $3);

-- name: BatchRoastDates :many
SELECT id, roast_date FROM roast_batches WHERE id = ANY(@ids::uuid[]);
