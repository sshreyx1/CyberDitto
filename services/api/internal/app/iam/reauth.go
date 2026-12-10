package iam

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Reauthenticate checks the signed-in user's current password before an
// action whose effect outlives the session, such as signing a standing
// authorisation (docs/adr/0026). A stolen session cookie alone can't do
// it, and an API token never can. A wrong password is audited as
// "<action>.reauth_failed".
func (s *Service) Reauthenticate(ctx context.Context, ac *AuthContext, password, action string) error {
	if ac == nil || ac.TokenID != nil || ac.SessionID == uuid.Nil {
		return ErrTokenFromToken
	}
	user, err := s.repo.GetUserByID(ctx, ac.User.ID)
	if err != nil {
		return err
	}
	ok, err := s.hasher.Verify(password, user.PasswordHash)
	if errors.Is(err, ErrBusy) {
		return ErrBusy
	}
	if err != nil || !ok {
		_, _ = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, action+".reauth_failed", "user", ac.User.ID.String(), nil)
		return ErrWrongPassword
	}
	return nil
}

// CurrentMembership is the user's membership of the workspace as stored
// now (ports.ErrNotFound once they have left it). Work the server does
// on someone's standing behalf checks this every time, so a removed
// member or a withdrawn approver mark takes effect at once.
func (s *Service) CurrentMembership(ctx context.Context, workspaceID, userID uuid.UUID) (iam.Membership, error) {
	ms, err := s.repo.GetMembershipsForUser(ctx, userID)
	if err != nil {
		return iam.Membership{}, err
	}
	for _, m := range ms {
		if m.WorkspaceID == workspaceID {
			return m, nil
		}
	}
	return iam.Membership{}, ports.ErrNotFound
}
