package iam

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/audit"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

const ownerPassword = "correct horse battery"

type memberFixture struct {
	svc    *Service
	repo   *fake.IAMRepo
	tokens *fake.APITokenRepo
	audit  *fake.AuditRepo
	owner  *AuthContext
}

func newMemberFixture(t *testing.T) *memberFixture {
	t.Helper()
	tokens := fake.NewAPITokenRepo()
	repo, auditRepo := fake.NewIAMRepo().LinkAPITokens(tokens), fake.NewAuditRepo()
	svc := NewService(repo, auditRepo, argon2.New(), token.New()).WithAPITokens(tokens)
	if _, err := svc.Setup(context.Background(), "owner@example.com", ownerPassword); err != nil {
		t.Fatal(err)
	}
	f := &memberFixture{svc: svc, repo: repo, tokens: tokens, audit: auditRepo}
	f.owner = f.signIn(t, "owner@example.com", ownerPassword)
	return f
}

func (f *memberFixture) signIn(t *testing.T, email, password string) *AuthContext {
	t.Helper()
	res, err := f.svc.Login(context.Background(), email, password, "test")
	if err != nil {
		t.Fatalf("login %s: %v", email, err)
	}
	ac, err := f.svc.Authenticate(context.Background(), res.Token)
	if err != nil {
		t.Fatal(err)
	}
	return ac
}

// join invites email as role and accepts the invite, returning the new
// member's session.
func (f *memberFixture) join(t *testing.T, email string, role iam.Role) *AuthContext {
	t.Helper()
	ctx := context.Background()
	raw, _, err := f.svc.CreateInvite(ctx, f.owner, email, role, false)
	if err != nil {
		t.Fatalf("invite %s: %v", email, err)
	}
	res, err := f.svc.AcceptInvite(ctx, raw, "a long enough password", "test")
	if err != nil {
		t.Fatalf("accept %s: %v", email, err)
	}
	ac, err := f.svc.Authenticate(ctx, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	return ac
}

func (f *memberFixture) actions(t *testing.T) []string {
	t.Helper()
	events, _ := f.audit.List(context.Background(), f.owner.Membership.WorkspaceID, 1000, 0)
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, e.Action)
	}
	return out
}

func hasAction(events []string, action string) bool {
	for _, e := range events {
		if e == action {
			return true
		}
	}
	return false
}

func TestChangePassword_RevokesOtherSessionsOnly(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	other, err := f.svc.Login(ctx, "owner@example.com", ownerPassword, "other browser")
	if err != nil {
		t.Fatal(err)
	}

	if err := f.svc.ChangePassword(ctx, f.owner, ownerPassword, "a brand new passphrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, other.Token); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("other session still works: %v", err)
	}
	if _, err := f.svc.Login(ctx, "owner@example.com", ownerPassword, "t"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password still works: %v", err)
	}
	f.signIn(t, "owner@example.com", "a brand new passphrase")
	if !hasAction(f.actions(t), "user.password_change") {
		t.Fatal("no user.password_change audit event")
	}
}

func TestChangePassword_CurrentSessionKept(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	res, _ := f.svc.Login(ctx, "owner@example.com", ownerPassword, "t")
	ac, _ := f.svc.Authenticate(ctx, res.Token)
	if err := f.svc.ChangePassword(ctx, ac, ownerPassword, "a brand new passphrase"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, res.Token); err != nil {
		t.Fatalf("current session was revoked: %v", err)
	}
}

func TestChangePassword_Rejections(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	if err := f.svc.ChangePassword(ctx, f.owner, "not my password", "a brand new passphrase"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong current: %v", err)
	}
	if err := f.svc.ChangePassword(ctx, f.owner, ownerPassword, "short"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak new: %v", err)
	}
	id := uuid.New()
	tokenAC := *f.owner
	tokenAC.TokenID = &id
	if err := f.svc.ChangePassword(ctx, &tokenAC, ownerPassword, "a brand new passphrase"); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("via token: %v", err)
	}
	// Nothing changed.
	f.signIn(t, "owner@example.com", ownerPassword)
}

func TestInvite_CreateLookupAcceptOnce(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	raw, inv, err := f.svc.CreateInvite(ctx, f.owner, " New@Example.com ", iam.RoleAnalyst, true)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Email != "new@example.com" || inv.TokenHash != "" || inv.ExpiresAt.Sub(inv.CreatedAt) < InviteTTL-1e9 {
		t.Fatalf("invite = %+v", inv)
	}
	if _, _, err := f.svc.CreateInvite(ctx, f.owner, "new@example.com", iam.RoleViewer, false); !errors.Is(err, ports.ErrInviteExists) {
		t.Fatalf("second open invite: %v", err)
	}
	if _, _, err := f.svc.CreateInvite(ctx, f.owner, "owner@example.com", iam.RoleViewer, false); !errors.Is(err, ports.ErrEmailTaken) {
		t.Fatalf("existing account: %v", err)
	}
	p, err := f.svc.LookupInvite(ctx, raw)
	if err != nil || p.Email != "new@example.com" || p.Role != iam.RoleAnalyst || p.WorkspaceName != "Default" {
		t.Fatalf("lookup = %+v, %v", p, err)
	}
	if _, err := f.svc.AcceptInvite(ctx, raw, "short", "t"); !errors.Is(err, ErrWeakPassword) {
		t.Fatalf("weak password: %v", err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.svc.AcceptInvite(ctx, raw, "a long enough password", "t"); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d accepts succeeded, want 1", ok)
	}
	if _, err := f.svc.LookupInvite(ctx, raw); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("accepted invite still looks up: %v", err)
	}
	ac := f.signIn(t, "new@example.com", "a long enough password")
	if ac.Membership.Role != iam.RoleAnalyst || !ac.Membership.Approver || ac.Membership.WorkspaceID != f.owner.Membership.WorkspaceID {
		t.Fatalf("membership = %+v", ac.Membership)
	}
	acts := f.actions(t)
	if !hasAction(acts, "member.invite") || !hasAction(acts, "invite.accept") {
		t.Fatalf("audit = %v", acts)
	}
	events, _ := f.audit.List(ctx, f.owner.Membership.WorkspaceID, 1000, 0)
	for _, e := range events {
		if strings.Contains(eventText(e), raw) {
			t.Fatalf("audit event %s contains the invite token", e.Action)
		}
	}
}

func eventText(e audit.Event) string {
	var b strings.Builder
	for k, v := range e.Metadata {
		b.WriteString(k)
		if s, ok := v.(string); ok {
			b.WriteString(s)
		}
	}
	return b.String() + e.TargetID
}

func TestInvite_RulesAndRevoke(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	admin := f.join(t, "admin@example.com", iam.RoleAdmin)
	if _, _, err := f.svc.CreateInvite(ctx, admin, "x@example.com", iam.RoleOwner, false); !errors.Is(err, iam.ErrOwnerOnly) {
		t.Fatalf("admin invites owner: %v", err)
	}
	if _, _, err := f.svc.CreateInvite(ctx, admin, "x@example.com", iam.Role("root"), false); !errors.Is(err, iam.ErrInvalidRole) {
		t.Fatalf("invalid role: %v", err)
	}
	if _, _, err := f.svc.CreateInvite(ctx, admin, "not an email", iam.RoleViewer, false); !errors.Is(err, ErrInvalidEmail) {
		t.Fatalf("invalid email: %v", err)
	}
	viewer := f.join(t, "viewer@example.com", iam.RoleViewer)
	if _, _, err := f.svc.CreateInvite(ctx, viewer, "x@example.com", iam.RoleViewer, false); !errors.Is(err, iam.ErrNotPermitted) {
		t.Fatalf("viewer invites: %v", err)
	}

	raw, inv, err := f.svc.CreateInvite(ctx, admin, "x@example.com", iam.RoleViewer, false)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := f.svc.ListMembers(ctx, viewer)
	if len(list.Invites) != 0 {
		t.Fatal("a viewer sees invites")
	}
	list, _ = f.svc.ListMembers(ctx, admin)
	if len(list.Invites) != 1 || list.Invites[0].ID != inv.ID || list.Invites[0].TokenHash != "" {
		t.Fatalf("admin invites = %+v", list.Invites)
	}
	if err := f.svc.RevokeInvite(ctx, admin, inv.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RevokeInvite(ctx, admin, inv.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("revoke twice: %v", err)
	}
	if _, err := f.svc.AcceptInvite(ctx, raw, "a long enough password", "t"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("accept revoked: %v", err)
	}
	if !hasAction(f.actions(t), "member.invite_revoke") {
		t.Fatal("no member.invite_revoke audit")
	}
}

func TestListMembers_Ordered(t *testing.T) {
	f := newMemberFixture(t)
	f.join(t, "b-viewer@example.com", iam.RoleViewer)
	f.join(t, "a-viewer@example.com", iam.RoleViewer)
	f.join(t, "z-admin@example.com", iam.RoleAdmin)
	list, err := f.svc.ListMembers(context.Background(), f.owner)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range list.Members {
		got = append(got, m.Email)
	}
	want := "owner@example.com z-admin@example.com a-viewer@example.com b-viewer@example.com"
	if strings.Join(got, " ") != want {
		t.Fatalf("order = %v", got)
	}
}

func TestUpdateMember_Rules(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	admin := f.join(t, "admin@example.com", iam.RoleAdmin)
	analyst := f.join(t, "analyst@example.com", iam.RoleAnalyst)
	role := func(r iam.Role) *iam.Role { return &r }
	yes := true

	if _, err := f.svc.UpdateMember(ctx, f.owner, f.owner.User.ID, role(iam.RoleAdmin), nil); !errors.Is(err, iam.ErrSelfChange) {
		t.Fatalf("owner self: %v", err)
	}
	if _, err := f.svc.UpdateMember(ctx, admin, admin.User.ID, nil, &yes); !errors.Is(err, iam.ErrSelfChange) {
		t.Fatalf("admin self approver: %v", err)
	}
	if _, err := f.svc.UpdateMember(ctx, admin, analyst.User.ID, role(iam.RoleOwner), nil); !errors.Is(err, iam.ErrOwnerOnly) {
		t.Fatalf("admin grants owner: %v", err)
	}
	if _, err := f.svc.UpdateMember(ctx, admin, f.owner.User.ID, nil, &yes); !errors.Is(err, iam.ErrOwnerOnly) {
		t.Fatalf("admin modifies owner: %v", err)
	}
	if _, err := f.svc.UpdateMember(ctx, admin, uuid.New(), role(iam.RoleViewer), nil); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown member: %v", err)
	}
	m, err := f.svc.UpdateMember(ctx, admin, analyst.User.ID, role(iam.RoleViewer), &yes)
	if err != nil || m.Role != iam.RoleViewer || !m.Approver || m.Email != "analyst@example.com" {
		t.Fatalf("admin updates analyst = %+v, %v", m, err)
	}
	// An owner can make another owner, then that owner can be demoted
	// again while one remains.
	if _, err := f.svc.UpdateMember(ctx, f.owner, admin.User.ID, role(iam.RoleOwner), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateMember(ctx, f.owner, admin.User.ID, role(iam.RoleAdmin), nil); err != nil {
		t.Fatal(err)
	}
	if !hasAction(f.actions(t), "member.update") {
		t.Fatal("no member.update audit")
	}
}

// The rules are decided on the rows as they are now, not as the caller's
// session saw them: a demoted admin cannot keep managing members, and an
// owner demoted by another owner cannot then demote that owner.
func TestUpdateMember_DecidesOnCurrentRows(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	second := f.join(t, "second@example.com", iam.RoleAdmin)
	role := func(r iam.Role) *iam.Role { return &r }
	if _, err := f.svc.UpdateMember(ctx, f.owner, second.User.ID, role(iam.RoleOwner), nil); err != nil {
		t.Fatal(err)
	}
	stale := *f.owner // still says "owner"
	if _, err := f.svc.UpdateMember(ctx, second, f.owner.User.ID, role(iam.RoleViewer), nil); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateMember(ctx, &stale, second.User.ID, role(iam.RoleViewer), nil); !errors.Is(err, iam.ErrNotPermitted) {
		t.Fatalf("stale owner demotes the last owner: %v", err)
	}
}

// The last-owner rule is the invariant under everything else: whatever
// the caller's rows say, the repo refuses a change leaving no owner.
func TestLastOwner_Refused(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	other := f.join(t, "other@example.com", iam.RoleAdmin)
	ws := f.owner.Membership.WorkspaceID
	// Actor is an owner; the target is the only *other* owner counted.
	_, err := f.repo.UpdateMember(ctx, ws, other.User.ID, f.owner.User.ID,
		func(actor, target iam.Membership, owners int) (iam.Membership, error) {
			actor.Role = iam.RoleOwner // pretend the actor is an owner
			return iam.Membership{}, iam.CheckMemberUpdate(actor, target, owners, iam.RoleAdmin)
		})
	if !errors.Is(err, iam.ErrLastOwner) {
		t.Fatalf("demote the only owner: %v", err)
	}
	if err := iam.CheckMemberRemove(iam.Membership{UserID: other.User.ID, Role: iam.RoleOwner}, f.owner.Membership, 1); !errors.Is(err, iam.ErrLastOwner) {
		t.Fatalf("remove the only owner: %v", err)
	}
}

func TestRemoveMember_RevokesSessionsAndTokens(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	analyst := f.join(t, "analyst@example.com", iam.RoleAnalyst)
	admin := f.join(t, "admin@example.com", iam.RoleAdmin)
	raw, _, err := f.svc.CreateAPIToken(ctx, analyst, "mcp", 0)
	if err != nil {
		t.Fatal(err)
	}
	res, _ := f.svc.Login(ctx, "analyst@example.com", "a long enough password", "t")

	if err := f.svc.RemoveMember(ctx, admin, admin.User.ID); !errors.Is(err, iam.ErrSelfChange) {
		t.Fatalf("remove self: %v", err)
	}
	if err := f.svc.RemoveMember(ctx, admin, f.owner.User.ID); !errors.Is(err, iam.ErrOwnerOnly) {
		t.Fatalf("admin removes owner: %v", err)
	}
	if err := f.svc.RemoveMember(ctx, admin, analyst.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, res.Token); err == nil {
		t.Fatal("removed member's session still works")
	}
	if _, err := f.svc.AuthenticateAPIToken(ctx, raw); err == nil {
		t.Fatal("removed member's API token still works")
	}
	toks, _ := f.tokens.ListAPITokens(ctx, analyst.User.ID)
	if len(toks) != 1 || toks[0].RevokedAt == nil {
		t.Fatalf("token not revoked: %+v", toks)
	}
	if err := f.svc.RemoveMember(ctx, admin, analyst.User.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("remove twice: %v", err)
	}
	if !hasAction(f.actions(t), "member.remove") {
		t.Fatal("no member.remove audit")
	}
}

func TestMemberChanges_RefusedForAPITokens(t *testing.T) {
	f := newMemberFixture(t)
	ctx := context.Background()
	id := uuid.New()
	tokenAC := *f.owner
	tokenAC.TokenID = &id
	tokenAC.Scope = iam.ScopeRead
	if _, _, err := f.svc.CreateInvite(ctx, &tokenAC, "x@example.com", iam.RoleViewer, false); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("invite via token: %v", err)
	}
	if _, err := f.svc.UpdateMember(ctx, &tokenAC, uuid.New(), nil, nil); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("update via token: %v", err)
	}
	if err := f.svc.RemoveMember(ctx, &tokenAC, uuid.New()); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("remove via token: %v", err)
	}
	list, err := f.svc.ListMembers(ctx, &tokenAC)
	if err != nil || len(list.Invites) != 0 || len(list.Members) != 1 {
		t.Fatalf("list via read token = %+v, %v", list, err)
	}
}
