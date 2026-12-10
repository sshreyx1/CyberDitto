package webauthn

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/webauthn/webauthntest"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

const origin = "https://cyberditto.localhost"

func newRP(t *testing.T) *RP {
	t.Helper()
	rp, err := New(Config{RPID: "cyberditto.localhost", Origins: []string{origin}, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	return rp
}

// states is a one-shot challenge store, like the repository's.
type states map[string][]byte

func (s states) put(c ports.PasskeyChallenge) { s[c.Challenge] = c.State }

func (s states) take(challenge string) ([]byte, error) {
	st, ok := s[challenge]
	if !ok {
		return nil, ports.ErrNotFound
	}
	delete(s, challenge)
	return st, nil
}

func register(t *testing.T, rp *RP, auth *webauthntest.Authenticator, u ports.PasskeyUser) iam.Passkey {
	t.Helper()
	st := states{}
	ch, err := rp.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	st.put(ch)
	resp, err := auth.Create(ch.Options)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := rp.FinishRegistration(u, resp, st.take)
	if err != nil {
		t.Fatalf("FinishRegistration: %v", err)
	}
	return pk
}

func login(rp *RP, auth *webauthntest.Authenticator, users map[uuid.UUID]ports.PasskeyUser) (ports.PasskeyUser, iam.Passkey, error) {
	st := states{}
	ch, err := rp.BeginLogin()
	if err != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, err
	}
	st.put(ch)
	resp, err := auth.Get(ch.Options)
	if err != nil {
		return ports.PasskeyUser{}, iam.Passkey{}, err
	}
	return rp.FinishLogin(resp, st.take, func(handle, credID []byte) (ports.PasskeyUser, error) {
		id, err := uuid.FromBytes(handle)
		if err != nil {
			return ports.PasskeyUser{}, ports.ErrNotFound
		}
		u, ok := users[id]
		if !ok {
			return ports.PasskeyUser{}, ports.ErrNotFound
		}
		return u, nil
	})
}

func TestDefaultRPIDAndOrigins(t *testing.T) {
	for in, want := range map[string]string{
		"https://cyberditto.localhost":   "cyberditto.localhost",
		"http://localhost:3000":          "localhost",
		"https://App.Example.com:8443/x": "app.example.com",
		"https://box.tail1234.ts.net":    "box.tail1234.ts.net",
	} {
		if got, err := DefaultRPID([]string{in, "http://other"}); err != nil || got != want {
			t.Errorf("DefaultRPID(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := DefaultRPID(nil); err == nil {
		t.Error("DefaultRPID(nil) succeeded")
	}
	if _, err := DefaultRPID([]string{"not a url"}); err == nil {
		t.Error("DefaultRPID(no host) succeeded")
	}
	out := OriginsOutside("example.com", []string{"https://example.com", "https://app.example.com", "https://badexample.com", "http://localhost:3000"})
	if strings.Join(out, ",") != "https://badexample.com,http://localhost:3000" {
		t.Errorf("OriginsOutside = %v", out)
	}
	if _, err := New(Config{RPID: "example.com", Origins: []string{"http://localhost:3000"}}); err == nil {
		t.Error("New with no origin on the RP id succeeded")
	}
	if _, err := New(Config{RPID: "localhost", Origins: []string{"http://localhost:3000"}}); err != nil {
		t.Errorf("dev config: %v", err)
	}
}

// The options ask for a discoverable, user-verified passkey without
// attestation, name the user by UUID and exclude passkeys already held.
func TestBeginRegistration_Options(t *testing.T) {
	rp := newRP(t)
	u := ports.PasskeyUser{ID: uuid.New(), Email: "owner@example.com",
		Passkeys: []iam.Passkey{{CredentialID: []byte("existing-credential-id"), Transports: []string{"usb"}}}}
	ch, err := rp.BeginRegistration(u)
	if err != nil {
		t.Fatal(err)
	}
	var opts struct {
		PublicKey struct {
			RP   struct{ ID string } `json:"rp"`
			User struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"user"`
			Selection struct {
				ResidentKey      string `json:"residentKey"`
				UserVerification string `json:"userVerification"`
			} `json:"authenticatorSelection"`
			Attestation string `json:"attestation"`
			Exclude     []struct {
				ID string `json:"id"`
			} `json:"excludeCredentials"`
		} `json:"publicKey"`
	}
	if err := json.Unmarshal(ch.Options, &opts); err != nil {
		t.Fatal(err)
	}
	p := opts.PublicKey
	if p.RP.ID != "cyberditto.localhost" || p.User.Name != "owner@example.com" ||
		p.Selection.ResidentKey != "required" || p.Selection.UserVerification != "required" ||
		p.Attestation != "none" || len(p.Exclude) != 1 {
		t.Fatalf("options = %s", ch.Options)
	}
	if ch.Challenge == "" || len(ch.State) == 0 || !bytes.Contains(ch.Options, []byte(ch.Challenge)) {
		t.Fatalf("challenge %q not in options", ch.Challenge)
	}
}

func TestRegisterThenLogin(t *testing.T) {
	rp := newRP(t)
	auth := webauthntest.New(origin)
	auth.Synced = true
	u := ports.PasskeyUser{ID: uuid.New(), Email: "owner@example.com"}
	pk := register(t, rp, auth, u)
	if pk.UserID != u.ID || !bytes.Equal(pk.CredentialID, auth.Credentials[0].ID) || len(pk.PublicKey) == 0 ||
		pk.AttestationFormat != "none" || len(pk.Transports) != 2 || len(pk.AAGUID) != 16 {
		t.Fatalf("passkey = %+v", pk)
	}
	u.Passkeys = []iam.Passkey{pk}

	got, used, err := login(rp, auth, map[uuid.UUID]ports.PasskeyUser{u.ID: u})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if got.ID != u.ID || !bytes.Equal(used.CredentialID, pk.CredentialID) || used.Flags&0x04 == 0 {
		t.Fatalf("login = %+v, %+v", got, used)
	}
}

func TestRegistration_Rejections(t *testing.T) {
	rp := newRP(t)
	u := ports.PasskeyUser{ID: uuid.New(), Email: "owner@example.com"}

	finish := func(auth *webauthntest.Authenticator, as ports.PasskeyUser) error {
		st := states{}
		ch, err := rp.BeginRegistration(u)
		if err != nil {
			t.Fatal(err)
		}
		st.put(ch)
		resp, err := auth.Create(ch.Options)
		if err != nil {
			t.Fatal(err)
		}
		_, err = rp.FinishRegistration(as, resp, st.take)
		return err
	}

	phish := webauthntest.New("https://cyberditt0.example")
	if err := finish(phish, u); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("wrong origin: %v", err)
	}
	noUV := webauthntest.New(origin)
	noUV.SkipUV = true
	if err := finish(noUV, u); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("no user verification: %v", err)
	}
	// A ceremony begun for one user cannot be finished as another.
	if err := finish(webauthntest.New(origin), ports.PasskeyUser{ID: uuid.New(), Email: "x@example.com"}); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("other user: %v", err)
	}
	if _, err := rp.FinishRegistration(u, []byte(`{"id":"x"}`), states{}.take); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("garbage: %v", err)
	}

	// The state store's answer is passed through: a used or unknown
	// challenge is not found.
	st := states{}
	ch, _ := rp.BeginRegistration(u)
	st.put(ch)
	auth := webauthntest.New(origin)
	resp, _ := auth.Create(ch.Options)
	if _, err := rp.FinishRegistration(u, resp, st.take); err != nil {
		t.Fatal(err)
	}
	if _, err := rp.FinishRegistration(u, resp, st.take); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("replayed registration: %v", err)
	}
}

func TestLogin_Rejections(t *testing.T) {
	rp := newRP(t)
	auth := webauthntest.New(origin)
	u := ports.PasskeyUser{ID: uuid.New(), Email: "owner@example.com"}
	u.Passkeys = []iam.Passkey{register(t, rp, auth, u)}
	users := map[uuid.UUID]ports.PasskeyUser{u.ID: u}

	auth.Origin = "https://cyberditt0.example"
	if _, _, err := login(rp, auth, users); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("wrong origin: %v", err)
	}
	auth.Origin = origin

	auth.SkipUV = true
	if _, _, err := login(rp, auth, users); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("no user verification: %v", err)
	}
	auth.SkipUV = false

	if _, _, err := login(rp, auth, map[uuid.UUID]ports.PasskeyUser{}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}

	// A different key under the same credential id fails the signature.
	other := webauthntest.New(origin)
	forged := register(t, rp, other, u)
	forged.CredentialID = u.Passkeys[0].CredentialID
	if _, _, err := login(rp, auth, map[uuid.UUID]ports.PasskeyUser{u.ID: {ID: u.ID, Email: u.Email, Passkeys: []iam.Passkey{forged}}}); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("wrong public key: %v", err)
	}

	// Replay of a used challenge.
	st := states{}
	ch, _ := rp.BeginLogin()
	st.put(ch)
	resp, _ := auth.Get(ch.Options)
	find := func(_, _ []byte) (ports.PasskeyUser, error) { return u, nil }
	if _, _, err := rp.FinishLogin(resp, st.take, find); err != nil {
		t.Fatal(err)
	}
	if _, _, err := rp.FinishLogin(resp, st.take, find); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("replayed login: %v", err)
	}
}

// A counter that does not increase (a cloned key) is refused.
func TestLogin_CounterMustIncrease(t *testing.T) {
	rp := newRP(t)
	auth := webauthntest.New(origin)
	auth.Counting = true
	u := ports.PasskeyUser{ID: uuid.New(), Email: "owner@example.com"}
	u.Passkeys = []iam.Passkey{register(t, rp, auth, u)}

	_, used, err := login(rp, auth, map[uuid.UUID]ports.PasskeyUser{u.ID: u})
	if err != nil || used.SignCount != 1 {
		t.Fatalf("first login: %+v, %v", used, err)
	}
	u.Passkeys = []iam.Passkey{used}
	auth.Credentials[0].Counter = 0 // next use reports 1 again
	if _, _, err := login(rp, auth, map[uuid.UUID]ports.PasskeyUser{u.ID: u}); !errors.Is(err, ports.ErrPasskeyRejected) {
		t.Errorf("repeated counter: %v", err)
	}
}
