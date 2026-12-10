package iam

import (
	"context"
	"errors"
	"net/mail"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Account and membership-management errors (rule violations come from the
// domain: iam.ErrSelfChange, iam.ErrOwnerOnly, iam.ErrLastOwner, ...).
var (
	ErrWrongPassword = errors.New("iam: current password is wrong")
	ErrInvalidEmail  = errors.New("iam: enter a valid email address")
)

// InviteTTL is how long an invite link stays valid.
const InviteTTL = 7 * 24 * time.Hour

// ChangePassword replaces the caller's password after checking the current
// one, and signs out every other session (the current one stays). Only a
// browser session can do this, never an API token.
func (s *Service) ChangePassword(ctx context.Context, ac *AuthContext, current, next string) error {
	if ac.TokenID != nil || ac.SessionID == uuid.Nil {
		return ErrTokenFromToken
	}
	if len(next) < minPasswordLen {
		return ErrWeakPassword
	}
	user, err := s.repo.GetUserByID(ctx, ac.User.ID)
	if err != nil {
		return err
	}
	ok, err := s.hasher.Verify(current, user.PasswordHash)
	if errors.Is(err, ErrBusy) {
		return ErrBusy
	}
	if err != nil || !ok {
		_, _ = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "user.password_change_failed", "user", ac.User.ID.String(), nil)
		return ErrWrongPassword
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}
	if err := s.repo.ChangePassword(ctx, ac.User.ID, hash, ac.SessionID); err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "user.password_change", "user", ac.User.ID.String(), nil)
	return err
}

// MemberList is the members page: invites is empty unless the caller can
// manage members.
type MemberList struct {
	Members []iam.Member
	Invites []iam.Invite
}

// ListMembers lists the caller's workspace members, and its open invites
// when the caller's credential can manage members.
func (s *Service) ListMembers(ctx context.Context, ac *AuthContext) (MemberList, error) {
	if !iam.CanScoped(ac.Membership, ac.Scope, iam.CapViewWorkspace) {
		return MemberList{}, iam.ErrNotPermitted
	}
	members, err := s.repo.ListMembers(ctx, ac.Membership.WorkspaceID)
	if err != nil {
		return MemberList{}, err
	}
	iam.SortMembers(members)
	out := MemberList{Members: members, Invites: []iam.Invite{}}
	if iam.CanScoped(ac.Membership, ac.Scope, iam.CapManageMembers) {
		invites, err := s.repo.ListOpenInvites(ctx, ac.Membership.WorkspaceID)
		if err != nil {
			return MemberList{}, err
		}
		now := s.now()
		for _, inv := range invites {
			if inv.Open(now) {
				inv.TokenHash = ""
				out.Invites = append(out.Invites, inv)
			}
		}
	}
	return out, nil
}

// CreateInvite creates an invite and returns its plaintext token exactly
// once; only its hash is stored. Session only.
func (s *Service) CreateInvite(ctx context.Context, ac *AuthContext, email string, role iam.Role, approver bool) (string, iam.Invite, error) {
	if ac.TokenID != nil {
		return "", iam.Invite{}, ErrTokenFromToken
	}
	if err := iam.CheckInvite(ac.Membership, role); err != nil {
		return "", iam.Invite{}, err
	}
	email = normaliseEmail(email)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 254 {
		return "", iam.Invite{}, ErrInvalidEmail
	}
	raw, err := s.tokens.Generate()
	if err != nil {
		return "", iam.Invite{}, err
	}
	inv, err := s.repo.CreateInvite(ctx, iam.Invite{
		WorkspaceID: ac.Membership.WorkspaceID, Email: email, Role: role, Approver: approver,
		TokenHash: hashToken(raw), CreatedBy: ac.User.ID, ExpiresAt: s.now().Add(InviteTTL),
	})
	if err != nil {
		return "", iam.Invite{}, err
	}
	inv.TokenHash = ""
	if _, err := s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "member.invite", "invite", inv.ID.String(),
		map[string]any{"email": inv.Email, "role": string(inv.Role), "approver": inv.Approver, "expires_at": inv.ExpiresAt}); err != nil {
		return "", iam.Invite{}, err
	}
	return raw, inv, nil
}

// RevokeInvite revokes an open invite in the caller's workspace.
func (s *Service) RevokeInvite(ctx context.Context, ac *AuthContext, id uuid.UUID) error {
	if !iam.CanScoped(ac.Membership, ac.Scope, iam.CapManageMembers) {
		return iam.ErrNotPermitted
	}
	inv, err := s.repo.RevokeInvite(ctx, ac.Membership.WorkspaceID, id)
	if err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "member.invite_revoke", "invite", id.String(),
		map[string]any{"email": inv.Email})
	return err
}

// UpdateMember changes a member's role and/or approver flag. The rules
// (iam.CheckMemberUpdate) are checked against the rows as they are when
// the change is written, not as they were when the caller signed in.
func (s *Service) UpdateMember(ctx context.Context, ac *AuthContext, userID uuid.UUID, role *iam.Role, approver *bool) (iam.Member, error) {
	if ac.TokenID != nil {
		return iam.Member{}, ErrTokenFromToken
	}
	if role != nil && !role.Valid() {
		return iam.Member{}, iam.ErrInvalidRole
	}
	var before iam.Membership
	m, err := s.repo.UpdateMember(ctx, ac.Membership.WorkspaceID, ac.User.ID, userID,
		func(actor, target iam.Membership, owners int) (iam.Membership, error) {
			before = target
			next := target
			if role != nil {
				next.Role = *role
			}
			if approver != nil {
				next.Approver = *approver
			}
			if err := iam.CheckMemberUpdate(actor, target, owners, next.Role); err != nil {
				return iam.Membership{}, err
			}
			return next, nil
		})
	if err != nil {
		return iam.Member{}, err
	}
	if _, err := s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "member.update", "user", userID.String(),
		map[string]any{
			"email": m.Email, "role_before": string(before.Role), "role": string(m.Role),
			"approver_before": before.Approver, "approver": m.Approver,
		}); err != nil {
		return iam.Member{}, err
	}
	return m, nil
}

// RemoveMember removes a member from the caller's workspace and revokes
// their sessions and API tokens.
func (s *Service) RemoveMember(ctx context.Context, ac *AuthContext, userID uuid.UUID) error {
	if ac.TokenID != nil {
		return ErrTokenFromToken
	}
	m, err := s.repo.RemoveMember(ctx, ac.Membership.WorkspaceID, ac.User.ID, userID,
		func(actor, target iam.Membership, owners int) (iam.Membership, error) {
			return target, iam.CheckMemberRemove(actor, target, owners)
		})
	if err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "member.remove", "user", userID.String(),
		map[string]any{"email": m.Email, "role": string(m.Role)})
	return err
}

// LookupInvite previews an invite by its plaintext token. Every invite
// that cannot be accepted gives the same ports.ErrNotFound.
func (s *Service) LookupInvite(ctx context.Context, rawToken string) (ports.InvitePreview, error) {
	if rawToken == "" {
		return ports.InvitePreview{}, ports.ErrNotFound
	}
	return s.repo.LookupInvite(ctx, hashToken(rawToken))
}

// AcceptInvite creates the invited account with password, joins it to the
// invite's workspace and signs it in. An invite is accepted at most once.
func (s *Service) AcceptInvite(ctx context.Context, rawToken, password, userAgent string) (*LoginResult, error) {
	if _, err := s.LookupInvite(ctx, rawToken); err != nil {
		return nil, err
	}
	if len(password) < minPasswordLen {
		return nil, ErrWeakPassword
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return nil, err
	}
	user, membership, err := s.repo.AcceptInvite(ctx, hashToken(rawToken), hash)
	if err != nil {
		return nil, err
	}
	raw, err := s.tokens.Generate()
	if err != nil {
		return nil, err
	}
	expiresAt := s.now().Add(SessionTTL)
	if _, err := s.repo.CreateSession(ctx, user.ID, hashToken(raw), userAgent, expiresAt); err != nil {
		return nil, err
	}
	if _, err := s.audit.Record(ctx, membership.WorkspaceID, &user.ID, "invite.accept", "user", user.ID.String(),
		map[string]any{"email": user.Email, "role": string(membership.Role), "approver": membership.Approver}); err != nil {
		return nil, err
	}
	return &LoginResult{Token: raw, ExpiresAt: expiresAt, User: user, Membership: membership}, nil
}
