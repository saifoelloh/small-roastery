-- +goose Up
-- ORD-05: district and city of the delivery area ("Tebet, Jakarta Selatan"), looked up from the shipping provider when the
-- order is created. '' when the lookup failed, found nothing, or the order predates this column; the public order page
-- then shows only the postal code. It follows destination_area_id and postal_code, which nothing edits after checkout.
ALTER TABLE orders ADD COLUMN area_label text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE orders DROP COLUMN area_label;
