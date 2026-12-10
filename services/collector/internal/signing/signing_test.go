package signing

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// vectorDoc is a valid snapshot document with the awkward parts of JSON
// in it: escapes, non-ASCII, HTML characters, numbers written in unusual
// forms, nesting and an empty object. testdata/signed_vector.json is this
// document signed with vectorKey; the API's test suite verifies the same
// file (services/api/internal/domain/asset/testdata), so the two
// canonical forms cannot drift apart unnoticed.
const vectorDoc = `{
  "schema_version": "1",
  "hostname": "WS-<01>&\"q\"",
  "collected_at": "2026-01-02T03:04:05Z",
  "elevated": true,
  "fields": {
    "os.version": {
      "source": "os.version",
      "collected_at": "2026-01-02T03:04:05Z",
      "value": {"product_name": "Windows 11 Pro é☃", "n": 1.50, "big": 12345678901234567890, "exp": 1e3, "tab": "a\tb", "empty": {}, "list": [true, false, null]}
    },
    "firewall.profiles": {
      "source": "firewall.profiles",
      "collected_at": "2026-01-02T03:04:05Z",
      "error": "registry unavailable"
    }
  }
}`

func vectorKey() ed25519.PrivateKey {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return ed25519.NewKeyFromSeed(seed)
}

// embed adds the signature member to a pretty-printed document.
func embed(t *testing.T, doc string, e Embedded) []byte {
	t.Helper()
	sig, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.TrimSuffix(doc, "\n}") + ",\n  \"signature\": " + string(sig) + "\n}")
}

func TestSignVerify_RoundTrip(t *testing.T) {
	key := vectorKey()
	e, err := Sign([]byte(vectorDoc), key)
	if err != nil {
		t.Fatal(err)
	}
	if e.Alg != "ed25519" {
		t.Fatalf("alg = %q", e.Alg)
	}
	pub, err := Verify(embed(t, vectorDoc, e))
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !bytes.Equal(pub, key.Public().(ed25519.PublicKey)) {
		t.Fatal("Verify returned a different public key")
	}
}

// Whitespace and member order are not part of what is signed.
func TestVerify_SurvivesReformatting(t *testing.T) {
	e, err := Sign([]byte(vectorDoc), vectorKey())
	if err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, embed(t, vectorDoc, e)); err != nil {
		t.Fatal(err)
	}
	if _, err := Verify(compact.Bytes()); err != nil {
		t.Fatalf("compacted document: %v", err)
	}
}

func TestVerify_TamperedDocumentIsBad(t *testing.T) {
	e, err := Sign([]byte(vectorDoc), vectorKey())
	if err != nil {
		t.Fatal(err)
	}
	signed := string(embed(t, vectorDoc, e))
	for name, doc := range map[string]string{
		"value changed":      strings.Replace(signed, `"registry unavailable"`, `"registry available"`, 1),
		"number reformatted": strings.Replace(signed, `1.50`, `1.5`, 1),
		"field added":        strings.Replace(signed, `"elevated": true,`, `"elevated": true, "extra": 1,`, 1),
		"elevation flipped":  strings.Replace(signed, `"elevated": true`, `"elevated": false`, 1),
	} {
		if _, err := Verify([]byte(doc)); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", name, err)
		}
	}
}

// A signature by one key presented with another key's public half fails.
func TestVerify_WrongPublicKeyIsBad(t *testing.T) {
	e, err := Sign([]byte(vectorDoc), vectorKey())
	if err != nil {
		t.Fatal(err)
	}
	other, _, _ := ed25519.GenerateKey(nil)
	e.PublicKey = base64.StdEncoding.EncodeToString(other)
	if _, err := Verify(embed(t, vectorDoc, e)); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v, want ErrBadSignature", err)
	}
}

func TestVerify_MalformedSignatureIsBad(t *testing.T) {
	good, err := Sign([]byte(vectorDoc), vectorKey())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]Embedded{
		"other alg":       {Alg: "rsa", PublicKey: good.PublicKey, Signature: good.Signature},
		"short key":       {Alg: "ed25519", PublicKey: "AAAA", Signature: good.Signature},
		"not base64":      {Alg: "ed25519", PublicKey: good.PublicKey, Signature: "!!!"},
		"short signature": {Alg: "ed25519", PublicKey: good.PublicKey, Signature: "AAAA"},
	}
	for name, e := range cases {
		if _, err := Verify(embed(t, vectorDoc, e)); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", name, err)
		}
	}
}

func TestVerify_UnsignedIsNotAnError(t *testing.T) {
	pub, err := Verify([]byte(vectorDoc))
	if err != nil || pub != nil {
		t.Fatalf("unsigned: pub %v err %v", pub, err)
	}
}

func TestCanonical_Form(t *testing.T) {
	got, err := Canonical([]byte(`{"b": [1, 2.0, "x\"y\\z\u0001</>"], "a": {"d": null, "c": true}, "signature": {"x": 1}}`))
	if err != nil {
		t.Fatal(err)
	}
	want := `{"a":{"c":true,"d":null},"b":[1,2.0,"x\"y\\z\u0001</>"]}`
	if string(got) != want {
		t.Fatalf("Canonical =\n%s\nwant\n%s", got, want)
	}
	if _, err := Canonical([]byte(`{"a":1} {"b":2}`)); err == nil {
		t.Fatal("trailing data must be refused")
	}
	if _, err := Canonical([]byte(`[1]`)); err == nil {
		t.Fatal("a non-object document must be refused")
	}
}

// TestSharedVector pins the signed test vector both modules verify.
// UPDATE_GOLDEN=1 rewrites it (then copy it to the API's testdata).
func TestSharedVector(t *testing.T) {
	e, err := Sign([]byte(vectorDoc), vectorKey())
	if err != nil {
		t.Fatal(err)
	}
	signed := append(embed(t, vectorDoc, e), '\n')
	path := filepath.Join("testdata", "signed_vector.json")
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, signed, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want = bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n"))
	if !bytes.Equal(signed, want) {
		t.Fatalf("signed vector changed:\n%s", signed)
	}
	if _, err := Verify(want); err != nil {
		t.Fatalf("shared vector does not verify: %v", err)
	}
}

func TestLoadOrCreate_CreatesOnceThenReuses(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "collector-key")
	k1, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("first LoadOrCreate: %v", err)
	}
	k2, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("second LoadOrCreate: %v", err)
	}
	if !k1.Equal(k2) {
		t.Fatal("the key must be created once and then reused")
	}
	data, err := os.ReadFile(filepath.Join(dir, KeyFile))
	if err != nil || !bytes.Contains(data, []byte("PRIVATE KEY")) {
		t.Fatalf("key file: %v", err)
	}
}

func TestLoadOrCreate_RefusesGarbage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "collector-key")
	if _, err := LoadOrCreate(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, KeyFile), []byte("not a key"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreate(dir); err == nil {
		t.Fatal("a corrupt key file must be refused, not silently replaced")
	}
}
