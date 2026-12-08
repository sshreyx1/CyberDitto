-- +goose Up
-- +goose StatementBegin

-- A run can prove its fixes on the twin: run the attacks on the clean
-- twin, apply the reviewed fixes for its failed controls, re-collect and
-- re-assess, then run the same attacks again (docs/lab.md). verification
-- holds the before/after comparison; each execution records which pass it
-- belongs to.
ALTER TABLE emulation_runs ADD COLUMN verify_fixes boolean NOT NULL DEFAULT false;
ALTER TABLE emulation_runs ADD COLUMN verification jsonb;
ALTER TABLE run_executions ADD COLUMN phase text NOT NULL DEFAULT 'before'
    CHECK (phase IN ('before', 'after'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE run_executions DROP COLUMN IF EXISTS phase;
ALTER TABLE emulation_runs DROP COLUMN IF EXISTS verification;
ALTER TABLE emulation_runs DROP COLUMN IF EXISTS verify_fixes;
-- +goose StatementEnd
