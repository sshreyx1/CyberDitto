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
