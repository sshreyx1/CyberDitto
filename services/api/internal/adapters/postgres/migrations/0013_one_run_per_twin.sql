-- +goose Up
-- +goose StatementBegin

-- One twin runs one emulation run at a time. A second run's tests, and the
-- revert that ends it, would land in the middle of the first run and corrupt
-- its outcomes. Enforced here, not only in Go, so two API replicas starting
-- runs at the same moment cannot both win.
--
-- A run left "running" by a crash would block its twin for good, so any
-- duplicates already present are closed first: the newest stays.
UPDATE emulation_runs r
SET status = 'aborted', detail = 'aborted: superseded by a newer run on the same twin', finished_at = now()
WHERE r.status = 'running'
  AND EXISTS (
    SELECT 1 FROM emulation_runs n
    WHERE n.twin_id = r.twin_id AND n.status = 'running' AND n.created_at > r.created_at
  );

CREATE UNIQUE INDEX emulation_runs_one_running_per_twin ON emulation_runs (twin_id) WHERE status = 'running';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS emulation_runs_one_running_per_twin;
-- +goose StatementEnd
