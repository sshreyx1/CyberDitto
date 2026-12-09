-- +goose Up
-- +goose StatementBegin

-- Durable background work (docs/adr/0019). Twin builds and attack runs are
-- rows here instead of goroutines tied to one API process, so any number of
-- API replicas can take requests and any worker can do the work. A worker
-- holds a job by lease; a lease that runs out means the worker died, and
-- the next worker to claim the job recovers it safely (a run's twin is
-- reverted and the run marked aborted: an attack is never re-run on its
-- own).
CREATE TABLE jobs (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind IN ('twin.build', 'emulation.run')),
    subject_id       uuid NOT NULL,
    actor_id         uuid,
    state            text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued', 'running', 'done', 'failed')),
    attempts         integer NOT NULL DEFAULT 0,
    cancel_requested boolean NOT NULL DEFAULT false,
    lease_owner      text,
    lease_until      timestamptz,
    last_error       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX jobs_subject_idx ON jobs (kind, subject_id);
CREATE INDEX jobs_open_idx ON jobs (created_at) WHERE state IN ('queued', 'running');

-- Request paths see and touch only their own workspace's jobs.
ALTER TABLE jobs ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON jobs
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
GRANT SELECT, INSERT ON jobs TO cyberditto_app;
GRANT UPDATE (cancel_requested, updated_at) ON jobs TO cyberditto_app;

-- Workers claim across workspaces, so claiming, renewing and finishing go
-- through these functions only. They run as the table owner, take no
-- tenant data, and a lease can only be renewed or finished by the random
-- owner token that claimed it.
CREATE FUNCTION cd_claim_job(p_owner text, p_lease_seconds integer)
RETURNS TABLE (id uuid, workspace_id uuid, kind text, subject_id uuid, actor_id uuid, attempts integer)
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE jobs j
       SET state = 'running', lease_owner = p_owner,
           lease_until = now() + make_interval(secs => p_lease_seconds),
           attempts = j.attempts + 1, updated_at = now()
     WHERE j.id = (
           SELECT c.id FROM jobs c
            WHERE c.state = 'queued' OR (c.state = 'running' AND c.lease_until < now())
            ORDER BY c.created_at
            FOR UPDATE SKIP LOCKED
            LIMIT 1)
    RETURNING j.id, j.workspace_id, j.kind, j.subject_id, j.actor_id, j.attempts;
$$;

-- 'ok', 'cancel' (someone asked to stop it) or 'lost' (the lease is gone).
CREATE FUNCTION cd_renew_job(p_id uuid, p_owner text, p_lease_seconds integer)
RETURNS text
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    WITH renewed AS (
        UPDATE jobs SET lease_until = now() + make_interval(secs => p_lease_seconds), updated_at = now()
         WHERE id = p_id AND lease_owner = p_owner AND state = 'running'
        RETURNING cancel_requested)
    SELECT COALESCE((SELECT CASE WHEN cancel_requested THEN 'cancel' ELSE 'ok' END FROM renewed), 'lost');
$$;

CREATE FUNCTION cd_finish_job(p_id uuid, p_owner text, p_error text)
RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE jobs
       SET state = CASE WHEN p_error IS NULL OR p_error = '' THEN 'done' ELSE 'failed' END,
           last_error = NULLIF(left(p_error, 2000), ''), lease_owner = NULL, lease_until = NULL, updated_at = now()
     WHERE id = p_id AND lease_owner = p_owner;
$$;

REVOKE ALL ON FUNCTION cd_claim_job(text, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_renew_job(uuid, text, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_finish_job(uuid, text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cd_claim_job(text, integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_renew_job(uuid, text, integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_finish_job(uuid, text, text) TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS cd_finish_job(uuid, text, text);
DROP FUNCTION IF EXISTS cd_renew_job(uuid, text, integer);
DROP FUNCTION IF EXISTS cd_claim_job(text, integer);
DROP TABLE IF EXISTS jobs;
-- +goose StatementEnd
