-- +goose Up
-- +goose StatementBegin

-- Failed sign-ins, shared by every API replica (ports.LoginThrottle).
-- key_hash is a SHA-256 of the throttled key (email, or email and client
-- address): no email or address is stored. Not tenant data, so no RLS.
CREATE TABLE auth_failures (
    key_hash  text NOT NULL,
    failed_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_failures_key_idx ON auth_failures (key_hash, failed_at);
GRANT SELECT, INSERT, DELETE ON auth_failures TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS auth_failures;
-- +goose StatementEnd
