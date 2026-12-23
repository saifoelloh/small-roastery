-- +goose Up
-- The roast level is no longer a product attribute (CAT-01, CAT-13). Dropping the column takes products_roast_level_len
-- with it; the completeness rule is rewritten without it and stays NOT VALID, as in 00002, so old rows stay readable.
ALTER TABLE products DROP CONSTRAINT products_active_complete;
ALTER TABLE products DROP COLUMN roast_level;
ALTER TABLE products
    ADD CONSTRAINT products_active_complete CHECK (
        NOT is_active OR (btrim(origin) <> '' AND btrim(process) <> '' AND btrim(tasting_notes) <> '')
    ) NOT VALID;

-- +goose Down
-- Stored roast levels are lost; every row comes back with an empty one, so the restored rule is NOT VALID as well.
ALTER TABLE products DROP CONSTRAINT products_active_complete;
ALTER TABLE products
    ADD COLUMN roast_level text NOT NULL DEFAULT '',
    ADD CONSTRAINT products_roast_level_len CHECK (char_length(roast_level) <= 80),
    ADD CONSTRAINT products_active_complete CHECK (
        NOT is_active OR (btrim(origin) <> '' AND btrim(process) <> '' AND btrim(roast_level) <> '' AND btrim(tasting_notes) <> '')
    ) NOT VALID;
