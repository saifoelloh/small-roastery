-- +goose Up
-- DSC-08: recover must take the voucher usage back, but expiry deletes the usage row, so the order remembers the
-- voucher. SET NULL: deleting a voucher (allowed once unused) must not fail on, or erase, old orders.
ALTER TABLE orders ADD COLUMN voucher_id uuid REFERENCES vouchers (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE orders DROP COLUMN voucher_id;
