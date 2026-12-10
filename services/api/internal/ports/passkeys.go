package ports

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// ErrPasskeyExists: that credential is already registered (to anyone).
var ErrPasskeyExists = errors.New("this passkey is already registered")

// ErrPasskeyRejected: the authenticator's response did not verify (wrong
// origin or relying party, bad signature, counter went backwards, ...).
var ErrPasskeyRejected = errors.New("passkey response rejected")

// PasskeyCeremonyKind says which WebAuthn ceremony a stored challenge is for.
type PasskeyCeremonyKind string

const (
	PasskeyRegister PasskeyCeremonyKind = "register"
	PasskeyLogin    PasskeyCeremonyKind = "login"
)

// PasskeyCeremony is the server-side state of a begun WebAuthn ceremony,
// kept until it is finished once or expires (ADR 0021).
type PasskeyCeremony struct {
	Kind PasskeyCeremonyKind
	// UserID is the user registering a passkey; uuid.Nil for a sign-in,
	// where the user is not known until the passkey says who it is.
	UserID uuid.UUID
	// ChallengeHash is a SHA-256 of the challenge, the lookup key.
	ChallengeHash string
	// State is the WebAuthn adapter's opaque ceremony state.
	State     []byte
	ExpiresAt time.Time
}

// PasskeyRepository stores passkeys and ceremony state. Passkeys belong to
// users, which are not workspace-scoped, so nothing here takes a workspace.
type PasskeyRepository interface {
	// ListPasskeys lists a user's passkeys, oldest first.
	ListPasskeys(ctx context.Context, userID uuid.UUID) ([]iam.Passkey, error)
	// CreatePasskey stores p; ErrPasskeyExists if its credential id is
	// already registered.
	CreatePasskey(ctx context.Context, p iam.Passkey) (iam.Passkey, error)
	// DeletePasskey deletes one of userID's passkeys; ErrNotFound if the
	// user has no passkey with that id.
	DeletePasskey(ctx context.Context, userID, id uuid.UUID) (iam.Passkey, error)
	// GetPasskeyByCredentialID finds a passkey by credential id, across
	// users; ErrNotFound if there is none.
	GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (iam.Passkey, error)
	// RecordPasskeyUse saves the counter and flags of a successful sign-in
	// and sets last_used_at.
	RecordPasskeyUse(ctx context.Context, id uuid.UUID, signCount uint32, flags uint8) error

	// SaveCeremony stores a begun ceremony (and drops expired ones).
	SaveCeremony(ctx context.Context, c PasskeyCeremony) error
	// TakeCeremony returns and deletes the unexpired ceremony of that kind
	// whose challenge hashes to challengeHash and that belongs to userID
	// (uuid.Nil for a sign-in), so it can be finished at most once.
	// ErrNotFound if there is none.
	TakeCeremony(ctx context.Context, kind PasskeyCeremonyKind, challengeHash string, userID uuid.UUID) ([]byte, error)
}

// PasskeyUser is a user as a WebAuthn ceremony sees them.
type PasskeyUser struct {
	ID       uuid.UUID
	Email    string
	Passkeys []iam.Passkey
}

// PasskeyChallenge is a begun ceremony: Options go to the browser as-is;
// State and Challenge stay on the server.
type PasskeyChallenge struct {
	Options   json.RawMessage
	State     []byte
	Challenge string
}

// CeremonyState returns the stored state for the challenge a response
// answers (ErrNotFound if it is unknown, used or expired).
type CeremonyState func(challenge string) ([]byte, error)

// WebAuthn runs the WebAuthn relying-party protocol: options, then
// verifying the browser's response. The adapter owns the protocol
// library; the app layer sees only opaque state and domain passkeys.
type WebAuthn interface {
	// BeginRegistration returns creation options for a new discoverable,
	// user-verified passkey, excluding the user's existing ones.
	BeginRegistration(u PasskeyUser) (PasskeyChallenge, error)
	// FinishRegistration verifies a creation response against the
	// ceremony state found by state, and returns the new passkey (no ID,
	// name or timestamps yet). ErrPasskeyRejected if it does not verify;
	// an error from state is returned wrapped.
	FinishRegistration(u PasskeyUser, response []byte, state CeremonyState) (iam.Passkey, error)
	// BeginLogin returns request options for a usernameless sign-in.
	BeginLogin() (PasskeyChallenge, error)
	// FinishLogin verifies an assertion: state finds the ceremony, and
	// find the user named by the response's user handle together with the
	// passkey whose credential id it carries. It returns that user and
	// the passkey with its counter and flags advanced.
	FinishLogin(response []byte, state CeremonyState, find func(userHandle, credentialID []byte) (PasskeyUser, error)) (PasskeyUser, iam.Passkey, error)
}
