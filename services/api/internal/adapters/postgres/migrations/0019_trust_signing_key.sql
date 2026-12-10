-- +goose Up
-- +goose StatementBegin

-- Trusting a machine's new collector key (docs/adr/0023). A reinstalled
-- machine makes a new key, and every later snapshot is flagged as signed
-- by a different key until an owner or admin trusts it. Trusting replaces
-- the pin; the recorded per-snapshot results stay append-only, and a
-- flagged snapshot whose key is the pinned one reads as verified. Every
-- trust is in the audit log with both key fingerprints.
ALTER TABLE asset_signing_keys
    ADD COLUMN trusted_by uuid REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN trusted_at timestamptz;
GRANT UPDATE (public_key, trusted_by, trusted_at) ON asset_signing_keys TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
REVOKE UPDATE (public_key, trusted_by, trusted_at) ON asset_signing_keys FROM cyberditto_app;
ALTER TABLE asset_signing_keys DROP COLUMN trusted_at, DROP COLUMN trusted_by;
-- +goose StatementEnd
