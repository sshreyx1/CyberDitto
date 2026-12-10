// Package webauthn is the WebAuthn relying party behind ports.WebAuthn
// (ADR 0022), built on github.com/go-webauthn/webauthn. It only builds
// options and verifies responses; storing passkeys and ceremony state is
// the repository's job.
package webauthn

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	gowebauthn "github.com/go-webauthn/webauthn/webauthn"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Config configures the relying party.
type Config struct {
	// RPID is the relying party id: the console's host name (no scheme or
	// port), e.g. "cyberditto.localhost" or "localhost".
	RPID string
	// RPName is shown by some authenticators ("CyberDitto").
	RPName string
	// Origins are the exact origins the browser may run a ceremony from;
	// each must be RPID or a subdomain of it.
	Origins []string
	// Timeout bounds how long a begun ceremony stays valid.
	Timeout time.Duration
}

// RP is a WebAuthn relying party.
type RP struct {
	wa *gowebauthn.WebAuthn
}

var _ ports.WebAuthn = (*RP)(nil)

// New validates cfg and builds the relying party.
func New(cfg Config) (*RP, error) {
	if cfg.RPID == "" {
		return nil, errors.New("webauthn: relying party id is empty")
	}
	if cfg.RPName == "" {
		cfg.RPName = "CyberDitto"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 5 * time.Minute
	}
	if outside := OriginsOutside(cfg.RPID, cfg.Origins); len(outside) == len(cfg.Origins) {
		return nil, fmt.Errorf("webauthn: no allowed origin is on the relying party id %q", cfg.RPID)
	}
	timeout := gowebauthn.TimeoutConfig{Enforce: true, Timeout: cfg.Timeout, TimeoutUVD: cfg.Timeout}
	wa, err := gowebauthn.New(&gowebauthn.Config{
		RPID:          cfg.RPID,
		RPDisplayName: cfg.RPName,
		RPOrigins:     cfg.Origins,
		// A passkey replaces the password, so it must be discoverable
		// (usernameless sign-in) and the authenticator must verify the
		// user (PIN or biometric): possession plus a local factor.
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification:   protocol.VerificationRequired,
		},
		// No attestation: CyberDitto does not restrict authenticator
		// models, and "none" reveals nothing identifying about the device.
		AttestationPreference: protocol.PreferNoAttestation,
		Timeouts:              gowebauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, fmt.Errorf("webauthn: %w", err)
	}
	return &RP{wa: wa}, nil
}

// DefaultRPID is the host name of the first origin, the console's own.
func DefaultRPID(origins []string) (string, error) {
	if len(origins) == 0 {
		return "", errors.New("webauthn: no origins to derive the relying party id from")
	}
	u, err := url.Parse(origins[0])
	if err != nil || u.Hostname() == "" {
		return "", fmt.Errorf("webauthn: origin %q has no host", origins[0])
	}
	return strings.ToLower(u.Hostname()), nil
}

// OriginsOutside lists the origins a passkey for rpID cannot be used
// from: browsers only allow an origin whose host is rpID or a subdomain.
func OriginsOutside(rpID string, origins []string) []string {
	var out []string
	for _, o := range origins {
		u, err := url.Parse(o)
		host := ""
		if err == nil {
			host = strings.ToLower(u.Hostname())
		}
		if host == "" || (host != rpID && !strings.HasSuffix(host, "."+rpID)) {
			out = append(out, o)
		}
	}
	return out
}

// user adapts ports.PasskeyUser to the library's User. The user handle is
// the account's UUID: random, stable and not personal data.
type user struct{ u ports.PasskeyUser }

func (w user) WebAuthnID() []byte          { id := w.u.ID; return id[:] }
func (w user) WebAuthnName() string        { return w.u.Email }
func (w user) WebAuthnDisplayName() string { return w.u.Email }
func (w user) WebAuthnCredentials() []gowebauthn.Credential {
	out := make([]gowebauthn.Credential, 0, len(w.u.Passkeys))
	for _, p := range w.u.Passkeys {
		out = append(out, credential(p))
	}
	return out
}

func credential(p iam.Passkey) gowebauthn.Credential {
	transports := make([]protocol.AuthenticatorTransport, 0, len(p.Transports))
	for _, t := range p.Transports {
		transports = append(transports, protocol.AuthenticatorTransport(t))
	}
	return gowebauthn.Credential{
		ID:                p.CredentialID,
		PublicKey:         p.PublicKey,
		AttestationFormat: p.AttestationFormat,
		Transport:         transports,
		Flags:             gowebauthn.CredentialFlagsFromMsgpByte(p.Flags),
		Authenticator:     gowebauthn.Authenticator{AAGUID: p.AAGUID, SignCount: p.SignCount},
	}
}

func rejected(err error) error {
	return fmt.Errorf("%w: %w", ports.ErrPasskeyRejected, err)
}

func begin(options any, session *gowebauthn.SessionData) (ports.PasskeyChallenge, error) {
	opts, err := json.Marshal(options)
	if err != nil {
		return ports.PasskeyChallenge{}, err
	}
	state, err := json.Marshal(session)
	if err != nil {
		return ports.PasskeyChallenge{}, err
	}
	return ports.PasskeyChallenge{Options: opts, State: state, Challenge: session.Challenge}, nil
}

func loadSession(state ports.CeremonyState, challenge string) (gowebauthn.SessionData, error) {
	var sd gowebauthn.SessionData
	if challenge == "" {
		return sd, rejected(errors.New("response carries no challenge"))
	}
	raw, err := state(challenge)
	if err != nil {
		return sd, fmt.Errorf("webauthn ceremony: %w", err)
	}
	if err := json.Unmarshal(raw, &sd); err != nil {
		return sd, fmt.Errorf("webauthn ceremony state: %w", err)
	}
	return sd, nil
}

func (r *RP) BeginRegistration(u ports.PasskeyUser) (ports.PasskeyChallenge, error) {
	existing := user{u}.WebAuthnCredentials()
	creation, session, err := r.wa.BeginRegistration(user{u},
		gowebauthn.WithExclusions(gowebauthn.Credentials(existing).CredentialDescriptors()))
	if err != nil {
		return ports.PasskeyChallenge{}, err
	}
	return begin(creation, session)
}

func (r *RP) FinishRegistration(u ports.PasskeyUser, response []byte, state ports.CeremonyState) (iam.Passkey, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return iam.Passkey{}, rejected(err)
	}
	sd, err := loadSession(state, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return iam.Passkey{}, err
	}
	cred, err := r.wa.CreateCredential(user{u}, sd, parsed)
	if err != nil {
		return iam.Passkey{}, rejected(err)
	}
	transports := make([]string, 0, len(cred.Transport))
	for _, t := range cred.Transport {
		transports = append(transports, string(t))
	}
	return iam.Passkey{
		UserID:            u.ID,
		CredentialID:      cred.ID,
		PublicKey:         cred.PublicKey,
		SignCount:         cred.Authenticator.SignCount,
		AAGUID:            cred.Authenticator.AAGUID,
		Transports:        transports,
		Flags:             cred.Flags.MsgpByte(),
		AttestationFormat: cred.AttestationFormat,
	}, nil
}

func (r *RP) BeginLogin() (ports.PasskeyChallenge, error) {
	assertion, session, err := r.wa.BeginDiscoverableLogin(gowebauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return ports.PasskeyChallenge{}, err
	}
	return begin(assertion, session)
}

func (r *RP) FinishLogin(response []byte, state ports.CeremonyState, find func(userHandle, credentialID []byte) (ports.PasskeyUser, error)) (ports.PasskeyUser, iam.Passkey, error) {
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, rejected(err)
	}
	sd, err := loadSession(state, parsed.Response.CollectedClientData.Challenge)
	if err != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, err
	}
	var found ports.PasskeyUser
	var findErr error
	handler := func(rawID, userHandle []byte) (gowebauthn.User, error) {
		found, findErr = find(userHandle, rawID)
		if findErr != nil {
			return nil, findErr
		}
		return user{found}, nil
	}
	_, cred, err := r.wa.ValidatePasskeyLogin(handler, sd, parsed)
	if findErr != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, findErr
	}
	if err != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, rejected(err)
	}
	// A counter that did not go up means two copies of the key may
	// exist; refuse rather than guess which one is genuine.
	if cred.Authenticator.CloneWarning {
		return ports.PasskeyUser{}, iam.Passkey{}, rejected(errors.New("signature counter did not increase"))
	}
	for _, p := range found.Passkeys {
		if string(p.CredentialID) == string(cred.ID) {
			p.SignCount = cred.Authenticator.SignCount
			p.Flags = cred.Flags.MsgpByte()
			return found, p, nil
		}
	}
	return ports.PasskeyUser{}, iam.Passkey{}, rejected(errors.New("credential not found"))
}
