package iam

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Passkey errors (ADR 0022).
var (
	ErrPasskeysDisabled = errors.New("iam: passkeys are not configured")
	// ErrPasskeyExpired: the registration was not begun, was already
	// finished, or took longer than PasskeyCeremonyTTL.
	ErrPasskeyExpired = errors.New("iam: the passkey request expired or was already used; start again")
	// ErrPasskeyInvalid: the authenticator's answer did not verify.
	ErrPasskeyInvalid = errors.New("iam: the passkey could not be verified")
)

// PasskeyCeremonyTTL is how long a begun registration or sign-in can be
// finished. The browser's own prompt times out at the same moment.
const PasskeyCeremonyTTL = 5 * time.Minute

// WithPasskeys enables passkeys: repo stores them and ceremony state, wa
// runs the WebAuthn protocol.
func (s *Service) WithPasskeys(repo ports.PasskeyRepository, wa ports.WebAuthn) *Service {
	s.passkeys = repo
	s.webauthn = wa
	return s
}

// PasskeysEnabled reports whether passkeys are configured.
func (s *Service) PasskeysEnabled() bool { return s.passkeys != nil && s.webauthn != nil }

// passkeyCaller allows a signed-in browser session only: an API token can
// neither see nor change the credentials that sign its owner in.
func (s *Service) passkeyCaller(ac *AuthContext) error {
	if ac == nil || ac.TokenID != nil || ac.SessionID == uuid.Nil {
		return ErrTokenFromToken
	}
	if !s.PasskeysEnabled() {
		return ErrPasskeysDisabled
	}
	return nil
}

func (s *Service) takeCeremony(ctx context.Context, kind ports.PasskeyCeremonyKind, userID uuid.UUID) ports.CeremonyState {
	return func(challenge string) ([]byte, error) {
		return s.passkeys.TakeCeremony(ctx, kind, hashToken(challenge), userID)
	}
}

func (s *Service) saveCeremony(ctx context.Context, kind ports.PasskeyCeremonyKind, userID uuid.UUID, ch ports.PasskeyChallenge) error {
	return s.passkeys.SaveCeremony(ctx, ports.PasskeyCeremony{
		Kind: kind, UserID: userID, ChallengeHash: hashToken(ch.Challenge), State: ch.State,
		ExpiresAt: s.now().Add(PasskeyCeremonyTTL),
	})
}

// ListPasskeys lists the caller's own passkeys.
func (s *Service) ListPasskeys(ctx context.Context, ac *AuthContext) ([]iam.Passkey, error) {
	if err := s.passkeyCaller(ac); err != nil {
		return nil, err
	}
	return s.passkeys.ListPasskeys(ctx, ac.User.ID)
}

func (s *Service) passkeyUser(ctx context.Context, ac *AuthContext) (ports.PasskeyUser, error) {
	existing, err := s.passkeys.ListPasskeys(ctx, ac.User.ID)
	if err != nil {
		return ports.PasskeyUser{}, err
	}
	if len(existing) >= iam.MaxPasskeysPerUser {
		return ports.PasskeyUser{}, iam.ErrTooManyPasskeys
	}
	return ports.PasskeyUser{ID: ac.User.ID, Email: ac.User.Email, Passkeys: existing}, nil
}

// BeginPasskeyRegistration returns the options for navigator.credentials
// .create and remembers the challenge for PasskeyCeremonyTTL.
func (s *Service) BeginPasskeyRegistration(ctx context.Context, ac *AuthContext) (json.RawMessage, error) {
	if err := s.passkeyCaller(ac); err != nil {
		return nil, err
	}
	u, err := s.passkeyUser(ctx, ac)
	if err != nil {
		return nil, err
	}
	ch, err := s.webauthn.BeginRegistration(u)
	if err != nil {
		return nil, err
	}
	if err := s.saveCeremony(ctx, ports.PasskeyRegister, ac.User.ID, ch); err != nil {
		return nil, err
	}
	return ch.Options, nil
}

// ConfirmPassword checks the signed-in user's current password before a
// passkey is added. Without it, someone holding a stolen session cookie
// could register their own passkey and keep access after the password is
// changed; with it, adding a sign-in method needs what the session alone
// does not prove.
func (s *Service) ConfirmPassword(ctx context.Context, ac *AuthContext, password string) error {
	if err := s.passkeyCaller(ac); err != nil {
		return err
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
		_, _ = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "passkey.register_reauth_failed", "user", ac.User.ID.String(), nil)
		return ErrWrongPassword
	}
	return nil
}

// FinishPasskeyRegistration verifies the browser's answer to a challenge
// this user began, and saves the passkey under name.
func (s *Service) FinishPasskeyRegistration(ctx context.Context, ac *AuthContext, name string, response []byte) (iam.Passkey, error) {
	if err := s.passkeyCaller(ac); err != nil {
		return iam.Passkey{}, err
	}
	name, err := iam.NormalisePasskeyName(name)
	if err != nil {
		return iam.Passkey{}, err
	}
	u, err := s.passkeyUser(ctx, ac)
	if err != nil {
		return iam.Passkey{}, err
	}
	pk, err := s.webauthn.FinishRegistration(u, response, s.takeCeremony(ctx, ports.PasskeyRegister, ac.User.ID))
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return iam.Passkey{}, ErrPasskeyExpired
	case errors.Is(err, ports.ErrPasskeyRejected):
		return iam.Passkey{}, ErrPasskeyInvalid
	case err != nil:
		return iam.Passkey{}, err
	}
	pk.UserID = ac.User.ID
	pk.Name = name
	pk, err = s.passkeys.CreatePasskey(ctx, pk)
	if err != nil {
		return iam.Passkey{}, err
	}
	if _, err := s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "passkey.register", "passkey", pk.ID.String(),
		map[string]any{"name": pk.Name}); err != nil {
		return iam.Passkey{}, err
	}
	return pk, nil
}

// DeletePasskey removes one of the caller's own passkeys.
func (s *Service) DeletePasskey(ctx context.Context, ac *AuthContext, id uuid.UUID) error {
	if err := s.passkeyCaller(ac); err != nil {
		return err
	}
	pk, err := s.passkeys.DeletePasskey(ctx, ac.User.ID, id)
	if err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "passkey.delete", "passkey", pk.ID.String(),
		map[string]any{"name": pk.Name})
	return err
}

// BeginPasskeyLogin returns the options for a usernameless
// navigator.credentials.get. No account is named, so nothing is revealed.
func (s *Service) BeginPasskeyLogin(ctx context.Context) (json.RawMessage, error) {
	if !s.PasskeysEnabled() {
		return nil, ErrPasskeysDisabled
	}
	ch, err := s.webauthn.BeginLogin()
	if err != nil {
		return nil, err
	}
	if err := s.saveCeremony(ctx, ports.PasskeyLogin, uuid.Nil, ch); err != nil {
		return nil, err
	}
	return ch.Options, nil
}

// FinishPasskeyLogin verifies an assertion and, if it is good, signs its
// user in exactly as a password would. Every failure that is about the
// credential (unknown, expired challenge, bad signature) is
// ErrInvalidCredentials; one for a real account is audited.
func (s *Service) FinishPasskeyLogin(ctx context.Context, response []byte, userAgent string) (*LoginResult, error) {
	if !s.PasskeysEnabled() {
		return nil, ErrPasskeysDisabled
	}
	var known *iam.User
	find := func(userHandle, credentialID []byte) (ports.PasskeyUser, error) {
		userID, err := uuid.FromBytes(userHandle)
		if err != nil {
			return ports.PasskeyUser{}, ports.ErrNotFound
		}
		pk, err := s.passkeys.GetPasskeyByCredentialID(ctx, credentialID)
		if err != nil {
			return ports.PasskeyUser{}, err
		}
		// The credential must belong to the account the authenticator
		// names; otherwise it is as good as unknown.
		if pk.UserID != userID {
			return ports.PasskeyUser{}, ports.ErrNotFound
		}
		user, err := s.repo.GetUserByID(ctx, userID)
		if err != nil {
			return ports.PasskeyUser{}, err
		}
		known = &user
		return ports.PasskeyUser{ID: user.ID, Email: user.Email, Passkeys: []iam.Passkey{pk}}, nil
	}
	u, pk, err := s.webauthn.FinishLogin(response, s.takeCeremony(ctx, ports.PasskeyLogin, uuid.Nil), find)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) || errors.Is(err, ports.ErrPasskeyRejected) {
			if known != nil {
				if m, mErr := s.primaryMembership(ctx, known.ID); mErr == nil {
					_, _ = s.audit.Record(ctx, m.WorkspaceID, nil, "passkey.login_failed", "user", known.ID.String(), nil)
				}
			}
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if err := s.passkeys.RecordPasskeyUse(ctx, pk.ID, pk.SignCount, pk.Flags); err != nil {
		return nil, err
	}
	user := iam.User{ID: u.ID, Email: u.Email}
	if known != nil {
		user = *known
	}
	return s.startSession(ctx, user, userAgent, "passkey.login", map[string]any{"passkey_id": pk.ID.String(), "passkey_name": pk.Name})
}
