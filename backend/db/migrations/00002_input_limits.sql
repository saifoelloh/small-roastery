-- +goose Up
-- Backstop for the limits the app enforces (CAT-13). Completeness of active products is NOT VALID so that
-- rows saved before this rule stay readable; they are checked again the next time they are updated.
ALTER TABLE products
    ADD CONSTRAINT products_name_len CHECK (char_length(name) <= 120),
    ADD CONSTRAINT products_slug_len CHECK (char_length(slug) <= 80),
    ADD CONSTRAINT products_origin_len CHECK (char_length(origin) <= 80),
    ADD CONSTRAINT products_process_len CHECK (char_length(process) <= 80),
    ADD CONSTRAINT products_roast_level_len CHECK (char_length(roast_level) <= 80),
    ADD CONSTRAINT products_tasting_notes_len CHECK (char_length(tasting_notes) <= 200),
    ADD CONSTRAINT products_brew_recipe_len CHECK (char_length(brew_recipe) <= 1000),
    ADD CONSTRAINT products_description_len CHECK (char_length(description) <= 5000),
    ADD CONSTRAINT products_rest_days_max CHECK (rest_days_hint <= 60),
    ADD CONSTRAINT products_images_max CHECK (cardinality(image_paths) <= 8),
    ADD CONSTRAINT products_active_complete CHECK (
        NOT is_active OR (btrim(origin) <> '' AND btrim(process) <> '' AND btrim(roast_level) <> '' AND btrim(tasting_notes) <> '')
    ) NOT VALID;

ALTER TABLE product_variants
    ADD CONSTRAINT product_variants_weight_max CHECK (weight_g <= 10000),
    ADD CONSTRAINT product_variants_price_max CHECK (price_idr <= 100000000);

-- +goose Down
ALTER TABLE product_variants
    DROP CONSTRAINT product_variants_price_max,
    DROP CONSTRAINT product_variants_weight_max;

ALTER TABLE products
    DROP CONSTRAINT products_active_complete,
    DROP CONSTRAINT products_images_max,
    DROP CONSTRAINT products_rest_days_max,
    DROP CONSTRAINT products_description_len,
    DROP CONSTRAINT products_brew_recipe_len,
    DROP CONSTRAINT products_tasting_notes_len,
    DROP CONSTRAINT products_roast_level_len,
    DROP CONSTRAINT products_process_len,
    DROP CONSTRAINT products_origin_len,
    DROP CONSTRAINT products_slug_len,
    DROP CONSTRAINT products_name_len;
