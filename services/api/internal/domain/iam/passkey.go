package iam

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Passkey is a WebAuthn credential registered to a user (ADR 0021). The
// private key never leaves the user's authenticator; the server keeps the
// public key and the bookkeeping WebAuthn needs to verify a later
// sign-in. Passkeys belong to a user, not a workspace, like sessions.
type Passkey struct {
	ID     uuid.UUID
	UserID uuid.UUID
	// Name is the label the user gave it ("Work laptop").
	Name string
	// CredentialID is the authenticator's credential id (unique).
	CredentialID []byte
	// PublicKey is the credential public key, COSE-encoded.
	PublicKey []byte
	// SignCount is the last signature counter seen (0 for authenticators
	// that do not count, as most synced passkeys).
	SignCount uint32
	// AAGUID identifies the authenticator model (all zero when withheld).
	AAGUID []byte
	// Transports are the authenticator's hints ("internal", "usb", ...).
	Transports []string
	// Flags is the authenticator-data flag byte recorded for the
	// credential (user verified, backup eligible, backup state). WebAuthn
	// requires backup eligibility to stay the same at every sign-in.
	Flags uint8
	// AttestationFormat is the attestation statement format ("none" for
	// almost every passkey; attestation is not requested).
	AttestationFormat string
	CreatedAt         time.Time
	LastUsedAt        *time.Time
}

// MaxPasskeysPerUser bounds how many passkeys one account can hold.
const MaxPasskeysPerUser = 20

// DefaultPasskeyName is used when a passkey is saved without a name.
const DefaultPasskeyName = "Passkey"

const maxPasskeyNameLen = 64

var (
	ErrInvalidPasskeyName = errors.New("passkey name must be at most 64 characters")
	ErrTooManyPasskeys    = errors.New("an account can have at most 20 passkeys; remove one first")
)

// NormalisePasskeyName trims name, defaults an empty one and rejects one
// that is too long or holds control characters.
func NormalisePasskeyName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return DefaultPasskeyName, nil
	}
	if utf8.RuneCountInString(name) > maxPasskeyNameLen || !utf8.ValidString(name) {
		return "", ErrInvalidPasskeyName
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidPasskeyName
		}
	}
	return name, nil
}
