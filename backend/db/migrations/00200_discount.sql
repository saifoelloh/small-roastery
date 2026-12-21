-- +goose Up
CREATE TABLE vouchers (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    code             text NOT NULL CHECK (code ~ '^[A-Z0-9_-]{3,32}$'),
    kind             text NOT NULL CHECK (kind IN ('PERCENT', 'FIXED', 'SHIPPING')),
    percent          integer CHECK (percent BETWEEN 1 AND 100),
    max_discount_idr bigint CHECK (max_discount_idr BETWEEN 1 AND 100000000),
    value_idr        bigint CHECK (value_idr BETWEEN 1 AND 100000000),
    min_spend_idr    bigint NOT NULL DEFAULT 0 CHECK (min_spend_idr BETWEEN 0 AND 1000000000),
    starts_at        timestamptz,
    ends_at          timestamptz,
    max_total_uses   integer CHECK (max_total_uses BETWEEN 1 AND 1000000),
    max_per_buyer    integer CHECK (max_per_buyer BETWEEN 1 AND 1000),
    used_count       integer NOT NULL DEFAULT 0 CHECK (used_count >= 0),
    is_active        boolean NOT NULL DEFAULT true,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT vouchers_kind_fields CHECK (
        (kind = 'PERCENT' AND percent IS NOT NULL AND value_idr IS NULL) OR
        (kind = 'FIXED' AND percent IS NULL AND value_idr IS NOT NULL AND max_discount_idr IS NULL) OR
        (kind = 'SHIPPING' AND percent IS NULL AND value_idr IS NULL)
    ),
    CONSTRAINT vouchers_period CHECK (starts_at IS NULL OR ends_at IS NULL OR starts_at < ends_at),
    CONSTRAINT vouchers_quota CHECK (max_total_uses IS NULL OR used_count <= max_total_uses)
);
CREATE UNIQUE INDEX vouchers_code_key ON vouchers (upper(code));

-- order_id has no FK on purpose: the order module adds it when the orders table exists.
CREATE TABLE voucher_usages (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    voucher_id       uuid NOT NULL REFERENCES vouchers (id),
    order_id         uuid NOT NULL,
    email_normalized text,
    phone_e164       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT voucher_usages_order_key UNIQUE (voucher_id, order_id)
);
CREATE INDEX voucher_usages_order_idx ON voucher_usages (order_id);
CREATE INDEX voucher_usages_email_idx ON voucher_usages (voucher_id, email_normalized);
CREATE INDEX voucher_usages_phone_idx ON voucher_usages (voucher_id, phone_e164);

-- +goose Down
DROP TABLE voucher_usages;
DROP TABLE vouchers;
