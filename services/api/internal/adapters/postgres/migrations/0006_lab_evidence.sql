-- +goose Up
-- +goose StatementBegin

-- Real lab executions carry their evidence (exit code, output, the twin's
-- Defender/process/script-block events and the classification rule that
-- used them), so an outcome can always be traced back to what was seen
-- (docs/outcome-classification.md). NULL for providers that didn't execute.
ALTER TABLE run_executions ADD COLUMN evidence jsonb;

-- The measured fidelity report behind twins.fidelity_score: every compared
-- setting (source vs twin) and the known gaps.
ALTER TABLE twins ADD COLUMN fidelity_report jsonb;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE twins DROP COLUMN IF EXISTS fidelity_report;
ALTER TABLE run_executions DROP COLUMN IF EXISTS evidence;
-- +goose StatementEnd
