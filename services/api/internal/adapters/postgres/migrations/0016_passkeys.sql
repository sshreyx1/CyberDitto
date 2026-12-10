-- +goose Up
-- +goose StatementBegin

-- Passkeys (WebAuthn credentials, ADR 0022). Like sessions they belong to
-- a user, not a workspace, so there is no RLS: every query is keyed by
-- the signed-in user's id or by the credential id an authenticator sent.
-- Only public keys are stored; the private keys never leave the
-- authenticators.
CREATE TABLE user_passkeys (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name               text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
    credential_id      bytea NOT NULL UNIQUE CHECK (octet_length(credential_id) BETWEEN 1 AND 1023),
    public_key         bytea NOT NULL CHECK (octet_length(public_key) > 0),
    -- WebAuthn's signature counter is an unsigned 32-bit number.
    sign_count         bigint NOT NULL DEFAULT 0 CHECK (sign_count BETWEEN 0 AND 4294967295),
    aaguid             bytea,
    transports         text[] NOT NULL DEFAULT '{}',
    -- The authenticator-data flag byte (user verified, backup eligible,
    -- backup state); backup eligibility must match at every sign-in.
    flags              smallint NOT NULL DEFAULT 0 CHECK (flags BETWEEN 0 AND 255),
    attestation_format text NOT NULL DEFAULT 'none',
    created_at         timestamptz NOT NULL DEFAULT now(),
    last_used_at       timestamptz
);
CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id, created_at);
GRANT SELECT, INSERT, DELETE ON user_passkeys TO cyberditto_app;
-- A sign-in only advances the counter, the flags and last use.
GRANT UPDATE (sign_count, flags, last_used_at) ON user_passkeys TO cyberditto_app;

-- A begun registration or sign-in, finished at most once (deleted when
-- taken) before it expires. Keyed by a SHA-256 of the challenge, so a
-- database read does not hand out live challenges. A sign-in names no
-- user until the passkey does, so only registrations carry user_id.
CREATE TABLE passkey_ceremonies (
    challenge_hash text PRIMARY KEY,
    kind           text NOT NULL CHECK (kind IN ('register', 'login')),
    user_id        uuid REFERENCES users(id) ON DELETE CASCADE,
    state          bytea NOT NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    expires_at     timestamptz NOT NULL,
    CHECK ((kind = 'register') = (user_id IS NOT NULL))
);
CREATE INDEX passkey_ceremonies_expiry_idx ON passkey_ceremonies (expires_at);
GRANT SELECT, INSERT, DELETE ON passkey_ceremonies TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS passkey_ceremonies;
DROP TABLE IF EXISTS user_passkeys;
-- +goose StatementEnd
