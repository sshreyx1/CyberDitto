package iam

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn/webauthntest"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

const passkeyOrigin = "http://localhost:3000"

type passkeyFixture struct {
	*memberFixture
	passkeys *fake.PasskeyRepo
	auth     *webauthntest.Authenticator
}

func newPasskeyFixture(t *testing.T) *passkeyFixture {
	t.Helper()
	f := newMemberFixture(t)
	rp, err := webauthn.New(webauthn.Config{RPID: "localhost", Origins: []string{passkeyOrigin}})
	if err != nil {
		t.Fatal(err)
	}
	pf := &passkeyFixture{memberFixture: f, passkeys: fake.NewPasskeyRepo(), auth: webauthntest.New(passkeyOrigin)}
	f.svc.WithPasskeys(pf.passkeys, rp)
	return pf
}

func (f *passkeyFixture) register(t *testing.T, ac *AuthContext, name string) iam.Passkey {
	t.Helper()
	ctx := context.Background()
	opts, err := f.svc.BeginPasskeyRegistration(ctx, ac)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := f.auth.Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := f.svc.FinishPasskeyRegistration(ctx, ac, name, resp)
	if err != nil {
		t.Fatalf("finish registration: %v", err)
	}
	return pk
}

func (f *passkeyFixture) login(t *testing.T) (*LoginResult, error) {
	t.Helper()
	ctx := context.Background()
	opts, err := f.svc.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := f.auth.Get(opts)
	if err != nil {
		t.Fatal(err)
	}
	return f.svc.FinishPasskeyLogin(ctx, resp, "test")
}

func TestPasskeys_RegisterListLoginDelete(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()

	pk := f.register(t, f.owner, "  Work laptop ")
	if pk.ID == uuid.Nil || pk.Name != "Work laptop" || pk.UserID != f.owner.User.ID || pk.LastUsedAt != nil {
		t.Fatalf("registered = %+v", pk)
	}
	list, err := f.svc.ListPasskeys(ctx, f.owner)
	if err != nil || len(list) != 1 || list[0].ID != pk.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}

	res, err := f.login(t)
	if err != nil {
		t.Fatalf("passkey login: %v", err)
	}
	if res.User.ID != f.owner.User.ID || res.Membership.Role != iam.RoleOwner || res.Token == "" {
		t.Fatalf("login = %+v", res)
	}
	// The new session works like a password one.
	ac, err := f.svc.Authenticate(ctx, res.Token)
	if err != nil || ac.User.ID != f.owner.User.ID {
		t.Fatalf("authenticate: %+v, %v", ac, err)
	}
	list, _ = f.svc.ListPasskeys(ctx, f.owner)
	if list[0].LastUsedAt == nil {
		t.Error("last_used_at not recorded")
	}

	if err := f.svc.DeletePasskey(ctx, f.owner, pk.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeletePasskey(ctx, f.owner, pk.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
	// A removed passkey no longer signs in.
	if _, err := f.login(t); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("login with removed passkey: %v", err)
	}

	acts := f.actions(t)
	for _, a := range []string{"passkey.register", "passkey.login", "passkey.delete"} {
		if !hasAction(acts, a) {
			t.Errorf("audit is missing %s: %v", a, acts)
		}
	}
}

// API tokens and missing configuration are refused; names are checked.
func TestPasskeys_Refusals(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()
	tokenID := uuid.New()
	asToken := *f.owner
	asToken.TokenID = &tokenID
	if _, err := f.svc.ListPasskeys(ctx, &asToken); !errors.Is(err, ErrTokenFromToken) {
		t.Errorf("list with token: %v", err)
	}
	if _, err := f.svc.BeginPasskeyRegistration(ctx, &asToken); !errors.Is(err, ErrTokenFromToken) {
		t.Errorf("begin with token: %v", err)
	}
	if err := f.svc.DeletePasskey(ctx, &asToken, uuid.New()); !errors.Is(err, ErrTokenFromToken) {
		t.Errorf("delete with token: %v", err)
	}
	if _, err := f.svc.FinishPasskeyRegistration(ctx, f.owner, string(make([]byte, 65)), []byte(`{}`)); !errors.Is(err, iam.ErrInvalidPasskeyName) {
		t.Errorf("long name: %v", err)
	}

	plain := newMemberFixture(t)
	if _, err := plain.svc.ListPasskeys(ctx, plain.owner); !errors.Is(err, ErrPasskeysDisabled) {
		t.Errorf("disabled list: %v", err)
	}
	if _, err := plain.svc.BeginPasskeyLogin(ctx); !errors.Is(err, ErrPasskeysDisabled) {
		t.Errorf("disabled login: %v", err)
	}
}

// A registration challenge is bound to the user who began it, used once,
// and expires.
func TestPasskeys_RegistrationCeremony(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()
	other := f.join(t, "analyst@example.com", iam.RoleAnalyst)

	opts, _ := f.svc.BeginPasskeyRegistration(ctx, f.owner)
	resp, _ := f.auth.Create(opts)
	if _, err := f.svc.FinishPasskeyRegistration(ctx, other, "x", resp); !errors.Is(err, ErrPasskeyExpired) {
		t.Fatalf("another user's challenge: %v", err)
	}
	if _, err := f.svc.FinishPasskeyRegistration(ctx, f.owner, "x", resp); err != nil {
		t.Fatalf("own challenge: %v", err)
	}
	if _, err := f.svc.FinishPasskeyRegistration(ctx, f.owner, "x", resp); !errors.Is(err, ErrPasskeyExpired) {
		t.Fatalf("replay: %v", err)
	}

	opts, _ = f.svc.BeginPasskeyRegistration(ctx, f.owner)
	resp, _ = webauthntest.New(passkeyOrigin).Create(opts)
	f.passkeys.ExpireCeremonies()
	if _, err := f.svc.FinishPasskeyRegistration(ctx, f.owner, "x", resp); !errors.Is(err, ErrPasskeyExpired) {
		t.Fatalf("expired: %v", err)
	}

	phish := webauthntest.New("https://evil.example")
	opts, _ = f.svc.BeginPasskeyRegistration(ctx, f.owner)
	resp, _ = phish.Create(opts)
	if _, err := f.svc.FinishPasskeyRegistration(ctx, f.owner, "x", resp); !errors.Is(err, ErrPasskeyInvalid) {
		t.Fatalf("wrong origin: %v", err)
	}
}

func TestPasskeys_Limit(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()
	for i := 0; i < iam.MaxPasskeysPerUser; i++ {
		f.auth = webauthntest.New(passkeyOrigin) // a new authenticator each time
		f.register(t, f.owner, "")
	}
	if _, err := f.svc.BeginPasskeyRegistration(ctx, f.owner); !errors.Is(err, iam.ErrTooManyPasskeys) {
		t.Fatalf("over the limit: %v", err)
	}
}

// Sign-in failures all look the same to the caller; a failure on a real
// account's passkey is audited.
func TestPasskeys_LoginFailures(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()
	f.register(t, f.owner, "key")

	// Wrong origin: the passkey is known, the response is not good.
	f.auth.Origin = "https://evil.example"
	if _, err := f.login(t); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong origin: %v", err)
	}
	if !hasAction(f.actions(t), "passkey.login_failed") {
		t.Error("failed passkey login not audited")
	}
	f.auth.Origin = passkeyOrigin

	// Expired challenge.
	opts, _ := f.svc.BeginPasskeyLogin(ctx)
	resp, _ := f.auth.Get(opts)
	f.passkeys.ExpireCeremonies()
	if _, err := f.svc.FinishPasskeyLogin(ctx, resp, "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expired: %v", err)
	}

	// Replay of a good response.
	opts, _ = f.svc.BeginPasskeyLogin(ctx)
	resp, _ = f.auth.Get(opts)
	if _, err := f.svc.FinishPasskeyLogin(ctx, resp, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.FinishPasskeyLogin(ctx, resp, "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("replay: %v", err)
	}

	// A credential presented under another account's user handle.
	analyst := f.join(t, "analyst@example.com", iam.RoleAnalyst)
	f.auth.Credentials[0].UserHandle = analyst.User.ID[:]
	if _, err := f.login(t); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("mismatched user handle: %v", err)
	}

	if _, err := f.svc.BeginPasskeyLogin(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.FinishPasskeyLogin(ctx, []byte(`not json`), "test"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("garbage: %v", err)
	}
	if f.passkeys.Ceremonies() != 1 { // garbage cannot use up a ceremony
		t.Errorf("ceremonies left = %d", f.passkeys.Ceremonies())
	}
}

// A removed member's passkey no longer signs in: there is no membership.
func TestPasskeys_RemovedMemberCannotSignIn(t *testing.T) {
	f := newPasskeyFixture(t)
	ctx := context.Background()
	analyst := f.join(t, "analyst@example.com", iam.RoleAnalyst)
	f.register(t, analyst, "key")
	if err := f.svc.RemoveMember(ctx, f.owner, analyst.User.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.login(t); err == nil {
		t.Fatal("removed member signed in with a passkey")
	}
}
