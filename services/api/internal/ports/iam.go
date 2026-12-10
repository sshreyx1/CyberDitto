// Package ports defines the interfaces application use cases depend on;
// concrete I/O lives in internal/adapters (docs/MASTER_PLAN.md §5.1, §5.8).
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// ErrAlreadySetUp is returned by SetupOwner once any user exists.
var ErrAlreadySetUp = errors.New("already set up")

// ErrEmailTaken: an account with that email already exists (one workspace
// per user today, so an existing account cannot be invited).
var ErrEmailTaken = errors.New("an account with this email already exists")

// ErrInviteExists: the workspace already has an open invite for that email.
var ErrInviteExists = errors.New("an open invite for this email already exists")

// InvitePreview is what an invite link reveals before it is accepted.
type InvitePreview struct {
	Email         string
	Role          iam.Role
	WorkspaceName string
	ExpiresAt     time.Time
}

// MemberDecision decides a membership change from the current rows, read
// under the lock the change is written under: the acting member, the
// target and the workspace's number of owners. A zero actor means the
// actor is no longer a member.
type MemberDecision func(actor, target iam.Membership, owners int) (iam.Membership, error)

// IAMRepository persists identity/access state. Workspace-scoped methods
// take the workspace explicitly so the adapter can enforce Postgres RLS
// (docs/MASTER_PLAN.md §6.2) rather than trusting the caller.
type IAMRepository interface {
	CountUsers(ctx context.Context) (int64, error)
	// SetupOwner creates the first workspace, its owner and the owner's
	// membership atomically, and returns ErrAlreadySetUp if any user exists.
	// Concurrent calls are serialised, so exactly one can succeed.
	SetupOwner(ctx context.Context, workspaceName, email, passwordHash string) (iam.Workspace, iam.User, iam.Membership, error)
	// TouchSession records activity for the idle timeout (rate-limited by
	// the adapter to one write a minute per session).
	TouchSession(ctx context.Context, id uuid.UUID) error
	CreateWorkspace(ctx context.Context, name string) (iam.Workspace, error)
	CreateUser(ctx context.Context, email, passwordHash string) (iam.User, error)
	GetUserByEmail(ctx context.Context, email string) (iam.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (iam.User, error)
	CreateMembership(ctx context.Context, workspaceID, userID uuid.UUID, role iam.Role, approver bool) (iam.Membership, error)
	GetMembershipsForUser(ctx context.Context, userID uuid.UUID) ([]iam.Membership, error)
	CreateSession(ctx context.Context, userID uuid.UUID, tokenHash, userAgent string, expiresAt time.Time) (iam.Session, error)
	GetSessionByTokenHash(ctx context.Context, tokenHash string) (iam.Session, error)
	RevokeSession(ctx context.Context, id uuid.UUID) error

	// ChangePassword stores a new password hash and revokes every session
	// of the user except keepSession, atomically.
	ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string, keepSession uuid.UUID) error

	// ListMembers lists a workspace's members with their emails.
	ListMembers(ctx context.Context, workspaceID uuid.UUID) ([]iam.Member, error)
	// UpdateMember locks the workspace's memberships, asks decide for the
	// target's new row (only Role and Approver are written) and saves it.
	// ErrNotFound if target is not a member.
	UpdateMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide MemberDecision) (iam.Member, error)
	// RemoveMember locks the workspace's memberships, asks decide (its
	// returned row is ignored) and deletes the target's membership,
	// revoking the target's sessions and this workspace's API tokens in
	// the same transaction. ErrNotFound if target is not a member.
	RemoveMember(ctx context.Context, workspaceID, actorID, targetID uuid.UUID, decide MemberDecision) (iam.Member, error)

	// CreateInvite stores inv (TokenHash set, never the plaintext).
	// ErrEmailTaken if the email has an account, ErrInviteExists if the
	// workspace has an open invite for it.
	CreateInvite(ctx context.Context, inv iam.Invite) (iam.Invite, error)
	// ListOpenInvites lists the workspace's unaccepted, unrevoked,
	// unexpired invites, newest first.
	ListOpenInvites(ctx context.Context, workspaceID uuid.UUID) ([]iam.Invite, error)
	// RevokeInvite revokes an open invite; ErrNotFound if there is none.
	RevokeInvite(ctx context.Context, workspaceID, id uuid.UUID) (iam.Invite, error)
	// LookupInvite previews an open invite by token hash, across
	// workspaces; ErrNotFound for unknown, expired, revoked or accepted.
	LookupInvite(ctx context.Context, tokenHash string) (InvitePreview, error)
	// AcceptInvite atomically and at most once turns an open invite into
	// a user and membership. ErrNotFound if the invite is not open,
	// ErrEmailTaken if its email has meanwhile got an account.
	AcceptInvite(ctx context.Context, tokenHash, passwordHash string) (iam.User, iam.Membership, error)
}

// PasswordHasher hashes and verifies passwords. The adapter owns the
// algorithm choice (Argon2id, docs/MASTER_PLAN.md §6.2) and its parameters;
// the app layer only ever sees opaque hash strings.
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(password, hash string) (bool, error)
}

// TokenGenerator produces cryptographically random, URL-safe session
// tokens. The app layer never sees raw bytes, only the encoded string.
type TokenGenerator interface {
	Generate() (string, error)
}
