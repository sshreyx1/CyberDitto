package iam

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Member is a membership together with the member's sign-in email, as the
// members page lists it.
type Member struct {
	Membership
	Email string
}

// Invite lets someone without an account join a workspace with a given
// role. Like sessions, only a hash of the invite token is stored; the
// plaintext is shown once, to the member who created it, as a link.
type Invite struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Email       string
	Role        Role
	Approver    bool
	TokenHash   string
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	ExpiresAt   time.Time
	AcceptedAt  *time.Time
	RevokedAt   *time.Time
}

// Open reports whether the invite can still be accepted.
func (i Invite) Open(now time.Time) bool {
	return i.AcceptedAt == nil && i.RevokedAt == nil && now.Before(i.ExpiresAt)
}

// Membership-management rule violations. Handlers map ErrInvalidRole to
// 422, ErrNotPermitted/ErrSelfChange/ErrOwnerOnly to 403 and ErrLastOwner
// to 409.
var (
	ErrInvalidRole  = errors.New("role must be one of owner, admin, analyst or viewer")
	ErrNotPermitted = errors.New("your role does not allow managing members")
	ErrSelfChange   = errors.New("you cannot change or remove your own membership; ask another owner")
	ErrOwnerOnly    = errors.New("only an owner can grant the owner role or change an owner")
	ErrLastOwner    = errors.New("the workspace must keep at least one owner")
)

// CheckInvite reports whether actor may invite someone as role.
func CheckInvite(actor Membership, role Role) error {
	if !Can(actor, CapManageMembers) {
		return ErrNotPermitted
	}
	if !role.Valid() {
		return ErrInvalidRole
	}
	if role == RoleOwner && actor.Role != RoleOwner {
		return ErrOwnerOnly
	}
	return nil
}

// CheckMemberUpdate reports whether actor may set target's role to
// newRole. owners is the workspace's current number of owners. actor and
// target must be the current rows, read under the same lock that the
// change is written under.
func CheckMemberUpdate(actor, target Membership, owners int, newRole Role) error {
	if !Can(actor, CapManageMembers) {
		return ErrNotPermitted
	}
	if !newRole.Valid() {
		return ErrInvalidRole
	}
	if actor.UserID == target.UserID {
		return ErrSelfChange
	}
	if actor.Role != RoleOwner && (target.Role == RoleOwner || newRole == RoleOwner) {
		return ErrOwnerOnly
	}
	if target.Role == RoleOwner && newRole != RoleOwner && owners <= 1 {
		return ErrLastOwner
	}
	return nil
}

// CheckMemberRemove reports whether actor may remove target from the
// workspace (same rules as CheckMemberUpdate).
func CheckMemberRemove(actor, target Membership, owners int) error {
	if !Can(actor, CapManageMembers) {
		return ErrNotPermitted
	}
	if actor.UserID == target.UserID {
		return ErrSelfChange
	}
	if actor.Role != RoleOwner && target.Role == RoleOwner {
		return ErrOwnerOnly
	}
	if target.Role == RoleOwner && owners <= 1 {
		return ErrLastOwner
	}
	return nil
}

// roleRank orders roles from most to least privileged.
func roleRank(r Role) int {
	switch r {
	case RoleOwner:
		return 0
	case RoleAdmin:
		return 1
	case RoleAnalyst:
		return 2
	case RoleViewer:
		return 3
	default:
		return 4
	}
}

// SortMembers orders members owner, admin, analyst, viewer, then by email.
func SortMembers(members []Member) {
	slices.SortStableFunc(members, func(a, b Member) int {
		if d := roleRank(a.Role) - roleRank(b.Role); d != 0 {
			return d
		}
		return strings.Compare(a.Email, b.Email)
	})
}
