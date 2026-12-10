//go:build integration

package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func newInvite(ws, by uuid.UUID, email, hash string) iam.Invite {
	return iam.Invite{WorkspaceID: ws, Email: email, Role: iam.RoleAnalyst, Approver: true, TokenHash: hash,
		CreatedBy: by, ExpiresAt: time.Now().Add(time.Hour)}
}

// An invite is created hashed, previewed across workspaces, accepted
// exactly once under concurrency, and then never again.
func TestInvites_CreateLookupAcceptOnce(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	repo := NewIAMRepo(appPool)

	ws, owner, _, err := repo.SetupOwner(ctx, "Acme", "owner@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	inv, err := repo.CreateInvite(ctx, newInvite(ws.ID, owner.ID, "new@example.com", "h-new"))
	if err != nil || inv.ID == uuid.Nil || inv.CreatedBy != owner.ID || inv.Role != iam.RoleAnalyst {
		t.Fatalf("CreateInvite = %+v, %v", inv, err)
	}
	if _, err := repo.CreateInvite(ctx, newInvite(ws.ID, owner.ID, "new@example.com", "h-new-2")); !errors.Is(err, ports.ErrInviteExists) {
		t.Fatalf("second open invite: %v", err)
	}
	if _, err := repo.CreateInvite(ctx, newInvite(ws.ID, owner.ID, "owner@example.com", "h-owner")); !errors.Is(err, ports.ErrEmailTaken) {
		t.Fatalf("existing account: %v", err)
	}

	p, err := repo.LookupInvite(ctx, "h-new")
	if err != nil || p.Email != "new@example.com" || p.WorkspaceName != "Acme" || p.Role != iam.RoleAnalyst {
		t.Fatalf("LookupInvite = %+v, %v", p, err)
	}
	if _, err := repo.LookupInvite(ctx, "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown lookup: %v", err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	var wins int
	var users []iam.User
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			u, m, err := repo.AcceptInvite(ctx, "h-new", "pw-hash")
			switch {
			case err == nil:
				mu.Lock()
				wins++
				users = append(users, u)
				mu.Unlock()
				if m.WorkspaceID != ws.ID || m.Role != iam.RoleAnalyst || !m.Approver {
					t.Errorf("membership = %+v", m)
				}
			case !errors.Is(err, ports.ErrNotFound):
				t.Errorf("concurrent accept: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d accepts won, want 1", wins)
	}
	if users[0].Email != "new@example.com" {
		t.Fatalf("user = %+v", users[0])
	}
	if _, err := repo.LookupInvite(ctx, "h-new"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("accepted invite still previews: %v", err)
	}
	ms, err := repo.GetMembershipsForUser(ctx, users[0].ID)
	if err != nil || len(ms) != 1 || ms[0].WorkspaceID != ws.ID {
		t.Fatalf("memberships = %+v, %v", ms, err)
	}

	// The email has meanwhile got an account: a second workspace's open
	// invite for it cannot be accepted.
	other, _ := repo.CreateWorkspace(ctx, "Other")
	if _, err := repo.CreateInvite(ctx, newInvite(other.ID, owner.ID, "late@example.com", "h-late")); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateUser(ctx, "late@example.com", "x"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.AcceptInvite(ctx, "h-late", "pw"); !errors.Is(err, ports.ErrEmailTaken) {
		t.Fatalf("accept for a taken email: %v", err)
	}

	// Expired and revoked invites are gone for lookup and accept alike.
	exp := newInvite(ws.ID, owner.ID, "exp@example.com", "h-exp")
	exp.ExpiresAt = time.Now().Add(-time.Minute)
	if _, err := repo.CreateInvite(ctx, exp); err != nil {
		t.Fatal(err)
	}
	if _, _, err := repo.AcceptInvite(ctx, "h-exp", "pw"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("accept expired: %v", err)
	}
	rv, _ := repo.CreateInvite(ctx, newInvite(ws.ID, owner.ID, "rv@example.com", "h-rv"))
	if _, err := repo.RevokeInvite(ctx, ws.ID, rv.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.LookupInvite(ctx, "h-rv"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("lookup revoked: %v", err)
	}
	if _, err := repo.RevokeInvite(ctx, ws.ID, rv.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("revoke twice: %v", err)
	}
	open, err := repo.ListOpenInvites(ctx, ws.ID)
	if err != nil || len(open) != 0 {
		t.Fatalf("open invites = %+v, %v", open, err)
	}
}

// Invites are workspace data: RLS hides one workspace's invites from
// another, for listing and revoking alike.
func TestInvites_RLSIsolation(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	repo := NewIAMRepo(appPool)
	a, _ := repo.CreateWorkspace(ctx, "A")
	b, _ := repo.CreateWorkspace(ctx, "B")
	u, _ := repo.CreateUser(ctx, "admin@example.com", "h")

	inv, err := repo.CreateInvite(ctx, newInvite(a.ID, u.ID, "x@example.com", "h-a"))
	if err != nil {
		t.Fatal(err)
	}
	// The same email may be invited in another workspace.
	if _, err := repo.CreateInvite(ctx, newInvite(b.ID, u.ID, "x@example.com", "h-b")); err != nil {
		t.Fatalf("invite in B: %v", err)
	}
	listB, err := repo.ListOpenInvites(ctx, b.ID)
	if err != nil || len(listB) != 1 || listB[0].WorkspaceID != b.ID {
		t.Fatalf("B sees %+v, %v", listB, err)
	}
	if _, err := repo.RevokeInvite(ctx, b.ID, inv.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("B revoked A's invite: %v", err)
	}
	// Even a raw query in B's context does not see A's row.
	var n int
	err = withWorkspaceTx(ctx, appPool, b.ID, nil, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT count(*) FROM workspace_invites WHERE id = $1`, inv.ID).Scan(&n)
	})
	if err != nil || n != 0 {
		t.Fatalf("RLS let B see A's invite: n=%d err=%v", n, err)
	}
	// The app role cannot mark an invite accepted itself.
	err = withWorkspaceTx(ctx, appPool, a.ID, nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE workspace_invites SET accepted_at = now() WHERE id = $1`, inv.ID)
		return err
	})
	if err == nil {
		t.Fatal("app role could set accepted_at directly")
	}
}

// Removing a member deletes the membership and revokes their sessions and
// this workspace's API tokens in the same transaction; the last-owner and
// owner-only rules are decided on locked rows.
func TestMembers_RemoveRevokesSessionsAndTokens(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	repo := NewIAMRepo(appPool)
	tokens := NewAPITokenRepo(appPool)
	svc := appiam.NewService(repo, NewAuditRepo(appPool), argon2.New(), token.New()).WithAPITokens(tokens)

	if _, err := svc.Setup(ctx, "owner@example.com", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	login, _ := svc.Login(ctx, "owner@example.com", "correct horse battery", "t")
	owner, err := svc.Authenticate(ctx, login.Token)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.CreateInvite(ctx, owner, "analyst@example.com", iam.RoleAnalyst, false)
	if err != nil {
		t.Fatal(err)
	}
	acc, err := svc.AcceptInvite(ctx, raw, "a long enough password", "t")
	if err != nil {
		t.Fatal(err)
	}
	analyst, err := svc.Authenticate(ctx, acc.Token)
	if err != nil {
		t.Fatal(err)
	}
	apiTok, _, err := svc.CreateAPIToken(ctx, analyst, "mcp", 0)
	if err != nil {
		t.Fatal(err)
	}

	list, err := svc.ListMembers(ctx, owner)
	if err != nil || len(list.Members) != 2 || list.Members[0].Email != "owner@example.com" || list.Members[1].Role != iam.RoleAnalyst {
		t.Fatalf("members = %+v, %v", list, err)
	}
	// The analyst cannot remove the owner; the owner cannot remove itself.
	if err := svc.RemoveMember(ctx, analyst, owner.User.ID); !errors.Is(err, iam.ErrNotPermitted) {
		t.Fatalf("analyst removes owner: %v", err)
	}
	if err := svc.RemoveMember(ctx, owner, owner.User.ID); !errors.Is(err, iam.ErrSelfChange) {
		t.Fatalf("owner removes self: %v", err)
	}
	// Last owner: forced through the repo with a decision that would demote it.
	if _, err := repo.UpdateMember(ctx, owner.Membership.WorkspaceID, analyst.User.ID, owner.User.ID,
		func(actor, target iam.Membership, owners int) (iam.Membership, error) {
			if owners != 1 || actor.Role != iam.RoleAnalyst || target.Role != iam.RoleOwner {
				t.Errorf("decide saw actor=%s target=%s owners=%d", actor.Role, target.Role, owners)
			}
			actor.Role = iam.RoleOwner
			return iam.Membership{}, iam.CheckMemberUpdate(actor, target, owners, iam.RoleAdmin)
		}); !errors.Is(err, iam.ErrLastOwner) {
		t.Fatalf("demote last owner: %v", err)
	}

	m, err := svc.UpdateMember(ctx, owner, analyst.User.ID, nil, ptr(true))
	if err != nil || !m.Approver || m.Email != "analyst@example.com" {
		t.Fatalf("UpdateMember = %+v, %v", m, err)
	}
	if err := svc.RemoveMember(ctx, owner, analyst.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, acc.Token); err == nil {
		t.Fatal("removed member's session still authenticates")
	}
	if _, err := svc.AuthenticateAPIToken(ctx, apiTok); err == nil {
		t.Fatal("removed member's API token still authenticates")
	}
	toks, _ := tokens.ListAPITokens(ctx, analyst.User.ID)
	if len(toks) != 1 || toks[0].RevokedAt == nil {
		t.Fatalf("token not revoked: %+v", toks)
	}
	if err := svc.RemoveMember(ctx, owner, analyst.User.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("remove twice: %v", err)
	}
}

// Changing the password keeps the current session and ends the others.
func TestChangePassword_RevokesOtherSessions(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	repo := NewIAMRepo(appPool)
	svc := appiam.NewService(repo, NewAuditRepo(appPool), argon2.New(), token.New())
	if _, err := svc.Setup(ctx, "owner@example.com", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	a, _ := svc.Login(ctx, "owner@example.com", "correct horse battery", "a")
	b, _ := svc.Login(ctx, "owner@example.com", "correct horse battery", "b")
	ac, err := svc.Authenticate(ctx, a.Token)
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ChangePassword(ctx, ac, "correct horse battery", "another long passphrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, a.Token); err != nil {
		t.Fatalf("current session ended: %v", err)
	}
	if _, err := svc.Authenticate(ctx, b.Token); err == nil {
		t.Fatal("other session survived")
	}
	if _, err := svc.Login(ctx, "owner@example.com", "another long passphrase", "c"); err != nil {
		t.Fatalf("new password: %v", err)
	}
}

func ptr[T any](v T) *T { return &v }
