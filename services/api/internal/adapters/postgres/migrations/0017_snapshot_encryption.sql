-- +goose Up
-- +goose StatementBegin

-- Snapshots encrypted at rest (docs/adr/0021). A row holds either the
-- plaintext document in data (no key configured, or written before keys
-- were) or the sealed form: the document under a per-snapshot data key
-- (AES-256-GCM), and that data key wrapped by the key-encryption key named
-- in key_id. Never both, never neither. sha256 stays the plaintext's hash.
-- The app role keeps SELECT and INSERT only; `migrate encrypt-snapshots`
-- and `migrate rewrap-snapshots` run as the owner.
ALTER TABLE snapshots
    ALTER COLUMN data DROP NOT NULL,
    ADD COLUMN data_ciphertext bytea,
    ADD COLUMN data_nonce      bytea,
    ADD COLUMN dek_wrapped     bytea,
    ADD COLUMN dek_nonce       bytea,
    ADD COLUMN key_id          text CHECK (key_id ~ '^[A-Za-z0-9_-]{1,32}$'),
    ADD CONSTRAINT snapshots_plain_or_sealed CHECK (
        (data IS NOT NULL AND data_ciphertext IS NULL AND data_nonce IS NULL
             AND dek_wrapped IS NULL AND dek_nonce IS NULL AND key_id IS NULL)
        OR
        (data IS NULL AND data_ciphertext IS NOT NULL AND data_nonce IS NOT NULL
             AND dek_wrapped IS NOT NULL AND dek_nonce IS NOT NULL AND key_id IS NOT NULL)
    );

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- SQL cannot decrypt (the keys never reach the database), so going down
-- refuses while any row is sealed. Run `migrate decrypt-snapshots` with the
-- keys first; it turns every sealed row back into plaintext.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM snapshots WHERE data IS NULL) THEN
        RAISE EXCEPTION 'encrypted snapshots exist; run "migrate decrypt-snapshots" with CD_SNAPSHOT_KEYS before migrating down';
    END IF;
END
$$;

ALTER TABLE snapshots
    DROP CONSTRAINT snapshots_plain_or_sealed,
    DROP COLUMN key_id,
    DROP COLUMN dek_nonce,
    DROP COLUMN dek_wrapped,
    DROP COLUMN data_nonce,
    DROP COLUMN data_ciphertext,
    ALTER COLUMN data SET NOT NULL;

-- +goose StatementEnd
