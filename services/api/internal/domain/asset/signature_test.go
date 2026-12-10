package asset

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// testdata/signed_vector.json is a copy of the collector's
// services/collector/internal/signing/testdata/signed_vector.json, signed
// there with the Ed25519 key whose seed is the bytes 0..31.
func readVector(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "signed_vector.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func vectorPublicKey() ed25519.PublicKey {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

func TestVerifySignature_CollectorVector(t *testing.T) {
	doc := readVector(t)
	pub, err := VerifySignature(doc)
	if err != nil {
		t.Fatalf("the collector's signed vector must verify here: %v", err)
	}
	if !pub.Equal(vectorPublicKey()) {
		t.Fatalf("public key = %x", pub)
	}
	// The signed document is still a valid snapshot.
	if _, err := ParseDocument(doc); err != nil {
		t.Fatalf("ParseDocument: %v", err)
	}
}

func TestVerifySignature_TamperedIsBad(t *testing.T) {
	doc := bytes.Replace(readVector(t), []byte(`"registry unavailable"`), []byte(`"registry available!"`), 1)
	if _, err := VerifySignature(doc); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v, want ErrBadSignature", err)
	}
}

func TestVerifySignature_SubstitutedKeyIsBad(t *testing.T) {
	doc := readVector(t)
	other, _, _ := ed25519.GenerateKey(nil)
	doc = bytes.Replace(doc, []byte(base64.StdEncoding.EncodeToString(vectorPublicKey())), []byte(base64.StdEncoding.EncodeToString(other)), 1)
	if _, err := VerifySignature(doc); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err = %v, want ErrBadSignature", err)
	}
}

func TestVerifySignature_UnsignedAndMalformed(t *testing.T) {
	pub, err := VerifySignature([]byte(`{"schema_version":"1","fields":{}}`))
	if err != nil || pub != nil {
		t.Fatalf("unsigned: %x %v", pub, err)
	}
	for _, doc := range []string{
		`{"signature":{"alg":"rsa","public_key":"","signature":""}}`,
		`{"signature":{"alg":"ed25519","public_key":"AAAA","signature":""}}`,
		`{"signature":"yes"}`,
		`{"signature":{"alg":"ed25519","extra":1}}`,
	} {
		if _, err := VerifySignature([]byte(doc)); !errors.Is(err, ErrBadSignature) {
			t.Errorf("%s: err = %v, want ErrBadSignature", doc, err)
		}
	}
}
