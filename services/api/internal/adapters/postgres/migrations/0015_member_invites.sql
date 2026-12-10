-- +goose Up
-- +goose StatementBegin

-- Invite links: an owner or admin invites someone by email with a role,
-- copies the link the console shows and sends it themselves (no email is
-- sent). Like sessions, only a SHA-256 of the invite token is stored.
CREATE TABLE workspace_invites (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id     uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email            text NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
    role             text NOT NULL CHECK (role IN ('owner', 'admin', 'analyst', 'viewer')),
    approver         boolean NOT NULL DEFAULT false,
    token_hash       text NOT NULL UNIQUE,
    created_by       uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    expires_at       timestamptz NOT NULL,
    accepted_at      timestamptz,
    accepted_user_id uuid REFERENCES users(id) ON DELETE SET NULL,
    revoked_at       timestamptz
);
CREATE INDEX workspace_invites_open_idx ON workspace_invites (workspace_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

ALTER TABLE workspace_invites ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_isolation ON workspace_invites
    USING (workspace_id = current_setting('app.current_workspace_id', true)::uuid);
-- The app can create, list and revoke its own workspace's invites; only
-- cd_accept_invite marks one accepted.
GRANT SELECT, INSERT ON workspace_invites TO cyberditto_app;
GRANT UPDATE (revoked_at) ON workspace_invites TO cyberditto_app;

-- Opening an invite link happens before anyone is signed in, so the
-- workspace is not known yet: these two functions are the only way to
-- reach an invite by its token across workspaces, and they reveal only an
-- open invite whose token hash the caller already has.
CREATE FUNCTION cd_lookup_invite(p_token_hash text)
RETURNS TABLE (o_email text, o_role text, o_workspace_name text, o_expires_at timestamptz)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
    SELECT i.email, i.role, w.name, i.expires_at
      FROM workspace_invites i JOIN workspaces w ON w.id = i.workspace_id
     WHERE i.token_hash = p_token_hash
       AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now();
$$;

-- Accepting locks the invite row, so of two concurrent accepts the second
-- re-reads it after the first commits, finds it accepted and gets
-- 'not_found': an invite is used at most once.
CREATE FUNCTION cd_accept_invite(p_token_hash text, p_password_hash text)
RETURNS TABLE (o_outcome text, o_user_id uuid, o_email text, o_user_created_at timestamptz,
               o_membership_id uuid, o_workspace_id uuid, o_role text, o_approver boolean,
               o_membership_created_at timestamptz)
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
DECLARE
    inv workspace_invites%ROWTYPE;
    nu  users%ROWTYPE;
    nm  memberships%ROWTYPE;
BEGIN
    SELECT * INTO inv FROM workspace_invites i
     WHERE i.token_hash = p_token_hash
       AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
       FOR UPDATE;
    IF NOT FOUND THEN
        RETURN QUERY SELECT 'not_found'::text, NULL::uuid, NULL::text, NULL::timestamptz,
                            NULL::uuid, NULL::uuid, NULL::text, NULL::boolean, NULL::timestamptz;
        RETURN;
    END IF;
    BEGIN
        INSERT INTO users (email, password_hash) VALUES (inv.email, p_password_hash) RETURNING * INTO nu;
    EXCEPTION WHEN unique_violation THEN
        RETURN QUERY SELECT 'email_taken'::text, NULL::uuid, NULL::text, NULL::timestamptz,
                            NULL::uuid, NULL::uuid, NULL::text, NULL::boolean, NULL::timestamptz;
        RETURN;
    END;
    INSERT INTO memberships (workspace_id, user_id, role, approver)
         VALUES (inv.workspace_id, nu.id, inv.role, inv.approver) RETURNING * INTO nm;
    UPDATE workspace_invites SET accepted_at = now(), accepted_user_id = nu.id WHERE id = inv.id;
    RETURN QUERY SELECT 'ok'::text, nu.id, nu.email, nu.created_at,
                        nm.id, nm.workspace_id, nm.role, nm.approver, nm.created_at;
END;
$$;

REVOKE ALL ON FUNCTION cd_lookup_invite(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION cd_accept_invite(text, text) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION cd_lookup_invite(text) TO cyberditto_app;
GRANT EXECUTE ON FUNCTION cd_accept_invite(text, text) TO cyberditto_app;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP FUNCTION IF EXISTS cd_accept_invite(text, text);
DROP FUNCTION IF EXISTS cd_lookup_invite(text);
DROP TABLE IF EXISTS workspace_invites;
-- +goose StatementEnd
