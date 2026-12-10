-- +goose Up
-- +goose StatementBegin

-- Continuous validation (docs/adr/0026, research-attack-validation item 6).
--
-- scan_schedules: a machine's read-only re-collection schedule. The server
-- queues an ordinary "Scan this PC" request (scan_requests, 0014) when one
-- is due; the collector stays read-only and is started exactly as a click
-- would start it.
CREATE TABLE scan_schedules (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    asset_id      uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    cadence       text NOT NULL CHECK (cadence IN ('daily', 'weekly')),
    -- 0 = Sunday ... 6 = Saturday; only for weekly.
    weekday       smallint CHECK (weekday BETWEEN 0 AND 6),
    minute_of_day smallint NOT NULL CHECK (minute_of_day BETWEEN 0 AND 1439),
    timezone      text NOT NULL DEFAULT 'UTC' CHECK (length(timezone) BETWEEN 1 AND 64),
    enabled       boolean NOT NULL DEFAULT true,
    next_run_at   timestamptz NOT NULL,
    last_run_at   timestamptz,
    -- What happened the last time it was due: "queued", or why not.
    last_result   text NOT NULL DEFAULT '' CHECK (length(last_result) <= 500),
    claimed_until timestamptz,
    created_by    uuid NOT NULL REFERENCES users(id),
    updated_by    uuid NOT NULL REFERENCES users(id),
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now(),
    CHECK ((cadence = 'weekly') = (weekday IS NOT NULL))
);
CREATE UNIQUE INDEX scan_schedules_asset_idx ON scan_schedules (asset_id);
CREATE INDEX scan_schedules_due_idx ON scan_schedules (next_run_at) WHERE enabled;

-- scheduled_scans: each scan a schedule queued, and what the server made
-- of it once it finished (no change, regression alerted, re-test started).
CREATE TABLE scheduled_scans (
    scan_request_id uuid PRIMARY KEY REFERENCES scan_requests(id) ON DELETE CASCADE,
    workspace_id    uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    schedule_id     uuid REFERENCES scan_schedules(id) ON DELETE SET NULL,
    asset_id        uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    created_at      timestamptz NOT NULL DEFAULT now(),
    checked_at      timestamptz,
    outcome         text CHECK (outcome IN ('scan_failed', 'no_change', 'regressed', 'undone_alert', 'retest_started', 'retest_refused', 'not_comparable')),
    detail          text,
    undone_controls text[] NOT NULL DEFAULT '{}',
    run_id          uuid REFERENCES emulation_runs(id) ON DELETE SET NULL,
    claimed_until   timestamptz
);
CREATE INDEX scheduled_scans_asset_idx ON scheduled_scans (asset_id, created_at DESC);
CREATE INDEX scheduled_scans_unchecked_idx ON scheduled_scans (created_at) WHERE checked_at IS NULL;

-- standing_authorisations: an approver's signed, bounded, revocable
-- permission for the server to re-run the proving tests of named proven
-- fixes on one twin. The tests are pinned when it is signed; the server
-- never widens them. It expires within 90 days of signing.
CREATE TABLE standing_authorisations (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id       uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    asset_id           uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    twin_id            uuid NOT NULL REFERENCES twins(id) ON DELETE CASCADE,
    control_ids        text[] NOT NULL CHECK (cardinality(control_ids) BETWEEN 1 AND 50),
    test_guids         text[] NOT NULL CHECK (cardinality(test_guids) BETWEEN 1 AND 25),
    max_runs           smallint NOT NULL CHECK (max_runs BETWEEN 1 AND 10),
    period             text NOT NULL CHECK (period IN ('day', 'week')),
    validate_every     text CHECK (validate_every IN ('day', 'week')),
    next_validation_at timestamptz,
    statement          text NOT NULL,
    note               text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
    created_by         uuid NOT NULL REFERENCES users(id),
    created_at         timestamptz NOT NULL DEFAULT now(),
    expires_at         timestamptz NOT NULL,
    revoked_at         timestamptz,
    revoked_by         uuid REFERENCES users(id),
    CHECK (expires_at > created_at AND expires_at <= created_at + interval '90 days'),
    CHECK ((validate_every IS NULL) = (next_validation_at IS NULL))
);
CREATE INDEX standing_authorisations_asset_idx ON standing_authorisations (asset_id, created_at DESC);
CREATE INDEX standing_authorisations_due_idx ON standing_authorisations (next_validation_at)
    WHERE revoked_at IS NULL AND validate_every IS NOT NULL;

-- standing_runs: every run the server started under an authorisation (or
-- tried to: a reservation counts against the limit even if the run was
-- then refused, so a failing preflight can't be retried in a loop).
CREATE TABLE standing_runs (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    authorisation_id uuid NOT NULL REFERENCES standing_authorisations(id) ON DELETE CASCADE,
    reason           text NOT NULL CHECK (reason IN ('regression', 'keep_validating')),
    control_ids      text[] NOT NULL DEFAULT '{}',
    run_id           uuid REFERENCES emulation_runs(id) ON DELETE SET NULL,
    detail           text NOT NULL DEFAULT '',
    created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX standing_runs_auth_idx ON standing_runs (authorisation_id, created_at DESC);

ALTER TABLE scan_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE scheduled_scans ENABLE ROW LEVEL SECURITY;
ALTER TABLE standing_authorisations ENABLE ROW LEVEL SECURITY;
ALTER TABLE standing_runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON scan_schedules
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON scheduled_scans
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON standing_authorisations
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
CREATE POLICY workspace_isolation ON standing_runs
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);

GRANT SELECT, INSERT, DELETE ON scan_schedules TO cyberditto_app;
GRANT UPDATE (cadence, weekday, minute_of_day, timezone, enabled, next_run_at, last_run_at, last_result, claimed_until, updated_by, updated_at)
    ON scan_schedules TO cyberditto_app;
GRANT SELECT, INSERT ON scheduled_scans TO cyberditto_app;
GRANT UPDATE (checked_at, outcome, detail, undone_controls, run_id, claimed_until) ON scheduled_scans TO cyberditto_app;
-- An authorisation's scope is fixed once signed: only revocation (and the
-- validation clock) can change.
GRANT SELECT, INSERT ON standing_authorisations TO cyberditto_app;
GRANT UPDATE (revoked_at, revoked_by, next_validation_at) ON standing_authorisations TO cyberditto_app;
GRANT SELECT, INSERT ON standing_runs TO cyberditto_app;
GRANT UPDATE (run_id, detail) ON standing_runs TO cyberditto_app;

-- The scheduler serves every workspace, like the job and scan queues, so
-- finding due work goes through these functions only. Each returns ids
-- and workspace ids, nothing else, and takes a short claim so two API
-- replicas never act on the same row; the work itself then runs in that
-- workspace's own row-level-security context.
CREATE FUNCTION cd_claim_due_scan_schedules(p_lease_seconds integer, p_limit integer)
RETURNS TABLE (id uuid, workspace_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE scan_schedules s
       SET claimed_until = now() + make_interval(secs => p_lease_seconds)
     WHERE s.id IN (
           SELECT c.id FROM scan_schedules c
            WHERE c.enabled AND c.next_run_at <= now()
              AND (c.claimed_until IS NULL OR c.claimed_until < now())
            ORDER BY c.next_run_at
            FOR UPDATE SKIP LOCKED
            LIMIT p_limit)
    RETURNING s.id, s.workspace_id;
$$;

-- Scheduled scans that have finished (succeeded or failed) and have not
-- been checked for undone proven fixes yet.
CREATE FUNCTION cd_claim_finished_scheduled_scans(p_lease_seconds integer, p_limit integer)
RETURNS TABLE (scan_request_id uuid, workspace_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE scheduled_scans s
       SET claimed_until = now() + make_interval(secs => p_lease_seconds)
     WHERE s.scan_request_id IN (
           SELECT c.scan_request_id FROM scheduled_scans c
             JOIN scan_requests r ON r.id = c.scan_request_id
            WHERE c.checked_at IS NULL AND r.status IN ('succeeded', 'failed')
              AND (c.claimed_until IS NULL OR c.claimed_until < now())
            ORDER BY c.created_at
            FOR UPDATE OF c SKIP LOCKED
            LIMIT p_limit)
    RETURNING s.scan_request_id, s.workspace_id;
$$;

-- Active authorisations whose "keep validating" re-run is due. The clock
-- is moved on here, before any run starts, so a failure never makes the
-- server try again sooner than the approver allowed.
CREATE FUNCTION cd_claim_due_validations(p_limit integer)
RETURNS TABLE (id uuid, workspace_id uuid)
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE standing_authorisations a
       SET next_validation_at = now() + CASE a.validate_every WHEN 'day' THEN interval '1 day' ELSE interval '7 days' END
     WHERE a.id IN (
           SELECT c.id FROM standing_authorisations c
            WHERE c.revoked_at IS NULL AND c.expires_at > now()
              AND c.validate_every IS NOT NULL AND c.next_validation_at <= now()
            ORDER BY c.next_validation_at
            FOR UPDATE SKIP LOCKED
            LIMIT p_limit)
    RETURNING a.id, a.workspace_id;
$$;

REVOKE ALL ON FUNCTION cd_claim_due_scan_schedules(integer, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_claim_finished_scheduled_scans(integer, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_claim_due_validations(integer) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cd_claim_due_scan_schedules(integer, integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_claim_finished_scheduled_scans(integer, integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_claim_due_validations(integer) TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS cd_claim_due_validations(integer);
DROP FUNCTION IF EXISTS cd_claim_finished_scheduled_scans(integer, integer);
DROP FUNCTION IF EXISTS cd_claim_due_scan_schedules(integer, integer);
DROP TABLE IF EXISTS standing_runs;
DROP TABLE IF EXISTS standing_authorisations;
DROP TABLE IF EXISTS scheduled_scans;
DROP TABLE IF EXISTS scan_schedules;
-- +goose StatementEnd
