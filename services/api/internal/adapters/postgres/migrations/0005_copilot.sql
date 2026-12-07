-- +goose Up
-- +goose StatementBegin

-- Ditto Copilot (docs/MASTER_PLAN.md §7, docs/adr/0015). Threads are
-- private to their user (enforced in the app layer) and isolated per
-- workspace by RLS like every other workspace table.
CREATE TABLE copilot_threads (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title         text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 80),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX copilot_threads_user_idx ON copilot_threads (workspace_id, user_id, updated_at DESC);

-- Every turn is stored with what produced it — intent, evidence, tool
-- trace, model and token counts — so an answer can be audited later
-- (§7.4 "Auditability"). Messages are never edited.
CREATE TABLE copilot_messages (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    thread_id          uuid NOT NULL REFERENCES copilot_threads(id) ON DELETE CASCADE,
    role               text NOT NULL CHECK (role IN ('user', 'assistant')),
    content            text NOT NULL,
    intent             text NOT NULL DEFAULT '',
    confidence         double precision NOT NULL DEFAULT 0,
    evidence           jsonb NOT NULL DEFAULT '[]',
    tool_trace         jsonb NOT NULL DEFAULT '[]',
    meta               jsonb NOT NULL DEFAULT '{}',
    model              text NOT NULL DEFAULT '',
    prompt_tokens      integer NOT NULL DEFAULT 0 CHECK (prompt_tokens >= 0),
    completion_tokens  integer NOT NULL DEFAULT 0 CHECK (completion_tokens >= 0),
    created_at         timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX copilot_messages_thread_idx ON copilot_messages (thread_id, created_at);
CREATE INDEX copilot_messages_usage_idx ON copilot_messages (workspace_id, created_at);

-- A run the Copilot proposed. Creating one never starts anything; the
-- approve endpoint (approver + acknowledgement) does, and links the run.
CREATE TABLE copilot_approvals (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id   uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    thread_id      uuid NOT NULL REFERENCES copilot_threads(id) ON DELETE CASCADE,
    message_id     uuid NOT NULL REFERENCES copilot_messages(id) ON DELETE CASCADE,
    requested_by   uuid REFERENCES users(id) ON DELETE SET NULL,
    status         text NOT NULL CHECK (status IN ('pending', 'approved', 'denied')),
    proposal       jsonb NOT NULL,
    decided_by     uuid REFERENCES users(id) ON DELETE SET NULL,
    decided_at     timestamptz,
    decision_note  text NOT NULL DEFAULT '',
    run_id         uuid REFERENCES emulation_runs(id) ON DELETE SET NULL,
    created_at     timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'pending') = (decided_at IS NULL)),
    CHECK (run_id IS NULL OR status = 'approved')
);
CREATE INDEX copilot_approvals_thread_idx ON copilot_approvals (thread_id, created_at);

ALTER TABLE copilot_threads   ENABLE ROW LEVEL SECURITY;
ALTER TABLE copilot_messages  ENABLE ROW LEVEL SECURITY;
ALTER TABLE copilot_approvals ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON copilot_threads
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON copilot_messages
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON copilot_approvals
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);

GRANT SELECT, INSERT, UPDATE ON copilot_threads TO cyberditto_app;
GRANT SELECT, INSERT ON copilot_messages TO cyberditto_app;
GRANT SELECT, INSERT, UPDATE ON copilot_approvals TO cyberditto_app;

-- Read-only API tokens for non-browser clients (the MCP server). Like
-- sessions, only a hash is stored and lookup by hash happens before the
-- workspace is known, so this is an identity table without RLS; the app
-- intersects the token's scope with its owner's current membership on
-- every request.
CREATE TABLE api_tokens (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 80),
    token_hash    text NOT NULL UNIQUE,
    scope         text NOT NULL CHECK (scope IN ('read')),
    created_at    timestamptz NOT NULL DEFAULT now(),
    expires_at    timestamptz NOT NULL,
    last_used_at  timestamptz,
    revoked_at    timestamptz
);
CREATE INDEX api_tokens_user_idx ON api_tokens (user_id, created_at DESC);

GRANT SELECT, INSERT, UPDATE ON api_tokens TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS api_tokens;
DROP TABLE IF EXISTS copilot_approvals;
DROP TABLE IF EXISTS copilot_messages;
DROP TABLE IF EXISTS copilot_threads;
-- +goose StatementEnd
