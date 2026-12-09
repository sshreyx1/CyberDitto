-- +goose Up
-- +goose StatementBegin

-- "Scan this PC" as durable background work. Clicking the button stores a
-- request; whatever can scan the PC the server runs for (the API itself on
-- Windows, or the CyberDitto helper on the PC when the API runs in a
-- container) claims it, scans after the person there approves Windows'
-- prompt, and finishes it. The request outlives the page that started it,
-- so leaving the page never stops a scan, and every page can show its
-- progress.
CREATE TABLE scan_requests (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    asset_id      uuid NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
    requested_by  uuid NOT NULL,
    status        text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'succeeded', 'failed')),
    detail        text,
    snapshot_id   uuid REFERENCES snapshots(id) ON DELETE SET NULL,
    assessment_id uuid,
    score         numeric,
    claimed_by    text,
    claimed_until timestamptz,
    created_at    timestamptz NOT NULL DEFAULT now(),
    started_at    timestamptz,
    finished_at   timestamptz
);
-- One open scan per machine: a second click joins the first.
CREATE UNIQUE INDEX scan_requests_one_open_per_asset ON scan_requests (asset_id) WHERE status IN ('queued', 'running');
CREATE INDEX scan_requests_queue_idx ON scan_requests (created_at) WHERE status IN ('queued', 'running');
CREATE INDEX scan_requests_asset_idx ON scan_requests (asset_id, created_at DESC);

ALTER TABLE scan_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON scan_requests
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
GRANT SELECT, INSERT ON scan_requests TO cyberditto_app;

-- When something able to scan last asked for work: the console offers a
-- one-click scan only while it is around.
CREATE TABLE scan_helper_seen (
    id      integer PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    seen_at timestamptz NOT NULL
);

-- Scanners serve every workspace on this server (they scan the server's
-- own PC), so claiming and finishing go through these functions only,
-- like the job queue's. A request can only be finished by the random
-- owner that claimed it.
CREATE FUNCTION cd_claim_scan(p_owner text, p_lease_seconds integer)
RETURNS TABLE (id uuid, workspace_id uuid, asset_id uuid, requested_by uuid)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
#variable_conflict use_column
BEGIN
    INSERT INTO scan_helper_seen (id, seen_at) VALUES (1, now())
        ON CONFLICT (id) DO UPDATE SET seen_at = now();
    -- A scanner that stopped mid-scan never re-prompts on its own: the
    -- request fails and the person can start another.
    UPDATE scan_requests s
       SET status = 'failed', detail = 'the scan stopped before it finished (the PC or the helper may have restarted)',
           finished_at = now(), claimed_by = NULL, claimed_until = NULL
     WHERE s.status = 'running' AND s.claimed_until < now();
    RETURN QUERY
    UPDATE scan_requests r
       SET status = 'running', claimed_by = p_owner, started_at = now(),
           claimed_until = now() + make_interval(secs => p_lease_seconds)
     WHERE r.id = (
           SELECT c.id FROM scan_requests c
            WHERE c.status = 'queued'
            ORDER BY c.created_at
            FOR UPDATE SKIP LOCKED
            LIMIT 1)
    RETURNING r.id, r.workspace_id, r.asset_id, r.requested_by;
END;
$$;

CREATE FUNCTION cd_finish_scan(p_id uuid, p_owner text, p_error text, p_snapshot uuid, p_assessment uuid, p_score numeric)
RETURNS boolean
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    WITH done AS (
        UPDATE scan_requests
           SET status = CASE WHEN p_error IS NULL OR p_error = '' THEN 'succeeded' ELSE 'failed' END,
               detail = NULLIF(left(p_error, 2000), ''), snapshot_id = p_snapshot,
               assessment_id = p_assessment, score = p_score,
               finished_at = now(), claimed_by = NULL, claimed_until = NULL
         WHERE id = p_id AND claimed_by = p_owner AND status = 'running'
        RETURNING 1)
    SELECT EXISTS (SELECT 1 FROM done);
$$;

-- The claim behind a scanner's result, only for the owner holding it.
CREATE FUNCTION cd_claimed_scan(p_id uuid, p_owner text)
RETURNS TABLE (id uuid, workspace_id uuid, asset_id uuid, requested_by uuid)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
    SELECT s.id, s.workspace_id, s.asset_id, s.requested_by FROM scan_requests s
     WHERE s.id = p_id AND s.claimed_by = p_owner AND s.status = 'running';
$$;

-- Queued requests no scanner picked up in time fail instead of waiting
-- forever; called when the console reads them.
CREATE FUNCTION cd_expire_scans(p_queued_seconds integer)
RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
    UPDATE scan_requests
       SET status = 'failed', detail = 'nothing on this PC picked the scan up (is the CyberDitto helper running?)',
           finished_at = now()
     WHERE status = 'queued' AND created_at < now() - make_interval(secs => p_queued_seconds);
    UPDATE scan_requests
       SET status = 'failed', detail = 'the scan stopped before it finished (the PC or the helper may have restarted)',
           finished_at = now(), claimed_by = NULL, claimed_until = NULL
     WHERE status = 'running' AND claimed_until < now();
$$;

CREATE FUNCTION cd_scan_helper_seen()
RETURNS timestamptz
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
    SELECT seen_at FROM scan_helper_seen WHERE id = 1;
$$;

REVOKE ALL ON FUNCTION cd_claim_scan(text, integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_finish_scan(uuid, text, text, uuid, uuid, numeric) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_expire_scans(integer) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_claimed_scan(uuid, text) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_scan_helper_seen() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cd_claim_scan(text, integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_finish_scan(uuid, text, text, uuid, uuid, numeric) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_expire_scans(integer) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_claimed_scan(uuid, text) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_scan_helper_seen() TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS cd_scan_helper_seen();
DROP FUNCTION IF EXISTS cd_claimed_scan(uuid, text);
DROP FUNCTION IF EXISTS cd_expire_scans(integer);
DROP FUNCTION IF EXISTS cd_finish_scan(uuid, text, text, uuid, uuid, numeric);
DROP FUNCTION IF EXISTS cd_claim_scan(text, integer);
DROP TABLE IF EXISTS scan_helper_seen;
DROP TABLE IF EXISTS scan_requests;
-- +goose StatementEnd
