package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Member management and invites (migration 0015), hand-written pgx like
// scans.go. memberships and workspace_invites are under RLS, so every
// workspace-scoped query runs in withWorkspaceTx; users, sessions and
// api_tokens are identity tables without RLS.

var _ ports.IAMRepository = (*IAMRepo)(nil)

// ChangePassword updates the hash and signs out the user's other sessions
// in one transaction.
func (r *IAMRepo) ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string, keepSession uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
	tag, err := tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, userID, passwordHash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	if _, err := tx.Exec(ctx,
		`UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND id <> $2 AND revoked_at IS NULL`,
		userID, keepSession); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const memberColumns = `m.id, m.workspace_id, m.user_id, m.role, m.approver, m.created_at, m.updated_at, u.email`

func scanMember(row pgx.Row) (iam.Member, error) {
	var m iam.Member
	var role string
	err := row.Scan(&m.ID, &m.WorkspaceID, &m.UserID, &role, &m.Approver, &m.CreatedAt, &m.UpdatedAt, &m.Email)
	m.Role = iam.Role(role)
	return m, err
}

func (r *IAMRepo) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]iam.Member, error) {
	out := []iam.Member{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+memberColumns+` FROM memberships m JOIN users u ON u.id = m.user_id
			WHERE m.workspace_id = $1 ORDER BY u.email`, workspaceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			m, err := scanMember(rows)
			if err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	return out, err
}

// lockMembers locks every membership row of the workspace (so concurrent
// changes, e.g. two owners demoting each other, are decided one after the
// other) and returns the actor's and target's rows and the owner count.
func lockMembers(ctx context.Context, tx pgx.Tx, workspaceID, actorID, targetID uuid.UUID) (actor, target iam.Member, owners int, err error) {
	rows, err := tx.Query(ctx, `SELECT `+memberColumns+` FROM memberships m JOIN users u ON u.id = m.user_id
		WHERE m.workspace_id = $1 ORDER BY m.id FOR UPDATE OF m`, workspaceID)
	if err != nil {
		return actor, target, 0, err
	}
	defer rows.Close()
	found := false
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return actor, target, 0, err
		}
		if m.Role == iam.RoleOwner {
			owners++
		}
		if m.UserID == actorID {
			actor = m
		}
		if m.UserID == targetID {
			target, found = m, true
		}
	}
	if err := rows.Err(); err != nil {
		return actor, target, 0, err
	}
	if !found {
		return actor, target, 0, ports.ErrNotFound
	}
	return actor, target, owners, nil
}

func (r *IAMRepo) UpdateMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide ports.MemberDecision) (iam.Member, error) {
	var out iam.Member
	err := withWorkspaceTx(ctx, r.pool, workspaceID, &actorID, func(tx pgx.Tx) error {
		actor, target, owners, err := lockMembers(ctx, tx, workspaceID, actorID, targetID)
		if err != nil {
			return err
		}
		next, err := decide(actor.Membership, target.Membership, owners)
		if err != nil {
			return err
		}
		out, err = scanMember(tx.QueryRow(ctx, `WITH m AS (
				UPDATE memberships SET role = $2, approver = $3, updated_at = now() WHERE id = $1 RETURNING *)
			SELECT `+memberColumns+` FROM m JOIN users u ON u.id = m.user_id`,
			target.ID, string(next.Role), next.Approver))
		return err
	})
	return out, err
}

func (r *IAMRepo) RemoveMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide ports.MemberDecision) (iam.Member, error) {
	var out iam.Member
	err := withWorkspaceTx(ctx, r.pool, workspaceID, &actorID, func(tx pgx.Tx) error {
		actor, target, owners, err := lockMembers(ctx, tx, workspaceID, actorID, targetID)
		if err != nil {
			return err
		}
		if _, err := decide(actor.Membership, target.Membership, owners); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM memberships WHERE id = $1`, target.ID); err != nil {
			return err
		}
		// One workspace per user today, so every session of theirs was
		// for this workspace.
		if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, targetID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE api_tokens SET revoked_at = now()
			WHERE user_id = $1 AND workspace_id = $2 AND revoked_at IS NULL`, targetID, workspaceID); err != nil {
			return err
		}
		out = target
		return nil
	})
	return out, err
}

const inviteColumns = `id, workspace_id, email, role, approver, token_hash, COALESCE(created_by, '00000000-0000-0000-0000-000000000000'::uuid),
	created_at, expires_at, accepted_at, revoked_at`

func scanInvite(row pgx.Row) (iam.Invite, error) {
	var i iam.Invite
	var role string
	err := row.Scan(&i.ID, &i.WorkspaceID, &i.Email, &role, &i.Approver, &i.TokenHash, &i.CreatedBy,
		&i.CreatedAt, &i.ExpiresAt, &i.AcceptedAt, &i.RevokedAt)
	i.Role = iam.Role(role)
	return i, err
}

func (r *IAMRepo) CreateInvite(ctx context.Context, inv iam.Invite) (iam.Invite, error) {
	var out iam.Invite
	err := withWorkspaceTx(ctx, r.pool, inv.WorkspaceID, &inv.CreatedBy, func(tx pgx.Tx) error {
		// Serialise invites for one address, so two racing requests cannot
		// both pass the "no open invite" check.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "invite:"+inv.Email); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email = $1)`, inv.Email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ports.ErrEmailTaken
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM workspace_invites
			WHERE workspace_id = $1 AND email = $2 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now())`,
			inv.WorkspaceID, inv.Email).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ports.ErrInviteExists
		}
		var err error
		out, err = scanInvite(tx.QueryRow(ctx, `INSERT INTO workspace_invites
			(workspace_id, email, role, approver, token_hash, created_by, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+inviteColumns,
			inv.WorkspaceID, inv.Email, string(inv.Role), inv.Approver, inv.TokenHash, inv.CreatedBy, inv.ExpiresAt))
		return err
	})
	return out, err
}

func (r *IAMRepo) ListOpenInvites(ctx context.Context, workspaceID uuid.UUID) ([]iam.Invite, error) {
	out := []iam.Invite{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+inviteColumns+` FROM workspace_invites
			WHERE workspace_id = $1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at > now()
			ORDER BY created_at DESC`, workspaceID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			i, err := scanInvite(rows)
			if err != nil {
				return err
			}
			out = append(out, i)
		}
		return rows.Err()
	})
	return out, err
}

func (r *IAMRepo) RevokeInvite(ctx context.Context, workspaceID, id uuid.UUID) (iam.Invite, error) {
	var out iam.Invite
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanInvite(tx.QueryRow(ctx, `UPDATE workspace_invites SET revoked_at = now()
			WHERE id = $1 AND accepted_at IS NULL AND revoked_at IS NULL RETURNING `+inviteColumns, id))
		return notFound(err)
	})
	return out, err
}

func (r *IAMRepo) LookupInvite(ctx context.Context, tokenHash string) (ports.InvitePreview, error) {
	var p ports.InvitePreview
	var role string
	err := r.pool.QueryRow(ctx, `SELECT o_email, o_role, o_workspace_name, o_expires_at FROM cd_lookup_invite($1)`, tokenHash).
		Scan(&p.Email, &role, &p.WorkspaceName, &p.ExpiresAt)
	if err != nil {
		return ports.InvitePreview{}, notFound(err)
	}
	p.Role = iam.Role(role)
	return p, nil
}

func (r *IAMRepo) AcceptInvite(ctx context.Context, tokenHash, passwordHash string) (iam.User, iam.Membership, error) {
	var (
		outcome string
		u       iam.User
		m       iam.Membership
		email   *string
		role    *string
		userID  *uuid.UUID
		memID   *uuid.UUID
		wsID    *uuid.UUID
		appr    *bool
	)
	var uCreated, mCreated pgtype.Timestamptz
	err := r.pool.QueryRow(ctx, `SELECT o_outcome, o_user_id, o_email, o_user_created_at, o_membership_id,
			o_workspace_id, o_role, o_approver, o_membership_created_at
		FROM cd_accept_invite($1, $2)`, tokenHash, passwordHash).
		Scan(&outcome, &userID, &email, &uCreated, &memID, &wsID, &role, &appr, &mCreated)
	if err != nil {
		return iam.User{}, iam.Membership{}, err
	}
	switch outcome {
	case "ok":
	case "email_taken":
		return iam.User{}, iam.Membership{}, ports.ErrEmailTaken
	case "not_found":
		return iam.User{}, iam.Membership{}, ports.ErrNotFound
	default:
		return iam.User{}, iam.Membership{}, errors.New("postgres: unexpected invite outcome " + outcome)
	}
	u = iam.User{ID: *userID, Email: *email, PasswordHash: passwordHash, CreatedAt: uCreated.Time, UpdatedAt: uCreated.Time}
	m = iam.Membership{ID: *memID, WorkspaceID: *wsID, UserID: *userID, Role: iam.Role(*role), Approver: *appr,
		CreatedAt: mCreated.Time, UpdatedAt: mCreated.Time}
	return u, m, nil
}
