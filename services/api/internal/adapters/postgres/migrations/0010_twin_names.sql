-- +goose Up
-- +goose StatementBegin

-- Twins get a readable name ("<asset> · twin 2" by default, editable), so
-- they can be told apart and linked back to the machine they copy.
ALTER TABLE twins ADD COLUMN name text NOT NULL DEFAULT ''
    CHECK (char_length(name) <= 80);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE twins DROP COLUMN IF EXISTS name;
-- +goose StatementEnd
