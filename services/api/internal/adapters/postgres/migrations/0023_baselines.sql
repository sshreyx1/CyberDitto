-- +goose Up
-- +goose StatementBegin

-- Proposed baselines and their validation in a twin (docs/adr/0024).
-- A baseline is stored already parsed and checked: plan holds the typed
-- twin settings, what was not applied and why, and the lint notes. The
-- uploaded file itself is not kept, only its SHA-256, which an approval
-- must name. Uploads wait for an approver; template selections are ready.
CREATE TABLE baselines (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name         text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 120),
    source       text NOT NULL CHECK (source IN ('templates', 'upload')),
    filename     text NOT NULL DEFAULT '',
    sha256       text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    plan         jsonb NOT NULL,
    status       text NOT NULL CHECK (status IN ('ready', 'pending_approval', 'approved')),
    created_by   uuid NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    approved_by  uuid,
    approved_at  timestamptz,
    -- An upload is only ever approved with who and when.
    CHECK ((status = 'approved') = (approved_by IS NOT NULL AND approved_at IS NOT NULL)),
    CHECK (source = 'upload' OR status = 'ready')
);
CREATE INDEX baselines_workspace_idx ON baselines (workspace_id, created_at DESC);

-- One row per run that validated a baseline; the run itself (tests,
-- verification, preflight) stays in emulation_runs.
CREATE TABLE baseline_validations (
    run_id       uuid PRIMARY KEY REFERENCES emulation_runs(id) ON DELETE CASCADE,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    baseline_id  uuid NOT NULL REFERENCES baselines(id) ON DELETE CASCADE,
    report       jsonb NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX baseline_validations_workspace_idx ON baseline_validations (workspace_id, created_at DESC);

ALTER TABLE baselines ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON baselines
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
ALTER TABLE baseline_validations ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON baseline_validations
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);

-- No DELETE: baselines and their results are part of the audit trail
-- (they go with their workspace).
GRANT SELECT, INSERT ON baselines TO cyberditto_app;
GRANT UPDATE (status, approved_by, approved_at) ON baselines TO cyberditto_app;
GRANT SELECT, INSERT ON baseline_validations TO cyberditto_app;
GRANT UPDATE (report) ON baseline_validations TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS baseline_validations;
DROP TABLE IF EXISTS baselines;
-- +goose StatementEnd
