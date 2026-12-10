// Package iam implements the identity/access use cases: first-run setup,
// login/logout, and session resolution (docs/MASTER_PLAN.md §5.3 "app"
// layer: depends on domain + ports, no concrete infrastructure imports).
package iam

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

var (
	ErrAlreadyInitialized = errors.New("iam: workspace already initialized")
	ErrInvalidCredentials = errors.New("iam: invalid credentials")
	ErrWeakPassword       = errors.New("iam: password must be at least 12 characters")
	ErrSessionNotFound    = errors.New("iam: session not found or expired")
	ErrNoMembership       = errors.New("iam: user has no workspace membership")
	// ErrSetupCode: first-run setup needs the one-time setup code and it
	// was missing or wrong.
	ErrSetupCode = errors.New("iam: setup code missing or wrong")
)

const (
	minPasswordLen = 12
	// SessionTTL is the absolute session lifetime and SessionIdle the
	// inactivity limit (docs/MASTER_PLAN.md §6.2 "idle + absolute
	// timeouts"; ASVS 4.0.3 V3.3.2 at L2: 12 hours, or 30 minutes idle).
	SessionTTL  = 12 * time.Hour
	SessionIdle = 30 * time.Minute
)

type Service struct {
	apiTokens ports.APITokenRepository // nil: API tokens disabled
	passkeys  ports.PasskeyRepository  // nil: passkeys disabled
	webauthn  ports.WebAuthn
	repo      ports.IAMRepository
	audit     ports.AuditRepository
	hasher    ports.PasswordHasher
	tokens    ports.TokenGenerator
	now       func() time.Time

	// setupCode, when set, must accompany first-run setup, so whoever
	// reaches a fresh public instance first cannot claim it.
	setupCode string

	dummyOnce sync.Once
	dummy     string // a real hash, verified against when the email is unknown
}

func NewService(repo ports.IAMRepository, auditRepo ports.AuditRepository, hasher ports.PasswordHasher, tokens ports.TokenGenerator) *Service {
	return &Service{repo: repo, audit: auditRepo, hasher: hasher, tokens: tokens, now: time.Now}
}

// WithSetupCode requires code for first-run setup (empty: no code).
func (s *Service) WithSetupCode(code string) *Service {
	s.setupCode = code
	return s
}

// SetupCodeRequired reports whether first-run setup needs a setup code.
func (s *Service) SetupCodeRequired() bool { return s.setupCode != "" }

// SetupWithCode is Setup behind the setup code, compared in constant time.
func (s *Service) SetupWithCode(ctx context.Context, code, email, password string) (*SetupResult, error) {
	if s.setupCode != "" && subtle.ConstantTimeCompare([]byte(code), []byte(s.setupCode)) != 1 {
		if init, err := s.IsInitialized(ctx); err == nil && init {
			return nil, ErrAlreadyInitialized
		}
		return nil, ErrSetupCode
	}
	return s.Setup(ctx, email, password)
}

// IsInitialized reports whether the first-run owner account has already
// been created, so the web app can decide whether to show the setup wizard
// or the login page without needing a session.
func (s *Service) IsInitialized(ctx context.Context) (bool, error) {
	count, err := s.repo.CountUsers(ctx)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

type SetupResult struct {
	Workspace  iam.Workspace
	User       iam.User
	Membership iam.Membership
}

// Setup creates the single owner account and its default workspace. It is
// only ever valid once: if any user already exists, CyberDitto refuses to
// run in an "open" state (docs/MASTER_PLAN.md §6.2).
//
// The check and the inserts happen in one serialised transaction
// (SetupOwner), so a request racing the operator's cannot create a second
// owner.
func (s *Service) Setup(ctx context.Context, email, password string) (*SetupResult, error) {
	count, err := s.repo.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrAlreadyInitialized
	}
	if len(password) < minPasswordLen {
		return nil, ErrWeakPassword
	}

	hash, err := s.hasher.Hash(password)
	if err != nil {
		return nil, err
	}

	ws, user, membership, err := s.repo.SetupOwner(ctx, "Default", normaliseEmail(email), hash)
	if errors.Is(err, ports.ErrAlreadySetUp) {
		return nil, ErrAlreadyInitialized
	}
	if err != nil {
		return nil, err
	}

	if _, err := s.audit.Record(ctx, ws.ID, &user.ID, "workspace.setup", "workspace", ws.ID.String(), nil); err != nil {
		return nil, err
	}

	return &SetupResult{Workspace: ws, User: user, Membership: membership}, nil
}

type LoginResult struct {
	Token      string
	ExpiresAt  time.Time
	User       iam.User
	Membership iam.Membership
}

// Login verifies credentials and creates a new session. It returns the same
// ErrInvalidCredentials whether the email doesn't exist or the password is
// wrong, and spends the same hashing time either way, so the API can't be
// used to enumerate registered emails. A wrong password for a real account
// is written to that workspace's audit log.
func (s *Service) Login(ctx context.Context, email, password, userAgent string) (*LoginResult, error) {
	user, err := s.repo.GetUserByEmail(ctx, normaliseEmail(email))
	if err != nil {
		if _, err := s.hasher.Verify(password, s.dummyHash()); errors.Is(err, ErrBusy) {
			return nil, ErrBusy
		}
		return nil, ErrInvalidCredentials
	}

	ok, err := s.hasher.Verify(password, user.PasswordHash)
	if errors.Is(err, ErrBusy) {
		return nil, ErrBusy
	}
	if err != nil || !ok {
		if m, mErr := s.primaryMembership(ctx, user.ID); mErr == nil {
			_, _ = s.audit.Record(ctx, m.WorkspaceID, nil, "session.login_failed", "user", user.ID.String(), nil)
		}
		return nil, ErrInvalidCredentials
	}

	return s.startSession(ctx, user, userAgent, "session.login", nil)
}

// startSession signs user in after a successful sign-in of any kind: a
// new session (never a reused one) and an audit event named action.
func (s *Service) startSession(ctx context.Context, user iam.User, userAgent, action string, meta map[string]any) (*LoginResult, error) {
	membership, err := s.primaryMembership(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	rawToken, err := s.tokens.Generate()
	if err != nil {
		return nil, err
	}
	expiresAt := s.now().Add(SessionTTL)

	if _, err := s.repo.CreateSession(ctx, user.ID, hashToken(rawToken), userAgent, expiresAt); err != nil {
		return nil, err
	}

	if _, err := s.audit.Record(ctx, membership.WorkspaceID, &user.ID, action, "user", user.ID.String(), meta); err != nil {
		return nil, err
	}

	return &LoginResult{Token: rawToken, ExpiresAt: expiresAt, User: user, Membership: membership}, nil
}

// Logout revokes the session behind rawToken. It is intentionally
// idempotent/quiet about an unknown token: callers always clear the cookie
// either way, and a missing session isn't an actionable error for the user.
func (s *Service) Logout(ctx context.Context, rawToken string) error {
	sess, err := s.repo.GetSessionByTokenHash(ctx, hashToken(rawToken))
	if err != nil {
		return nil
	}
	if err := s.repo.RevokeSession(ctx, sess.ID); err != nil {
		return err
	}

	membership, mErr := s.primaryMembership(ctx, sess.UserID)
	if mErr == nil {
		_, _ = s.audit.Record(ctx, membership.WorkspaceID, &sess.UserID, "session.logout", "user", sess.UserID.String(), nil)
	}
	return nil
}

// AuthContext is what middleware attaches to an authenticated request.
// Scope is iam.ScopeFull for a browser session and the token's scope for
// an API token; TokenID is set only for API tokens and SessionID only for
// a browser session.
type AuthContext struct {
	User       iam.User
	Membership iam.Membership
	Scope      iam.Scope
	TokenID    *uuid.UUID
	SessionID  uuid.UUID
}

// Authenticate resolves a raw session-cookie token to the user and their
// (Phase 1: single, primary) workspace membership.
func (s *Service) Authenticate(ctx context.Context, rawToken string) (*AuthContext, error) {
	sess, err := s.repo.GetSessionByTokenHash(ctx, hashToken(rawToken))
	if err != nil {
		return nil, ErrSessionNotFound
	}
	now := s.now()
	if !sess.Active(now) {
		return nil, ErrSessionNotFound
	}
	if !sess.LastSeenAt.IsZero() && now.Sub(sess.LastSeenAt) > SessionIdle {
		_ = s.repo.RevokeSession(ctx, sess.ID)
		return nil, ErrSessionNotFound
	}
	// Best effort: a failed write only makes the idle clock stricter.
	_ = s.repo.TouchSession(ctx, sess.ID)

	user, err := s.repo.GetUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}

	membership, err := s.primaryMembership(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return &AuthContext{User: user, Membership: membership, SessionID: sess.ID}, nil
}

// primaryMembership returns the first workspace a user belongs to. Phase 1
// assumes one workspace per user (the one created at Setup); a workspace
// switcher is future scope once multi-workspace membership is exercised by
// the product, not before.
func (s *Service) primaryMembership(ctx context.Context, userID uuid.UUID) (iam.Membership, error) {
	memberships, err := s.repo.GetMembershipsForUser(ctx, userID)
	if err != nil {
		return iam.Membership{}, err
	}
	if len(memberships) == 0 {
		return iam.Membership{}, ErrNoMembership
	}
	return memberships[0], nil
}

// normaliseEmail lower-cases and trims an address so sign-in is
// case-insensitive and one mailbox cannot hold two accounts.
func normaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// dummyHash is a real hash of a random value, computed once, so a login
// for an unknown email costs the same Argon2id work as a real one.
func (s *Service) dummyHash() string {
	s.dummyOnce.Do(func() {
		if raw, err := s.tokens.Generate(); err == nil {
			s.dummy, _ = s.hasher.Hash(raw)
		}
	})
	return s.dummy
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
