//go:build integration

package postgres

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/argon2"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/token"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn/webauthntest"
	appiam "github.com/sshreyx1/cyberditto/services/api/internal/app/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func testPasskey(userID uuid.UUID, credID string) iam.Passkey {
	return iam.Passkey{UserID: userID, Name: "Laptop", CredentialID: []byte(credID), PublicKey: []byte{0xa5, 0x01},
		SignCount: 4294967295, AAGUID: make([]byte, 16), Transports: []string{"internal", "hybrid"}, Flags: 0xdd,
		AttestationFormat: "none"}
}

// Passkeys round-trip every column, credential ids are unique across
// users, deletes are scoped to the owner, and deleting a user removes
// their passkeys and ceremonies.
func TestPasskeyRepo_CRUD(t *testing.T) {
	appPool, adminPool := testPools(t)
	ctx := context.Background()
	repo := NewPasskeyRepo(appPool)
	iamRepo := NewIAMRepo(appPool)

	_, owner, _, err := iamRepo.SetupOwner(ctx, "Acme", "owner@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	other, err := iamRepo.CreateUser(ctx, "other@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}

	pk, err := repo.CreatePasskey(ctx, testPasskey(owner.ID, "cred-1"))
	if err != nil {
		t.Fatal(err)
	}
	if pk.ID == uuid.Nil || pk.SignCount != 4294967295 || pk.Flags != 0xdd || len(pk.Transports) != 2 ||
		!bytes.Equal(pk.CredentialID, []byte("cred-1")) || pk.LastUsedAt != nil || pk.CreatedAt.IsZero() {
		t.Fatalf("created = %+v", pk)
	}
	if _, err := repo.CreatePasskey(ctx, testPasskey(other.ID, "cred-1")); !errors.Is(err, ports.ErrPasskeyExists) {
		t.Fatalf("duplicate credential id: %v", err)
	}
	if _, err := repo.CreatePasskey(ctx, testPasskey(other.ID, "cred-2")); err != nil {
		t.Fatal(err)
	}

	list, err := repo.ListPasskeys(ctx, owner.ID)
	if err != nil || len(list) != 1 || list[0].ID != pk.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	got, err := repo.GetPasskeyByCredentialID(ctx, []byte("cred-1"))
	if err != nil || got.ID != pk.ID || got.UserID != owner.ID {
		t.Fatalf("by credential = %+v, %v", got, err)
	}
	if _, err := repo.GetPasskeyByCredentialID(ctx, []byte("nope")); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown credential: %v", err)
	}

	if err := repo.RecordPasskeyUse(ctx, pk.ID, 7, 0x1d); err != nil {
		t.Fatal(err)
	}
	got, _ = repo.GetPasskeyByCredentialID(ctx, []byte("cred-1"))
	if got.SignCount != 7 || got.Flags != 0x1d || got.LastUsedAt == nil {
		t.Fatalf("after use = %+v", got)
	}
	if err := repo.RecordPasskeyUse(ctx, uuid.New(), 1, 0); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("use of unknown passkey: %v", err)
	}

	// Another user cannot delete it.
	if _, err := repo.DeletePasskey(ctx, other.ID, pk.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("delete by another user: %v", err)
	}
	del, err := repo.DeletePasskey(ctx, owner.ID, pk.ID)
	if err != nil || del.Name != "Laptop" {
		t.Fatalf("delete = %+v, %v", del, err)
	}
	if list, _ := repo.ListPasskeys(ctx, owner.ID); len(list) != 0 {
		t.Fatalf("after delete = %+v", list)
	}

	// The app role cannot rewrite a key or a credential id.
	if _, err := appPool.Exec(ctx, `UPDATE user_passkeys SET public_key = '\x00' WHERE user_id = $1`, other.ID); err == nil {
		t.Fatal("app role rewrote a public key")
	}

	if err := repo.SaveCeremony(ctx, ports.PasskeyCeremony{Kind: ports.PasskeyRegister, UserID: other.ID,
		ChallengeHash: "c-other", State: []byte("s"), ExpiresAt: time.Now().Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := adminPool.Exec(ctx, `DELETE FROM users WHERE id = $1`, other.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := adminPool.QueryRow(ctx, `SELECT (SELECT count(*) FROM user_passkeys WHERE user_id = $1) +
		(SELECT count(*) FROM passkey_ceremonies WHERE user_id = $1)`, other.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left after deleting the user = %d, %v", n, err)
	}
}

// A ceremony is taken at most once, only by its kind and user, only
// before it expires; expired ones are swept on the next save.
func TestPasskeyRepo_Ceremonies(t *testing.T) {
	appPool, adminPool := testPools(t)
	ctx := context.Background()
	if _, err := adminPool.Exec(ctx, `DELETE FROM passkey_ceremonies`); err != nil {
		t.Fatal(err)
	}
	repo := NewPasskeyRepo(appPool)
	_, owner, _, err := NewIAMRepo(appPool).SetupOwner(ctx, "Acme", "owner@example.com", "hash")
	if err != nil {
		t.Fatal(err)
	}
	soon := time.Now().Add(time.Minute)
	save := func(c ports.PasskeyCeremony) {
		t.Helper()
		if err := repo.SaveCeremony(ctx, c); err != nil {
			t.Fatal(err)
		}
	}

	save(ports.PasskeyCeremony{Kind: ports.PasskeyLogin, ChallengeHash: "login-1", State: []byte("L"), ExpiresAt: soon})
	save(ports.PasskeyCeremony{Kind: ports.PasskeyRegister, UserID: owner.ID, ChallengeHash: "reg-1", State: []byte("R"), ExpiresAt: soon})
	if err := repo.SaveCeremony(ctx, ports.PasskeyCeremony{Kind: ports.PasskeyRegister, ChallengeHash: "reg-nouser",
		State: []byte("R"), ExpiresAt: soon}); err == nil {
		t.Fatal("a registration ceremony without a user was stored")
	}

	if _, err := repo.TakeCeremony(ctx, ports.PasskeyRegister, "login-1", owner.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("wrong kind: %v", err)
	}
	if _, err := repo.TakeCeremony(ctx, ports.PasskeyRegister, "reg-1", uuid.New()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("wrong user: %v", err)
	}
	if _, err := repo.TakeCeremony(ctx, ports.PasskeyRegister, "reg-1", uuid.Nil); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("no user: %v", err)
	}
	if st, err := repo.TakeCeremony(ctx, ports.PasskeyRegister, "reg-1", owner.ID); err != nil || string(st) != "R" {
		t.Fatalf("take registration = %q, %v", st, err)
	}

	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, err := repo.TakeCeremony(ctx, ports.PasskeyLogin, "login-1", uuid.Nil)
			switch {
			case err == nil && string(st) == "L":
				mu.Lock()
				wins++
				mu.Unlock()
			case !errors.Is(err, ports.ErrNotFound):
				t.Errorf("concurrent take: %v", err)
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("login ceremony taken %d times", wins)
	}

	save(ports.PasskeyCeremony{Kind: ports.PasskeyLogin, ChallengeHash: "old", State: []byte("O"), ExpiresAt: time.Now().Add(-time.Second)})
	if _, err := repo.TakeCeremony(ctx, ports.PasskeyLogin, "old", uuid.Nil); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("expired: %v", err)
	}
	save(ports.PasskeyCeremony{Kind: ports.PasskeyLogin, ChallengeHash: "new", State: []byte("N"), ExpiresAt: soon})
	var n int
	if err := adminPool.QueryRow(ctx, `SELECT count(*) FROM passkey_ceremonies WHERE challenge_hash = 'old'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("expired ceremony not swept: %d, %v", n, err)
	}
}

// The whole flow against Postgres with the real relying party and a
// software authenticator: register, sign in, counters, audit, delete.
func TestPasskeys_EndToEnd(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	const origin = "https://cyberditto.localhost"
	rp, err := webauthn.New(webauthn.Config{RPID: "cyberditto.localhost", Origins: []string{origin}})
	if err != nil {
		t.Fatal(err)
	}
	audit := NewAuditRepo(appPool)
	svc := appiam.NewService(NewIAMRepo(appPool), audit, argon2.New(), token.New()).
		WithPasskeys(NewPasskeyRepo(appPool), rp)
	if _, err := svc.Setup(ctx, "owner@example.com", "correct horse battery"); err != nil {
		t.Fatal(err)
	}
	res, err := svc.Login(ctx, "owner@example.com", "correct horse battery", "test")
	if err != nil {
		t.Fatal(err)
	}
	ac, err := svc.Authenticate(ctx, res.Token)
	if err != nil {
		t.Fatal(err)
	}

	auth := webauthntest.New(origin)
	auth.Counting = true
	opts, err := svc.BeginPasskeyRegistration(ctx, ac)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := auth.Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := svc.FinishPasskeyRegistration(ctx, ac, "Security key", resp)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	// The same authenticator cannot be registered twice: it is excluded.
	opts, _ = svc.BeginPasskeyRegistration(ctx, ac)
	if _, err := auth.Create(opts); err == nil {
		t.Fatal("existing credential was not excluded")
	}

	for i := 1; i <= 2; i++ {
		opts, err := svc.BeginPasskeyLogin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := auth.Get(opts)
		if err != nil {
			t.Fatal(err)
		}
		lr, err := svc.FinishPasskeyLogin(ctx, resp, "test")
		if err != nil {
			t.Fatalf("passkey login %d: %v", i, err)
		}
		if lr.User.ID != ac.User.ID || lr.Membership.Role != iam.RoleOwner {
			t.Fatalf("login = %+v", lr)
		}
		if _, err := svc.Authenticate(ctx, lr.Token); err != nil {
			t.Fatalf("passkey session: %v", err)
		}
		// Replaying the same answer fails.
		if _, err := svc.FinishPasskeyLogin(ctx, resp, "test"); !errors.Is(err, appiam.ErrInvalidCredentials) {
			t.Fatalf("replay: %v", err)
		}
	}
	list, err := svc.ListPasskeys(ctx, ac)
	if err != nil || len(list) != 1 || list[0].SignCount != 2 || list[0].LastUsedAt == nil {
		t.Fatalf("after sign-ins = %+v, %v", list, err)
	}

	if err := svc.DeletePasskey(ctx, ac, pk.ID); err != nil {
		t.Fatal(err)
	}
	events, err := audit.List(ctx, ac.Membership.WorkspaceID, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]int{}
	for _, e := range events {
		seen[e.Action]++
	}
	if seen["passkey.register"] != 1 || seen["passkey.login"] != 2 || seen["passkey.delete"] != 1 {
		t.Fatalf("audit = %v", seen)
	}
}
