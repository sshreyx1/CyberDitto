package envelope

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// testKey returns a random "id:base64" entry, generated per test run.
func testKey(t *testing.T, id string) string {
	t.Helper()
	b := make([]byte, KeySize)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return id + ":" + base64.StdEncoding.EncodeToString(b)
}

func mustKeys(t *testing.T, spec string) *Keyring {
	t.Helper()
	k, err := ParseKeys(spec)
	if err != nil {
		t.Fatalf("ParseKeys: %v", err)
	}
	return k
}

const doc = `{"schema_version":"1","hostname":"h","fields":{}}`

func TestSealOpenRoundTrip(t *testing.T) {
	k := mustKeys(t, testKey(t, "k1"))
	aad := SnapshotAAD(uuid.New(), uuid.New())
	s, err := k.Seal([]byte(doc), aad)
	if err != nil {
		t.Fatal(err)
	}
	if s.KeyID != "k1" || len(s.Nonce) != 12 || len(s.WrapNonce) != 12 {
		t.Fatalf("sealed = key %q, nonces %d/%d", s.KeyID, len(s.Nonce), len(s.WrapNonce))
	}
	if bytes.Contains(s.Ciphertext, []byte("hostname")) {
		t.Fatal("ciphertext contains plaintext")
	}
	got, err := k.Open(s, aad)
	if err != nil || string(got) != doc {
		t.Fatalf("Open = %q, %v", got, err)
	}
	// A fresh DEK and nonce every time: two seals of the same document differ.
	s2, _ := k.Seal([]byte(doc), aad)
	if bytes.Equal(s.Ciphertext, s2.Ciphertext) || bytes.Equal(s.WrappedDEK, s2.WrappedDEK) {
		t.Fatal("two seals produced the same ciphertext")
	}
}

func TestOpenWithWrongKeyFails(t *testing.T) {
	aad := SnapshotAAD(uuid.New(), uuid.New())
	s, _ := mustKeys(t, testKey(t, "k1")).Seal([]byte(doc), aad)
	other := mustKeys(t, testKey(t, "k1")) // same id, different bytes
	if _, err := other.Open(s, aad); !errors.Is(err, ErrOpen) {
		t.Fatalf("Open with wrong key = %v, want ErrOpen", err)
	}
	missing := mustKeys(t, testKey(t, "k2"))
	if _, err := missing.Open(s, aad); !errors.Is(err, ErrNoKey) {
		t.Fatalf("Open without the key id = %v, want ErrNoKey", err)
	}
}

func TestOpenTamperedFails(t *testing.T) {
	k := mustKeys(t, testKey(t, "k1"))
	aad := SnapshotAAD(uuid.New(), uuid.New())
	s, _ := k.Seal([]byte(doc), aad)
	flip := func(b []byte) []byte { c := bytes.Clone(b); c[len(c)/2] ^= 1; return c }

	cases := map[string]Sealed{}
	c := s
	c.Ciphertext = flip(s.Ciphertext)
	cases["ciphertext"] = c
	c = s
	c.Nonce = flip(s.Nonce)
	cases["nonce"] = c
	c = s
	c.WrappedDEK = flip(s.WrappedDEK)
	cases["wrapped dek"] = c
	c = s
	c.WrapNonce = flip(s.WrapNonce)
	cases["wrap nonce"] = c
	c = s
	c.Ciphertext = s.Ciphertext[:len(s.Ciphertext)-1]
	cases["truncated"] = c
	for name, tc := range cases {
		if _, err := k.Open(tc, aad); !errors.Is(err, ErrOpen) {
			t.Errorf("%s tampered: Open = %v, want ErrOpen", name, err)
		}
	}
}

func TestOpenWithOtherRowsAADFails(t *testing.T) {
	k := mustKeys(t, testKey(t, "k1"))
	ws, snap := uuid.New(), uuid.New()
	s, _ := k.Seal([]byte(doc), SnapshotAAD(ws, snap))
	for name, aad := range map[string][]byte{
		"other snapshot":  SnapshotAAD(ws, uuid.New()),
		"other workspace": SnapshotAAD(uuid.New(), snap),
		"swapped ids":     SnapshotAAD(snap, ws),
	} {
		if _, err := k.Open(s, aad); !errors.Is(err, ErrOpen) {
			t.Errorf("%s: Open = %v, want ErrOpen", name, err)
		}
	}
	// A DEK moved onto another row's ciphertext does not open it either.
	aadB := SnapshotAAD(ws, uuid.New())
	b, _ := k.Seal([]byte(doc), aadB)
	mixed := b
	mixed.WrappedDEK, mixed.WrapNonce = s.WrappedDEK, s.WrapNonce
	if _, err := k.Open(mixed, aadB); !errors.Is(err, ErrOpen) {
		t.Errorf("swapped wrapped DEK: Open = %v, want ErrOpen", err)
	}
	// Relabelling the key id breaks the wrap's associated data, even when
	// the other id holds the very same key bytes.
	sameBytes := "k2:" + strings.SplitN(k.spec(t), ":", 2)[1]
	k2 := mustKeys(t, k.spec(t)+","+sameBytes)
	relabel := s
	relabel.KeyID = "k2"
	if _, err := k2.Open(relabel, SnapshotAAD(ws, snap)); !errors.Is(err, ErrOpen) {
		t.Errorf("relabelled key id: Open = %v, want ErrOpen", err)
	}
}

func TestRotationAndRewrap(t *testing.T) {
	old := testKey(t, "k1")
	aad := SnapshotAAD(uuid.New(), uuid.New())
	s, _ := mustKeys(t, old).Seal([]byte(doc), aad)

	// New primary k2, old k1 kept for decryption.
	rotated := mustKeys(t, testKey(t, "k2")+","+old)
	if rotated.PrimaryID() != "k2" || !rotated.Has("k1") {
		t.Fatalf("primary %q, has k1 %v", rotated.PrimaryID(), rotated.Has("k1"))
	}
	if got, err := rotated.Open(s, aad); err != nil || string(got) != doc {
		t.Fatalf("Open old row after rotation = %q, %v", got, err)
	}
	if n, _ := rotated.Seal([]byte(doc), aad); n.KeyID != "k2" {
		t.Fatalf("new seal key = %q, want k2", n.KeyID)
	}

	re, changed, err := rotated.Rewrap(s, aad)
	if err != nil || !changed || re.KeyID != "k2" {
		t.Fatalf("Rewrap = %q changed=%v, %v", re.KeyID, changed, err)
	}
	if !bytes.Equal(re.Ciphertext, s.Ciphertext) {
		t.Fatal("Rewrap changed the document ciphertext")
	}
	// Once re-wrapped, the old key can be dropped.
	onlyNew := mustKeys(t, strings.Split(rotated.spec(t), ",")[0])
	if got, err := onlyNew.Open(re, aad); err != nil || string(got) != doc {
		t.Fatalf("Open re-wrapped row with only k2 = %q, %v", got, err)
	}
	if _, changed, err := rotated.Rewrap(re, aad); err != nil || changed {
		t.Fatalf("second Rewrap changed=%v, %v; want a no-op", changed, err)
	}
	// Rewrap refuses a row whose ciphertext does not match its DEK.
	bad := s
	bad.Ciphertext = bytes.Clone(s.Ciphertext)
	bad.Ciphertext[0] ^= 1
	if _, _, err := rotated.Rewrap(bad, aad); !errors.Is(err, ErrOpen) {
		t.Fatalf("Rewrap of tampered row = %v, want ErrOpen", err)
	}
}

// spec rebuilds the entry for the primary key (test helper only).
func (k *Keyring) spec(t *testing.T) string {
	t.Helper()
	return k.primary + ":" + base64.StdEncoding.EncodeToString(k.keys[k.primary])
}

func TestParseKeysRejectsBadInput(t *testing.T) {
	good := testKey(t, "k1")
	for name, spec := range map[string]string{
		"empty":         "",
		"no id":         strings.TrimPrefix(good, "k1"),
		"no colon":      "k1",
		"placeholder":   "k1:CHANGE_ME_BASE64_OF_32_RANDOM_BYTES",
		"short key":     "k1:" + base64.StdEncoding.EncodeToString(make([]byte, 16)),
		"bad id":        "k 1:" + strings.SplitN(good, ":", 2)[1],
		"duplicate ids": good + "," + good,
	} {
		_, err := ParseKeys(spec)
		if err == nil {
			t.Errorf("%s: ParseKeys accepted %q", name, spec)
			continue
		}
		if b64 := strings.SplitN(good, ":", 2)[1]; strings.Contains(err.Error(), b64) {
			t.Errorf("%s: error leaks key material", name)
		}
	}
	// Whitespace and newlines around entries are fine (a mounted file).
	k, err := ParseKeys("  " + good + " \n" + testKey(t, "k0") + "\n")
	if err != nil || k.PrimaryID() != "k1" || !k.Has("k0") {
		t.Fatalf("ParseKeys with whitespace = %v", err)
	}
}

func TestFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if k, err := FromEnv(env(nil)); k != nil || err != nil {
		t.Fatalf("FromEnv(none) = %v, %v; want nil, nil", k, err)
	}
	good := testKey(t, "k1")
	if k, err := FromEnv(env(map[string]string{EnvKeys: good})); err != nil || k.PrimaryID() != "k1" {
		t.Fatalf("FromEnv(inline) = %v", err)
	}
	f := filepath.Join(t.TempDir(), "keys")
	if err := os.WriteFile(f, []byte(good+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if k, err := FromEnv(env(map[string]string{EnvKeysFile: f})); err != nil || k.PrimaryID() != "k1" {
		t.Fatalf("FromEnv(file) = %v", err)
	}
	if _, err := FromEnv(env(map[string]string{EnvKeys: good, EnvKeysFile: f})); err == nil {
		t.Fatal("FromEnv accepted both settings")
	}
	if _, err := FromEnv(env(map[string]string{EnvKeysFile: f + ".missing"})); err == nil {
		t.Fatal("FromEnv accepted a missing file")
	}
}

func TestRequired(t *testing.T) {
	for env, want := range map[string]bool{"prod": true, "": true, "staging": true, "dev": false, "test": false} {
		if got := Required(env); got != want {
			t.Errorf("Required(%q) = %v, want %v", env, got, want)
		}
	}
}
