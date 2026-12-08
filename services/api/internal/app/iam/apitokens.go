package iam

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// API token errors.
var (
	ErrAPITokensDisabled = errors.New("iam: API tokens are not configured")
	ErrInvalidTokenName  = errors.New("iam: token name must be 1-80 characters")
	ErrInvalidTokenTTL   = errors.New("iam: token lifetime must be 1-365 days")
	ErrTokenFromToken    = errors.New("iam: API tokens can only be managed from a signed-in session")
)

// DefaultAPITokenTTL is used when a lifetime isn't given.
const DefaultAPITokenTTL = 90 * 24 * time.Hour

const maxAPITokenTTL = 365 * 24 * time.Hour

// WithAPITokens enables read-only API tokens (used by the MCP server).
func (s *Service) WithAPITokens(repo ports.APITokenRepository) *Service {
	s.apiTokens = repo
	return s
}

// CreateAPIToken mints a read-only token for the caller and returns the
// plaintext exactly once. Only a session can mint tokens: a token can
// never be used to extend its own reach or lifetime.
func (s *Service) CreateAPIToken(ctx context.Context, ac *AuthContext, name string, ttl time.Duration) (string, iam.APIToken, error) {
	return s.createToken(ctx, ac, name, ttl, iam.ScopeRead)
}

// CreateUploadToken mints a token that can only upload snapshots, for a
// collector on another machine. It is short-lived by default.
func (s *Service) CreateUploadToken(ctx context.Context, ac *AuthContext, name string, ttl time.Duration) (string, iam.APIToken, error) {
	if ttl == 0 {
		ttl = 24 * time.Hour
	}
	return s.createToken(ctx, ac, name, ttl, iam.ScopeUpload)
}

func (s *Service) createToken(ctx context.Context, ac *AuthContext, name string, ttl time.Duration, scope iam.Scope) (string, iam.APIToken, error) {
	if s.apiTokens == nil {
		return "", iam.APIToken{}, ErrAPITokensDisabled
	}
	if ac.TokenID != nil {
		return "", iam.APIToken{}, ErrTokenFromToken
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		return "", iam.APIToken{}, ErrInvalidTokenName
	}
	if ttl == 0 {
		ttl = DefaultAPITokenTTL
	}
	if ttl < 24*time.Hour || ttl > maxAPITokenTTL {
		return "", iam.APIToken{}, ErrInvalidTokenTTL
	}
	raw, err := s.tokens.Generate()
	if err != nil {
		return "", iam.APIToken{}, err
	}
	raw = iam.APITokenPrefix + raw
	t, err := s.apiTokens.CreateAPIToken(ctx, iam.APIToken{
		WorkspaceID: ac.Membership.WorkspaceID, UserID: ac.User.ID, Name: name,
		TokenHash: hashToken(raw), Scope: scope, ExpiresAt: s.now().Add(ttl),
	})
	if err != nil {
		return "", iam.APIToken{}, err
	}
	if _, err := s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "api_token.create", "api_token", t.ID.String(),
		map[string]any{"name": name, "scope": string(t.Scope), "expires_at": t.ExpiresAt}); err != nil {
		return "", iam.APIToken{}, err
	}
	return raw, t, nil
}

// ListAPITokens lists the caller's own tokens (hashes never leave here).
func (s *Service) ListAPITokens(ctx context.Context, ac *AuthContext) ([]iam.APIToken, error) {
	if s.apiTokens == nil {
		return nil, ErrAPITokensDisabled
	}
	all, err := s.apiTokens.ListAPITokens(ctx, ac.User.ID)
	if err != nil {
		return nil, err
	}
	out := make([]iam.APIToken, 0, len(all))
	for _, t := range all {
		if t.WorkspaceID == ac.Membership.WorkspaceID {
			t.TokenHash = ""
			out = append(out, t)
		}
	}
	return out, nil
}

// RevokeAPIToken revokes one of the caller's tokens.
func (s *Service) RevokeAPIToken(ctx context.Context, ac *AuthContext, id uuid.UUID) error {
	if s.apiTokens == nil {
		return ErrAPITokensDisabled
	}
	if ac.TokenID != nil {
		return ErrTokenFromToken
	}
	if err := s.apiTokens.RevokeAPIToken(ctx, ac.User.ID, id, s.now()); err != nil {
		return err
	}
	_, err := s.audit.Record(ctx, ac.Membership.WorkspaceID, &ac.User.ID, "api_token.revoke", "api_token", id.String(), nil)
	return err
}

// AuthenticateAPIToken resolves an Authorization: Bearer token. The
// result carries the token's scope, which the HTTP layer intersects with
// the owner's role on every request.
func (s *Service) AuthenticateAPIToken(ctx context.Context, raw string) (*AuthContext, error) {
	if s.apiTokens == nil || !strings.HasPrefix(raw, iam.APITokenPrefix) {
		return nil, ErrSessionNotFound
	}
	t, err := s.apiTokens.GetAPITokenByHash(ctx, hashToken(raw))
	if err != nil || !t.Active(s.now()) {
		return nil, ErrSessionNotFound
	}
	user, err := s.repo.GetUserByID(ctx, t.UserID)
	if err != nil {
		return nil, ErrSessionNotFound
	}
	memberships, err := s.repo.GetMembershipsForUser(ctx, user.ID)
	if err != nil {
		return nil, err
	}
	for _, m := range memberships {
		if m.WorkspaceID == t.WorkspaceID {
			_ = s.apiTokens.TouchAPIToken(ctx, t.ID, s.now())
			id := t.ID
			return &AuthContext{User: user, Membership: m, Scope: t.Scope, TokenID: &id}, nil
		}
	}
	// The owner left the workspace: the token dies with the membership.
	return nil, ErrSessionNotFound
}
