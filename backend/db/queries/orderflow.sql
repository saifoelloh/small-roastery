-- name: ListDueOrders :many
-- Candidates only: expireOne re-checks status and expires_at under the order row lock.
SELECT id FROM orders
WHERE status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW') AND expires_at <= @now::timestamptz
ORDER BY expires_at, id
LIMIT @lim::int;

-- name: GetOrderCap :one
SELECT cap_date, cap_released_at FROM orders WHERE id = $1;

-- name: LockDailyCounter :exec
-- First lock of the global order (counter, products, lots, order); a missing row is fine.
SELECT cap_date FROM daily_order_counter WHERE cap_date = $1 FOR UPDATE;

-- name: LockOrderForUpdate :one
SELECT status, expires_at FROM orders WHERE id = $1 FOR UPDATE;

-- name: MarkCapReleased :one
-- Exactly-once guard for CAP-02: only the caller that flips NULL -> now gets a row.
UPDATE orders SET cap_released_at = @now::timestamptz
WHERE id = @id AND cap_released_at IS NULL
RETURNING cap_date;

-- name: DecrementDailyCounter :execrows
UPDATE daily_order_counter SET count = count - 1 WHERE cap_date = $1 AND count > 0;

-- name: GetOrder :one
SELECT * FROM orders WHERE id = $1;

-- name: ListOrderItemRoastDates :many
-- Allocation rows outlive an expiry, so orders whose stock was released are filtered out.
SELECT DISTINCT a.order_item_id, b.roast_date
FROM order_item_allocations a
JOIN order_items i ON i.id = a.order_item_id
JOIN orders o ON o.id = i.order_id
JOIN roast_batches b ON b.id = a.batch_id
WHERE i.order_id = $1 AND b.roast_date IS NOT NULL AND o.status NOT IN ('EXPIRED', 'REFUND_REQUIRED', 'REFUNDED')
ORDER BY a.order_item_id, b.roast_date;

-- name: ListOrderItems :many
SELECT * FROM order_items WHERE order_id = $1 ORDER BY name_snapshot, weight_g_snapshot, id;

-- name: GetOrderByToken :one
SELECT * FROM orders WHERE tracking_token = $1;

-- name: GetOrderIdentityByNumber :one
SELECT tracking_token, email_normalized, phone_e164 FROM orders WHERE order_number = $1;

-- name: GetShipment :one
SELECT * FROM shipments WHERE order_id = $1;

-- name: GetOrderByTokenForUpdate :one
SELECT * FROM orders WHERE tracking_token = $1 FOR UPDATE;

-- name: RecordClaim :exec
-- A new claim restarts the alert flag; extended_at stays unless this claim extended the deadline.
UPDATE orders
SET payment_claimed_at = @now::timestamptz, claim_count = claim_count + 1,
    claim_sender_name = COALESCE(sqlc.narg('sender')::text, claim_sender_name),
    claimed_transfer_at = COALESCE(sqlc.narg('transferred_at')::timestamptz, claimed_transfer_at),
    claim_alert_sent_at = NULL,
    expires_at = @expires_at::timestamptz,
    claim_extended_at = COALESCE(sqlc.narg('extended_at')::timestamptz, claim_extended_at)
WHERE id = @id;

-- name: RecordUndo :exec
UPDATE orders SET claim_undone_at = @now::timestamptz WHERE id = @id;

-- name: ListClaimAlertCandidates :many
-- Claims whose undo window ended before @cutoff (= now - claim_undo_seconds) and were not alerted yet.
SELECT id FROM orders
WHERE status = 'PAYMENT_REVIEW' AND claim_alert_sent_at IS NULL AND payment_claimed_at < @cutoff::timestamptz
ORDER BY payment_claimed_at, id
LIMIT @lim::int;

-- name: MarkClaimAlertSent :one
-- Compare-and-set: only one caller gets the row, so an alert goes out once.
UPDATE orders SET claim_alert_sent_at = @now::timestamptz
WHERE id = @id AND status = 'PAYMENT_REVIEW' AND claim_alert_sent_at IS NULL AND payment_claimed_at < @cutoff::timestamptz
RETURNING id;

-- name: AdminLockOrder :one
SELECT * FROM orders WHERE id = $1 FOR UPDATE;

-- name: SetEstShipDate :exec
UPDATE orders SET est_ship_date = @est::date WHERE id = @id;

-- name: OverrideDailySlot :one
-- Recover takes a slot on the recover day without the cap check (CAP-06); this is also the counter lock.
INSERT INTO daily_order_counter (cap_date, count) VALUES (@cap_date::date, 1)
ON CONFLICT (cap_date) DO UPDATE SET count = daily_order_counter.count + 1
RETURNING count;

-- name: MoveOrderSlot :exec
UPDATE orders SET cap_date = @cap_date::date, cap_released_at = NULL, est_ship_date = @est::date WHERE id = @id;

-- name: ListOrderItemsForStock :many
SELECT i.id, i.weight_g_snapshot, i.quantity, v.product_id
FROM order_items i JOIN product_variants v ON v.id = i.variant_id
WHERE i.order_id = $1 ORDER BY i.id;

-- name: DeleteOrderAllocations :exec
DELETE FROM order_item_allocations WHERE order_item_id IN (SELECT id FROM order_items WHERE order_id = $1);

-- name: UpsertShipment :exec
-- shipped_at is written once; editing a shipment keeps it.
INSERT INTO shipments (order_id, provider, courier, service, tracking_number, shipped_at)
VALUES (@order_id, 'MANUAL', @courier, @service, @tracking_number, @shipped_at::timestamptz)
ON CONFLICT (order_id) DO UPDATE SET courier = EXCLUDED.courier, service = EXCLUDED.service, tracking_number = EXCLUDED.tracking_number;

-- name: SetOrderAddress :exec
UPDATE orders SET address = @address WHERE id = @id;

-- name: ListShippedDue :many
SELECT o.id FROM orders o JOIN shipments s ON s.order_id = o.id
WHERE o.status = 'SHIPPED' AND s.shipped_at <= @cutoff::timestamptz
ORDER BY s.shipped_at, o.id LIMIT @lim::int;

-- name: AdminListOrders :many
SELECT o.id, o.order_number, o.status, o.customer_name, o.transfer_amount_idr, o.created_at, o.expires_at, o.payment_claimed_at,
       (SELECT count(*) FROM order_items i WHERE i.order_id = o.id)::int AS item_count
FROM orders o
WHERE (sqlc.narg('status')::text IS NULL OR o.status = sqlc.narg('status'))
  AND (sqlc.narg('amount')::bigint IS NULL OR o.transfer_amount_idr = sqlc.narg('amount'))
  AND (sqlc.narg('q')::text IS NULL
       OR o.order_number ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR o.customer_name ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR o.email ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR (sqlc.narg('phone')::text IS NOT NULL AND o.phone_e164 LIKE '%' || sqlc.narg('phone') || '%'))
ORDER BY (o.status = 'PAYMENT_REVIEW') DESC, o.created_at DESC, o.id
LIMIT @lim::int OFFSET @off::int;

-- name: AdminCountOrders :one
SELECT count(*) FROM orders o
WHERE (sqlc.narg('status')::text IS NULL OR o.status = sqlc.narg('status'))
  AND (sqlc.narg('amount')::bigint IS NULL OR o.transfer_amount_idr = sqlc.narg('amount'))
  AND (sqlc.narg('q')::text IS NULL
       OR o.order_number ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR o.customer_name ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR o.email ILIKE '%' || sqlc.narg('q') || '%' ESCAPE '\'
       OR (sqlc.narg('phone')::text IS NOT NULL AND o.phone_e164 LIKE '%' || sqlc.narg('phone') || '%'));

-- name: ListAmountDuplicates :many
-- PAY-09: other orders with the same transfer amount that are active, or expired since @since.
SELECT s.id AS for_id, d.id, d.order_number, d.status, d.created_at
FROM orders s
JOIN orders d ON d.transfer_amount_idr = s.transfer_amount_idr AND d.id <> s.id
WHERE s.id = ANY(@ids::uuid[])
  AND (d.status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW')
       OR (d.status = 'EXPIRED' AND EXISTS (
            SELECT 1 FROM order_status_logs l WHERE l.order_id = d.id AND l.to_status = 'EXPIRED' AND l.created_at >= @since::timestamptz)))
ORDER BY s.id, d.created_at, d.id;

-- name: DashboardStatusCounts :many
SELECT status, count(*)::int AS n FROM orders
WHERE status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'PAID') GROUP BY status;

-- name: DashboardLateOrders :many
-- SHP-12: unshipped paid orders whose promised ship day (Jakarta) is over; total is the uncapped count.
SELECT id, order_number, status, paid_at, est_ship_date, (count(*) OVER ())::int AS total
FROM orders
WHERE status IN ('PAID', 'PROCESSING') AND est_ship_date < @today::date
ORDER BY est_ship_date, paid_at, id
LIMIT @lim::int;
