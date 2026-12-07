-- +goose Up
-- Idle timeout for browser sessions (ASVS V3.3.2; docs/security-assessment.md
-- F3). last_seen_at moves forward at most once a minute per session, so a
-- busy console does not write on every request.
ALTER TABLE sessions ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT now();

-- +goose Down
ALTER TABLE sessions DROP COLUMN last_seen_at;
