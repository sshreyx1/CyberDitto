-- name: CreateAsset :one
INSERT INTO assets (workspace_id, name) VALUES ($1, $2) RETURNING *;

-- name: ListAssets :many
SELECT * FROM assets WHERE workspace_id = $1 ORDER BY created_at DESC;

-- name: GetAsset :one
SELECT * FROM assets WHERE id = $1 AND workspace_id = $2;

-- name: CreateSnapshot :one
-- The id is chosen by the caller: it is part of the ciphertext's associated
-- data, so it must be known before the row is written (docs/adr/0021).
-- Either data or the sealed columns are set, never both.
INSERT INTO snapshots (id, workspace_id, asset_id, version, data, sha256,
                       data_ciphertext, data_nonce, dek_wrapped, dek_nonce, key_id)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING id, workspace_id, asset_id, version, sha256, created_at;

-- name: NextSnapshotVersion :one
SELECT (coalesce(max(version), 0) + 1)::integer FROM snapshots WHERE asset_id = $1;

-- name: ListSnapshotSummariesForAsset :many
SELECT id, workspace_id, asset_id, version, sha256, created_at
FROM snapshots WHERE asset_id = $1 AND workspace_id = $2 ORDER BY version DESC;

-- name: GetSnapshot :one
SELECT * FROM snapshots WHERE id = $1 AND workspace_id = $2;
