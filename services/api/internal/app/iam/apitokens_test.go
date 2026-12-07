package iam

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

func tokenFixture(t *testing.T) (*Service, *fake.IAMRepo, *AuthContext) {
	t.Helper()
	ctx := context.Background()
	repo := fake.NewIAMRepo()
	svc := NewService(repo, fake.NewAuditRepo(), nil, token.New()).WithAPITokens(fake.NewAPITokenRepo())
	ws, _ := repo.CreateWorkspace(ctx, "ws")
	u, _ := repo.CreateUser(ctx, "a@example.com", "h")
	m, _ := repo.CreateMembership(ctx, ws.ID, u.ID, iam.RoleAnalyst, false)
	return svc, repo, &AuthContext{User: u, Membership: m}
}

func TestAPIToken_CreateAuthenticateIsReadScoped(t *testing.T) {
	svc, _, ac := tokenFixture(t)
	ctx := context.Background()
	raw, tok, err := svc.CreateAPIToken(ctx, ac, " mcp ", 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(raw, iam.APITokenPrefix) || tok.Name != "mcp" || tok.Scope != iam.ScopeRead {
		t.Fatalf("token = %q %+v", raw, tok)
	}
	if strings.Contains(tok.TokenHash, raw) || tok.TokenHash == raw {
		t.Fatal("plaintext stored")
	}
	got, err := svc.AuthenticateAPIToken(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.Scope != iam.ScopeRead || got.TokenID == nil || got.User.ID != ac.User.ID {
		t.Fatalf("auth = %+v", got)
	}
	if iam.CanScoped(got.Membership, got.Scope, iam.CapRunEmulation) {
		t.Fatal("a read token can run emulation")
	}
	// A token can't mint or revoke tokens.
	if _, _, err := svc.CreateAPIToken(ctx, got, "x", 0); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("token minted a token: %v", err)
	}
	if err := svc.RevokeAPIToken(ctx, got, tok.ID); !errors.Is(err, ErrTokenFromToken) {
		t.Fatalf("token revoked a token: %v", err)
	}
	list, _ := svc.ListAPITokens(ctx, ac)
	if len(list) != 1 || list[0].TokenHash != "" || list[0].LastUsedAt == nil {
		t.Fatalf("list = %+v", list)
	}
}

func TestAPIToken_RejectsRevokedExpiredAndForeign(t *testing.T) {
	svc, _, ac := tokenFixture(t)
	ctx := context.Background()
	for _, raw := range []string{"", "not-a-token", iam.APITokenPrefix + "unknown"} {
		if _, err := svc.AuthenticateAPIToken(ctx, raw); !errors.Is(err, ErrSessionNotFound) {
			t.Fatalf("%q authenticated: %v", raw, err)
		}
	}
	raw, tok, _ := svc.CreateAPIToken(ctx, ac, "a", 24*time.Hour)
	svc.now = func() time.Time { return time.Now().Add(25 * time.Hour) }
	if _, err := svc.AuthenticateAPIToken(ctx, raw); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("expired token authenticated: %v", err)
	}
	svc.now = time.Now
	if err := svc.RevokeAPIToken(ctx, ac, tok.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateAPIToken(ctx, raw); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("revoked token authenticated: %v", err)
	}
}

func TestAPIToken_Validation(t *testing.T) {
	svc, _, ac := tokenFixture(t)
	ctx := context.Background()
	if _, _, err := svc.CreateAPIToken(ctx, ac, "  ", 0); !errors.Is(err, ErrInvalidTokenName) {
		t.Fatalf("blank name: %v", err)
	}
	if _, _, err := svc.CreateAPIToken(ctx, ac, strings.Repeat("n", 81), 0); !errors.Is(err, ErrInvalidTokenName) {
		t.Fatalf("long name: %v", err)
	}
	for _, ttl := range []time.Duration{time.Hour, 366 * 24 * time.Hour} {
		if _, _, err := svc.CreateAPIToken(ctx, ac, "n", ttl); !errors.Is(err, ErrInvalidTokenTTL) {
			t.Fatalf("ttl %v: %v", ttl, err)
		}
	}
	off := NewService(fake.NewIAMRepo(), fake.NewAuditRepo(), nil, token.New())
	if _, _, err := off.CreateAPIToken(ctx, ac, "n", 0); !errors.Is(err, ErrAPITokensDisabled) {
		t.Fatalf("disabled: %v", err)
	}
	if _, err := off.AuthenticateAPIToken(ctx, iam.APITokenPrefix+"x"); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("disabled auth: %v", err)
	}
}
