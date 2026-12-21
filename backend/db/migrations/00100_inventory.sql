-- +goose Up
CREATE TABLE green_lots (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    supplier         text NOT NULL CHECK (btrim(supplier) <> '' AND char_length(supplier) <= 120),
    weight_g         integer NOT NULL CHECK (weight_g BETWEEN 1 AND 10000000),
    price_per_kg_idr bigint NOT NULL CHECK (price_per_kg_idr BETWEEN 1 AND 100000000),
    received_at      date NOT NULL,
    note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500),
    created_at       timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE roast_batches (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    green_lot_id       uuid NOT NULL REFERENCES green_lots (id),
    product_id         uuid NOT NULL REFERENCES products (id),
    status             text NOT NULL CHECK (status IN ('PLANNED', 'ROASTED', 'CANCELLED')),
    green_g            integer NOT NULL CHECK (green_g BETWEEN 1 AND 1000000),
    expected_roasted_g integer NOT NULL CHECK (expected_roasted_g >= 0),
    roasted_g          integer CHECK (roasted_g BETWEEN 1 AND 1000000),
    shrink_pct_actual  numeric(5, 2) CHECK (shrink_pct_actual BETWEEN 0 AND 100),
    roast_date         date,
    profile            text NOT NULL DEFAULT '' CHECK (char_length(profile) <= 120),
    planned_for        date NOT NULL,
    created_at         timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT roast_batches_roasted_le_green CHECK (roasted_g <= green_g),
    CONSTRAINT roast_batches_roasted_complete CHECK (
        status <> 'ROASTED' OR (roasted_g IS NOT NULL AND roast_date IS NOT NULL AND shrink_pct_actual IS NOT NULL)
    )
);
CREATE INDEX roast_batches_lot_idx ON roast_batches (green_lot_id);
CREATE INDEX roast_batches_product_idx ON roast_batches (product_id, roast_date);

CREATE TABLE stock_ledger (
    id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    batch_id         uuid NOT NULL REFERENCES roast_batches (id),
    order_id         uuid, -- FK is added by the order module
    kind             text NOT NULL CHECK (kind IN ('roast_in', 'reserve', 'release', 'sold', 'adjustment')),
    available_delta_g integer NOT NULL,
    on_hand_delta_g  integer NOT NULL,
    note             text NOT NULL DEFAULT '' CHECK (char_length(note) <= 300),
    created_at       timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT stock_ledger_shape CHECK (
        CASE kind
            WHEN 'roast_in'   THEN available_delta_g > 0 AND on_hand_delta_g = available_delta_g AND order_id IS NULL
            WHEN 'reserve'    THEN available_delta_g < 0 AND on_hand_delta_g = 0 AND order_id IS NOT NULL
            WHEN 'release'    THEN available_delta_g > 0 AND on_hand_delta_g = 0 AND order_id IS NOT NULL
            WHEN 'sold'       THEN available_delta_g = 0 AND on_hand_delta_g < 0 AND order_id IS NOT NULL
            WHEN 'adjustment' THEN available_delta_g <> 0 AND on_hand_delta_g = available_delta_g
                                   AND order_id IS NULL AND char_length(btrim(note)) >= 3
        END
    )
);
CREATE INDEX stock_ledger_batch_idx ON stock_ledger (batch_id);
CREATE INDEX stock_ledger_order_idx ON stock_ledger (order_id) WHERE order_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION stock_ledger_append_only() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'stock_ledger is append-only' USING ERRCODE = 'restrict_violation';
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER stock_ledger_no_update_delete BEFORE UPDATE OR DELETE ON stock_ledger
    FOR EACH ROW EXECUTE FUNCTION stock_ledger_append_only();
CREATE TRIGGER stock_ledger_no_truncate BEFORE TRUNCATE ON stock_ledger
    FOR EACH STATEMENT EXECUTE FUNCTION stock_ledger_append_only();

-- +goose Down
DROP TABLE stock_ledger;
DROP FUNCTION stock_ledger_append_only();
DROP TABLE roast_batches;
DROP TABLE green_lots;
