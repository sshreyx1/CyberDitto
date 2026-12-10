-- +goose Up
-- +goose StatementBegin

-- Collector output signing (docs/adr/0023-collector-output-signing.md).
-- The collector signs each snapshot with its machine's Ed25519 key. The
-- first signed snapshot of an asset pins that key (trust on first use);
-- later snapshots signed by another key are stored but flagged, because a
-- reinstalled machine and a snapshot from somewhere else look the same
-- and only a person can tell them apart. Unsigned snapshots (older
-- collectors, unelevated runs, the fake lab provider) have no row.
CREATE TABLE asset_signing_keys (
    asset_id          uuid PRIMARY KEY REFERENCES assets(id) ON DELETE CASCADE,
    workspace_id      uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    public_key        bytea NOT NULL CHECK (octet_length(public_key) = 32),
    first_snapshot_id uuid REFERENCES snapshots(id) ON DELETE SET NULL,
    created_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE snapshot_signatures (
    snapshot_id  uuid PRIMARY KEY REFERENCES snapshots(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    asset_id     uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    public_key   bytea NOT NULL CHECK (octet_length(public_key) = 32),
    status       text NOT NULL CHECK (status IN ('verified', 'key_changed')),
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX snapshot_signatures_asset_idx ON snapshot_signatures (asset_id);

ALTER TABLE asset_signing_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE snapshot_signatures ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON asset_signing_keys
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON snapshot_signatures
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
-- Append-only for the app, like snapshots: a pin is never rewritten by an
-- upload, and a recorded result never changes.
GRANT SELECT, INSERT ON asset_signing_keys, snapshot_signatures TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS snapshot_signatures;
DROP TABLE IF EXISTS asset_signing_keys;
-- +goose StatementEnd
