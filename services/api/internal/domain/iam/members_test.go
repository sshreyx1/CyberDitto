package iam

import (
	"errors"
	"testing"

	"github.com/google/uuid"
)

func member(role Role) Membership {
	return Membership{UserID: uuid.New(), Role: role}
}

func TestCheckMemberUpdate(t *testing.T) {
	owner, owner2, admin, analyst := member(RoleOwner), member(RoleOwner), member(RoleAdmin), member(RoleAnalyst)
	cases := []struct {
		name          string
		actor, target Membership
		owners        int
		role          Role
		want          error
	}{
		{"owner demotes another owner", owner, owner2, 2, RoleAdmin, nil},
		{"owner promotes to owner", owner, analyst, 1, RoleOwner, nil},
		{"admin changes analyst", admin, analyst, 1, RoleViewer, nil},
		{"admin promotes to admin", admin, analyst, 1, RoleAdmin, nil},
		{"self change", owner, owner, 2, RoleAdmin, ErrSelfChange},
		{"admin self change", admin, admin, 1, RoleViewer, ErrSelfChange},
		{"admin grants owner", admin, analyst, 1, RoleOwner, ErrOwnerOnly},
		{"admin modifies owner", admin, owner, 1, RoleOwner, ErrOwnerOnly},
		{"admin demotes owner", admin, owner, 2, RoleAdmin, ErrOwnerOnly},
		{"last owner", owner, owner2, 1, RoleAdmin, ErrLastOwner},
		{"analyst cannot manage", analyst, admin, 1, RoleViewer, ErrNotPermitted},
		{"invalid role", owner, analyst, 1, Role("root"), ErrInvalidRole},
	}
	for _, c := range cases {
		if err := CheckMemberUpdate(c.actor, c.target, c.owners, c.role); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestCheckMemberRemove(t *testing.T) {
	owner, owner2, admin, viewer := member(RoleOwner), member(RoleOwner), member(RoleAdmin), member(RoleViewer)
	cases := []struct {
		name          string
		actor, target Membership
		owners        int
		want          error
	}{
		{"owner removes owner", owner, owner2, 2, nil},
		{"admin removes viewer", admin, viewer, 1, nil},
		{"self", owner, owner, 2, ErrSelfChange},
		{"admin removes owner", admin, owner, 2, ErrOwnerOnly},
		{"last owner", owner, owner2, 1, ErrLastOwner},
		{"viewer cannot manage", viewer, admin, 1, ErrNotPermitted},
	}
	for _, c := range cases {
		if err := CheckMemberRemove(c.actor, c.target, c.owners); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
}

func TestCheckInvite(t *testing.T) {
	if err := CheckInvite(member(RoleAdmin), RoleOwner); !errors.Is(err, ErrOwnerOnly) {
		t.Errorf("admin invites owner: %v", err)
	}
	if err := CheckInvite(member(RoleOwner), RoleOwner); err != nil {
		t.Errorf("owner invites owner: %v", err)
	}
	if err := CheckInvite(member(RoleAdmin), Role("")); !errors.Is(err, ErrInvalidRole) {
		t.Errorf("empty role: %v", err)
	}
	if err := CheckInvite(member(RoleAnalyst), RoleViewer); !errors.Is(err, ErrNotPermitted) {
		t.Errorf("analyst invites: %v", err)
	}
}

func TestSortMembers(t *testing.T) {
	ms := []Member{
		{Membership: Membership{Role: RoleViewer}, Email: "a@x"},
		{Membership: Membership{Role: RoleOwner}, Email: "z@x"},
		{Membership: Membership{Role: RoleAdmin}, Email: "b@x"},
		{Membership: Membership{Role: RoleOwner}, Email: "c@x"},
		{Membership: Membership{Role: RoleAnalyst}, Email: "a@x"},
	}
	SortMembers(ms)
	want := []string{"owner c@x", "owner z@x", "admin b@x", "analyst a@x", "viewer a@x"}
	for i, m := range ms {
		if got := string(m.Role) + " " + m.Email; got != want[i] {
			t.Fatalf("position %d = %q, want %q", i, got, want[i])
		}
	}
}
