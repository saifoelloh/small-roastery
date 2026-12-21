-- +goose Up
CREATE TABLE orders (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_number        text NOT NULL,
    tracking_token      text NOT NULL CHECK (char_length(tracking_token) >= 43),
    status              text NOT NULL CHECK (status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'PAID', 'PROCESSING', 'SHIPPED',
                                                        'COMPLETED', 'EXPIRED', 'REFUND_REQUIRED', 'REFUNDED')),
    customer_name       text NOT NULL CHECK (btrim(customer_name) <> ''),
    email               text NOT NULL,
    email_normalized    text NOT NULL,
    phone_e164          text NOT NULL,
    address             text NOT NULL CHECK (btrim(address) <> ''),
    destination_area_id text NOT NULL,
    postal_code         text NOT NULL,
    subtotal_idr        bigint NOT NULL CHECK (subtotal_idr >= 0),
    discount_idr        bigint NOT NULL DEFAULT 0 CHECK (discount_idr >= 0),
    shipping_cost_idr   bigint NOT NULL CHECK (shipping_cost_idr >= 0),
    unique_code         integer NOT NULL CHECK (unique_code BETWEEN 1 AND 99999),
    transfer_amount_idr bigint NOT NULL,
    total_weight_g      integer NOT NULL CHECK (total_weight_g > 0),
    shipping_snapshot   jsonb NOT NULL,
    cap_date            date NOT NULL,
    cap_released_at     timestamptz,
    expires_at          timestamptz NOT NULL,
    paid_at             timestamptz,
    idempotency_key     text NOT NULL,
    courier_class       text NOT NULL CHECK (courier_class IN ('INSTANT', 'REGULAR')),
    dest_lat            numeric(9, 6) CHECK (dest_lat BETWEEN -90 AND 90),
    dest_lng            numeric(9, 6) CHECK (dest_lng BETWEEN -180 AND 180),
    est_ship_date       date NOT NULL,
    payment_claimed_at  timestamptz,
    claim_count         integer NOT NULL DEFAULT 0 CHECK (claim_count >= 0),
    claim_sender_name   text,
    claimed_transfer_at timestamptz,
    claim_extended_at   timestamptz,
    claim_undone_at     timestamptz,
    claim_alert_sent_at timestamptz,
    created_at          timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT orders_order_number_key UNIQUE (order_number),
    CONSTRAINT orders_tracking_token_key UNIQUE (tracking_token),
    CONSTRAINT orders_idempotency_key_key UNIQUE (idempotency_key),
    CONSTRAINT orders_discount_le_subtotal CHECK (discount_idr <= subtotal_idr),
    CONSTRAINT orders_amount_sum CHECK (transfer_amount_idr = subtotal_idr - discount_idr + shipping_cost_idr + unique_code),
    CONSTRAINT orders_paid_has_paid_at CHECK (status NOT IN ('PAID', 'PROCESSING', 'SHIPPED', 'COMPLETED') OR paid_at IS NOT NULL)
);

-- PAY-02: the database, not the allocator, guarantees one active order per transfer amount.
CREATE UNIQUE INDEX uq_active_transfer_amount ON orders (transfer_amount_idr)
    WHERE status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW');
CREATE INDEX orders_expiry_idx ON orders (expires_at) WHERE status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW');
CREATE INDEX orders_transfer_amount_idx ON orders (transfer_amount_idr);
CREATE INDEX orders_status_created_idx ON orders (status, created_at DESC);
CREATE INDEX orders_email_normalized_idx ON orders (email_normalized);
CREATE INDEX orders_cap_date_idx ON orders (cap_date);

CREATE TABLE order_items (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id          uuid NOT NULL REFERENCES orders (id),
    variant_id        uuid NOT NULL REFERENCES product_variants (id),
    name_snapshot     text NOT NULL CHECK (btrim(name_snapshot) <> ''),
    weight_g_snapshot integer NOT NULL CHECK (weight_g_snapshot > 0),
    unit_price_idr    bigint NOT NULL CHECK (unit_price_idr >= 0),
    quantity          integer NOT NULL CHECK (quantity >= 1),
    line_total_idr    bigint NOT NULL,
    CONSTRAINT order_items_line_total CHECK (line_total_idr = unit_price_idr * quantity)
);
CREATE INDEX order_items_order_idx ON order_items (order_id);

CREATE TABLE order_item_allocations (
    order_item_id uuid NOT NULL REFERENCES order_items (id),
    batch_id      uuid NOT NULL REFERENCES roast_batches (id),
    grams         integer NOT NULL CHECK (grams > 0),
    PRIMARY KEY (order_item_id, batch_id)
);
CREATE INDEX order_item_allocations_batch_idx ON order_item_allocations (batch_id);

CREATE TABLE order_status_logs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    order_id    uuid NOT NULL REFERENCES orders (id),
    from_status text CHECK (from_status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'PAID', 'PROCESSING', 'SHIPPED',
                                            'COMPLETED', 'EXPIRED', 'REFUND_REQUIRED', 'REFUNDED')),
    to_status   text NOT NULL CHECK (to_status IN ('AWAITING_PAYMENT', 'PAYMENT_REVIEW', 'PAID', 'PROCESSING', 'SHIPPED',
                                                   'COMPLETED', 'EXPIRED', 'REFUND_REQUIRED', 'REFUNDED')),
    actor       text NOT NULL CHECK (actor IN ('SYSTEM', 'BUYER', 'ADMIN')),
    note        text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX order_status_logs_order_idx ON order_status_logs (order_id, id);

CREATE TABLE shipments (
    order_id        uuid PRIMARY KEY REFERENCES orders (id),
    provider        text NOT NULL CHECK (provider IN ('MANUAL', 'BITESHIP')),
    courier         text NOT NULL DEFAULT '',
    service         text NOT NULL DEFAULT '',
    tracking_number text NOT NULL DEFAULT '',
    shipped_at      timestamptz
);

CREATE TABLE daily_order_counter (
    cap_date date PRIMARY KEY,
    count    integer NOT NULL DEFAULT 0 CHECK (count >= 0)
);

-- +goose Down
DROP TABLE daily_order_counter;
DROP TABLE shipments;
DROP TABLE order_status_logs;
DROP TABLE order_item_allocations;
DROP TABLE order_items;
DROP TABLE orders;
