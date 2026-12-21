-- +goose Up
-- The buyer's free-text note from checkout (max 500, same limit as the API contract); NULL when none was given.
ALTER TABLE orders ADD COLUMN note text CHECK (char_length(note) <= 500);

-- +goose Down
ALTER TABLE orders DROP COLUMN note;
