// Package fake provides in-memory ports implementations for fast unit
// tests and demo mode (docs/MASTER_PLAN.md §5.1: "a Fake adapter for each
// [port] makes CI and demo mode possible without a hypervisor" — the same
// principle applies to any port, not just LabProvider).
package fake

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type IAMRepo struct {
	mu          sync.Mutex
	workspaces  map[uuid.UUID]iam.Workspace
	users       map[uuid.UUID]iam.User
	usersByMail map[string]uuid.UUID
	memberships map[uuid.UUID]iam.Membership
	sessions    map[string]iam.Session // keyed by token hash
	invites     map[uuid.UUID]iam.Invite
	// apiTokens, when linked, has a removed member's tokens revoked.
	apiTokens *APITokenRepo
}

func NewIAMRepo() *IAMRepo {
	return &IAMRepo{
		workspaces:  map[uuid.UUID]iam.Workspace{},
		users:       map[uuid.UUID]iam.User{},
		usersByMail: map[string]uuid.UUID{},
		memberships: map[uuid.UUID]iam.Membership{},
		sessions:    map[string]iam.Session{},
		invites:     map[uuid.UUID]iam.Invite{},
	}
}

// LinkAPITokens makes RemoveMember revoke the member's tokens in t, as the
// Postgres adapter does in the same transaction.
func (r *IAMRepo) LinkAPITokens(t *APITokenRepo) *IAMRepo {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.apiTokens = t
	return r
}

func (r *IAMRepo) CountUsers(ctx context.Context) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return int64(len(r.users)), nil
}

func (r *IAMRepo) SetupOwner(ctx context.Context, workspaceName, email, passwordHash string) (iam.Workspace, iam.User, iam.Membership, error) {
	r.mu.Lock()
	if len(r.users) > 0 {
		r.mu.Unlock()
		return iam.Workspace{}, iam.User{}, iam.Membership{}, ports.ErrAlreadySetUp
	}
	now := time.Now()
	w := iam.Workspace{ID: uuid.New(), Name: workspaceName, CreatedAt: now, UpdatedAt: now}
	u := iam.User{ID: uuid.New(), Email: email, PasswordHash: passwordHash, CreatedAt: now, UpdatedAt: now}
	m := iam.Membership{ID: uuid.New(), WorkspaceID: w.ID, UserID: u.ID, Role: iam.RoleOwner, Approver: true, CreatedAt: now, UpdatedAt: now}
	r.workspaces[w.ID] = w
	r.users[u.ID] = u
	r.usersByMail[strings.ToLower(email)] = u.ID
	r.memberships[m.ID] = m
	r.mu.Unlock()
	return w, u, m, nil
}

func (r *IAMRepo) TouchSession(ctx context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, s := range r.sessions {
		if s.ID == id {
			s.LastSeenAt = time.Now()
			r.sessions[hash] = s
		}
	}
	return nil
}

// SetSessionLastSeen is test support: it ages a session for idle-timeout tests.
func (r *IAMRepo) SetSessionLastSeen(id uuid.UUID, t time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, s := range r.sessions {
		if s.ID == id {
			s.LastSeenAt = t
			r.sessions[hash] = s
		}
	}
}

func (r *IAMRepo) CreateWorkspace(ctx context.Context, name string) (iam.Workspace, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := iam.Workspace{ID: uuid.New(), Name: name, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	r.workspaces[w.ID] = w
	return w, nil
}

func (r *IAMRepo) CreateUser(ctx context.Context, email, passwordHash string) (iam.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u := iam.User{ID: uuid.New(), Email: email, PasswordHash: passwordHash, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	r.users[u.ID] = u
	r.usersByMail[strings.ToLower(email)] = u.ID
	return u, nil
}

func (r *IAMRepo) GetUserByEmail(ctx context.Context, email string) (iam.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.usersByMail[strings.ToLower(email)]
	if !ok {
		return iam.User{}, errNotFound
	}
	return r.users[id], nil
}

func (r *IAMRepo) GetUserByID(ctx context.Context, id uuid.UUID) (iam.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return iam.User{}, errNotFound
	}
	return u, nil
}

func (r *IAMRepo) CreateMembership(ctx context.Context, workspaceID, userID uuid.UUID, role iam.Role, approver bool) (iam.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	m := iam.Membership{
		ID: uuid.New(), WorkspaceID: workspaceID, UserID: userID,
		Role: role, Approver: approver, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	r.memberships[m.ID] = m
	return m, nil
}

// SetMembershipRole is test-support only (no ports interface exposes it):
// it sets any role directly, bypassing the member-management rules, so
// the authZ matrix can put the only account in every role.
func (r *IAMRepo) SetMembershipRole(workspaceID, userID uuid.UUID, role iam.Role, approver bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, m := range r.memberships {
		if m.WorkspaceID == workspaceID && m.UserID == userID {
			m.Role = role
			m.Approver = approver
			r.memberships[id] = m
			return nil
		}
	}
	return errNotFound
}

func (r *IAMRepo) GetMembershipsForUser(ctx context.Context, userID uuid.UUID) ([]iam.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []iam.Membership
	for _, m := range r.memberships {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *IAMRepo) CreateSession(ctx context.Context, userID uuid.UUID, tokenHash, userAgent string, expiresAt time.Time) (iam.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := iam.Session{
		ID: uuid.New(), UserID: userID, TokenHash: tokenHash, UserAgent: userAgent,
		CreatedAt: time.Now(), ExpiresAt: expiresAt, LastSeenAt: time.Now(),
	}
	r.sessions[tokenHash] = s
	return s, nil
}

func (r *IAMRepo) GetSessionByTokenHash(ctx context.Context, tokenHash string) (iam.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.sessions[tokenHash]
	if !ok || !s.Active(time.Now()) {
		return iam.Session{}, errNotFound
	}
	return s, nil
}

func (r *IAMRepo) RevokeSession(ctx context.Context, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, s := range r.sessions {
		if s.ID == id {
			now := time.Now()
			s.RevokedAt = &now
			r.sessions[hash] = s
		}
	}
	return nil
}

var errNotFound = ports.ErrNotFound

func (r *IAMRepo) ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string, keepSession uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[userID]
	if !ok {
		return errNotFound
	}
	u.PasswordHash = passwordHash
	u.UpdatedAt = time.Now()
	r.users[userID] = u
	now := time.Now()
	for hash, s := range r.sessions {
		if s.UserID == userID && s.ID != keepSession && s.RevokedAt == nil {
			s.RevokedAt = &now
			r.sessions[hash] = s
		}
	}
	return nil
}

func (r *IAMRepo) ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]iam.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []iam.Member{}
	for _, m := range r.memberships {
		if m.WorkspaceID == workspaceID {
			out = append(out, iam.Member{Membership: m, Email: r.users[m.UserID].Email})
		}
	}
	return out, nil
}

// lockedMembers finds the actor's and target's memberships and counts the
// owners; the caller holds r.mu (the fake's stand-in for the row locks).
func (r *IAMRepo) lockedMembers(workspaceID, actorID, targetID uuid.UUID) (actor, target iam.Membership, owners int, found bool) {
	for _, m := range r.memberships {
		if m.WorkspaceID != workspaceID {
			continue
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
	return actor, target, owners, found
}

func (r *IAMRepo) UpdateMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide ports.MemberDecision) (iam.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	actor, target, owners, ok := r.lockedMembers(workspaceID, actorID, targetID)
	if !ok {
		return iam.Member{}, errNotFound
	}
	next, err := decide(actor, target, owners)
	if err != nil {
		return iam.Member{}, err
	}
	target.Role, target.Approver, target.UpdatedAt = next.Role, next.Approver, time.Now()
	r.memberships[target.ID] = target
	return iam.Member{Membership: target, Email: r.users[target.UserID].Email}, nil
}

func (r *IAMRepo) RemoveMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide ports.MemberDecision) (iam.Member, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	actor, target, owners, ok := r.lockedMembers(workspaceID, actorID, targetID)
	if !ok {
		return iam.Member{}, errNotFound
	}
	if _, err := decide(actor, target, owners); err != nil {
		return iam.Member{}, err
	}
	delete(r.memberships, target.ID)
	now := time.Now()
	for hash, s := range r.sessions {
		if s.UserID == targetID && s.RevokedAt == nil {
			s.RevokedAt = &now
			r.sessions[hash] = s
		}
	}
	if r.apiTokens != nil {
		r.apiTokens.mu.Lock()
		for id, t := range r.apiTokens.tokens {
			if t.UserID == targetID && t.WorkspaceID == workspaceID && t.RevokedAt == nil {
				t.RevokedAt = &now
				r.apiTokens.tokens[id] = t
			}
		}
		r.apiTokens.mu.Unlock()
	}
	return iam.Member{Membership: target, Email: r.users[target.UserID].Email}, nil
}

func (r *IAMRepo) CreateInvite(ctx context.Context, inv iam.Invite) (iam.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.usersByMail[strings.ToLower(inv.Email)]; ok {
		return iam.Invite{}, ports.ErrEmailTaken
	}
	now := time.Now()
	for _, i := range r.invites {
		if i.WorkspaceID == inv.WorkspaceID && i.Email == inv.Email && i.Open(now) {
			return iam.Invite{}, ports.ErrInviteExists
		}
	}
	inv.ID = uuid.New()
	inv.CreatedAt = now
	r.invites[inv.ID] = inv
	return inv, nil
}

func (r *IAMRepo) ListOpenInvites(ctx context.Context, workspaceID uuid.UUID) ([]iam.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []iam.Invite{}
	now := time.Now()
	for _, i := range r.invites {
		if i.WorkspaceID == workspaceID && i.Open(now) {
			out = append(out, i)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt.After(out[b].CreatedAt) })
	return out, nil
}

func (r *IAMRepo) RevokeInvite(ctx context.Context, workspaceID, id uuid.UUID) (iam.Invite, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.invites[id]
	if !ok || i.WorkspaceID != workspaceID || i.AcceptedAt != nil || i.RevokedAt != nil {
		return iam.Invite{}, errNotFound
	}
	now := time.Now()
	i.RevokedAt = &now
	r.invites[id] = i
	return i, nil
}

func (r *IAMRepo) openInviteByHash(tokenHash string) (iam.Invite, bool) {
	now := time.Now()
	for _, i := range r.invites {
		if i.TokenHash == tokenHash && i.Open(now) {
			return i, true
		}
	}
	return iam.Invite{}, false
}

func (r *IAMRepo) LookupInvite(ctx context.Context, tokenHash string) (ports.InvitePreview, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.openInviteByHash(tokenHash)
	if !ok {
		return ports.InvitePreview{}, errNotFound
	}
	return ports.InvitePreview{Email: i.Email, Role: i.Role, WorkspaceName: r.workspaces[i.WorkspaceID].Name, ExpiresAt: i.ExpiresAt}, nil
}

func (r *IAMRepo) AcceptInvite(ctx context.Context, tokenHash, passwordHash string) (iam.User, iam.Membership, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i, ok := r.openInviteByHash(tokenHash)
	if !ok {
		return iam.User{}, iam.Membership{}, errNotFound
	}
	if _, taken := r.usersByMail[strings.ToLower(i.Email)]; taken {
		return iam.User{}, iam.Membership{}, ports.ErrEmailTaken
	}
	now := time.Now()
	u := iam.User{ID: uuid.New(), Email: i.Email, PasswordHash: passwordHash, CreatedAt: now, UpdatedAt: now}
	m := iam.Membership{ID: uuid.New(), WorkspaceID: i.WorkspaceID, UserID: u.ID, Role: i.Role, Approver: i.Approver, CreatedAt: now, UpdatedAt: now}
	r.users[u.ID] = u
	r.usersByMail[strings.ToLower(u.Email)] = u.ID
	r.memberships[m.ID] = m
	i.AcceptedAt = &now
	r.invites[i.ID] = i
	return u, m, nil
}
