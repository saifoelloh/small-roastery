-- +goose Up
-- Deferred on purpose: createOrder reserves stock and takes the voucher before it can insert the order
-- (the unique code, hence the order row, depends on the final price), so the check runs at COMMIT.
ALTER TABLE voucher_usages
    ADD CONSTRAINT voucher_usages_order_fk FOREIGN KEY (order_id) REFERENCES orders (id) DEFERRABLE INITIALLY DEFERRED;
ALTER TABLE stock_ledger
    ADD CONSTRAINT stock_ledger_order_fk FOREIGN KEY (order_id) REFERENCES orders (id) DEFERRABLE INITIALLY DEFERRED;

-- +goose Down
ALTER TABLE stock_ledger DROP CONSTRAINT stock_ledger_order_fk;
ALTER TABLE voucher_usages DROP CONSTRAINT voucher_usages_order_fk;
