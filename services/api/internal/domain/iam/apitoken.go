package iam

import (
	"time"

	"github.com/google/uuid"
)

// APIToken is a long-lived, read-only credential for non-browser clients
// such as the MCP server. Like sessions, only a hash of the token is
// stored; the plaintext is shown once at creation. A token acts as its
// owner's membership intersected with Scope, so it can never do more than
// its owner — and with ScopeRead, never more than view.
type APIToken struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Name        string
	TokenHash   string
	Scope       Scope
	CreatedAt   time.Time
	ExpiresAt   time.Time
	LastUsedAt  *time.Time
	RevokedAt   *time.Time
}

// APITokenPrefix marks CyberDitto tokens so secret scanners and humans
// can recognise one.
const APITokenPrefix = "cdt_"

// Active reports whether the token can still authenticate.
func (t APIToken) Active(now time.Time) bool {
	return t.RevokedAt == nil && now.Before(t.ExpiresAt)
}
