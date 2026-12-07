package iam

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
)

func sessionFixture(t *testing.T) (*Service, *fake.IAMRepo, *fake.AuditRepo) {
	t.Helper()
	repo, audit := fake.NewIAMRepo(), fake.NewAuditRepo()
	svc := NewService(repo, audit, argon2.New(), token.New())
	if _, err := svc.Setup(context.Background(), "  Owner@Example.COM ", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	return svc, repo, audit
}

func TestSetup_OnlyOnceEvenWhenRaced(t *testing.T) {
	repo := fake.NewIAMRepo()
	svc := NewService(repo, fake.NewAuditRepo(), argon2.New(), token.New())
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Setup(context.Background(), "racer@example.com", "correct horse battery"); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			} else if !errors.Is(err, ErrAlreadyInitialized) {
				t.Errorf("unexpected error: %v", err)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d setups succeeded, want exactly 1", ok)
	}
	if n, _ := repo.CountUsers(context.Background()); n != 1 {
		t.Fatalf("%d users, want 1", n)
	}
}

func TestLogin_EmailIsCaseInsensitive(t *testing.T) {
	svc, _, _ := sessionFixture(t)
	res, err := svc.Login(context.Background(), "OWNER@example.com", "correct horse battery", "test")
	if err != nil {
		t.Fatal(err)
	}
	if res.User.Email != "owner@example.com" {
		t.Errorf("stored email %q, want it normalised", res.User.Email)
	}
	if ttl := time.Until(res.ExpiresAt); ttl > SessionTTL || ttl < SessionTTL-time.Minute {
		t.Errorf("session lifetime %v, want %v", ttl, SessionTTL)
	}
}

func TestLogin_FailureIsAudited(t *testing.T) {
	svc, _, audit := sessionFixture(t)
	if _, err := svc.Login(context.Background(), "owner@example.com", "wrong password!", "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if _, err := svc.Login(context.Background(), "nobody@example.com", "wrong password!", "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown email err = %v", err)
	}
	m, err := svc.primaryMembership(context.Background(), mustUser(t, svc, "owner@example.com"))
	if err != nil {
		t.Fatal(err)
	}
	events, _ := audit.List(context.Background(), m.WorkspaceID, 100, 0)
	found := false
	for _, e := range events {
		if e.Action == "session.login_failed" {
			found = true
		}
	}
	if !found {
		t.Error("no session.login_failed audit event")
	}
}

func mustUser(t *testing.T, svc *Service, email string) uuid.UUID {
	t.Helper()
	u, err := svc.repo.GetUserByEmail(context.Background(), email)
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestAuthenticate_IdleSessionExpires(t *testing.T) {
	svc, repo, _ := sessionFixture(t)
	ctx := context.Background()
	res, err := svc.Login(ctx, "owner@example.com", "correct horse battery", "test")
	if err != nil {
		t.Fatal(err)
	}
	ac, err := svc.Authenticate(ctx, res.Token)
	if err != nil {
		t.Fatal(err)
	}
	sess, _ := repo.GetSessionByTokenHash(ctx, hashToken(res.Token))
	repo.SetSessionLastSeen(sess.ID, time.Now().Add(-SessionIdle-time.Minute))
	if _, err := svc.Authenticate(ctx, res.Token); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("idle session for %v accepted (user %s)", SessionIdle, ac.User.Email)
	}
	// And it stays dead: the idle check revoked it.
	repo.SetSessionLastSeen(sess.ID, time.Now())
	if _, err := svc.Authenticate(ctx, res.Token); !errors.Is(err, ErrSessionNotFound) {
		t.Fatal("revoked idle session came back")
	}
}
