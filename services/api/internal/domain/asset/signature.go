package asset

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"unicode/utf8"
)

// Snapshot signature states shown on a snapshot summary
// (docs/adr/0023-collector-output-signing.md).
const (
	// SignatureVerified: signed by the key pinned for the asset (the
	// first signed upload pins it).
	SignatureVerified = "verified"
	// SignatureKeyChanged: the signature is valid, but by a different key
	// than the one pinned for the asset. Accepted and flagged: a
	// reinstalled machine or a deleted key directory looks the same as a
	// snapshot from another machine, and only a person can tell which.
	SignatureKeyChanged = "key_changed"
	// SignatureUnsigned: no signature (an older collector, an unelevated
	// run, the fake lab provider).
	SignatureUnsigned = "unsigned"
)

// ErrBadSignature: the snapshot carries a signature that does not verify.
var ErrBadSignature = errors.New("asset: snapshot signature does not verify")

const (
	signatureAlg = "ed25519"
	// signaturePrefix must match the collector's (internal/signing).
	signaturePrefix = "cyberditto.snapshot.v1:"
)

// VerifySignature checks a snapshot's embedded signature and returns the
// signing public key, or nil when the snapshot is unsigned. What is signed
// is restated from the collector's internal/signing package (the modules
// are separate deployables); testdata/signed_vector.json is the collector's
// own test vector, verified by both test suites.
func VerifySignature(doc []byte) (ed25519.PublicKey, error) {
	var top struct {
		Signature json.RawMessage `json:"signature"`
	}
	if err := json.Unmarshal(doc, &top); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	if len(top.Signature) == 0 || string(top.Signature) == "null" {
		return nil, nil
	}
	var sig struct {
		Alg       string `json:"alg"`
		PublicKey string `json:"public_key"`
		Signature string `json:"signature"`
	}
	dec := json.NewDecoder(bytes.NewReader(top.Signature))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&sig); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadSignature, err)
	}
	if sig.Alg != signatureAlg {
		return nil, fmt.Errorf("%w: alg %q is not supported", ErrBadSignature, sig.Alg)
	}
	pub, err := base64.StdEncoding.DecodeString(sig.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: public_key is not a base64 Ed25519 key", ErrBadSignature)
	}
	s, err := base64.StdEncoding.DecodeString(sig.Signature)
	if err != nil || len(s) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: signature is not a base64 Ed25519 signature", ErrBadSignature)
	}
	canonical, err := canonicalDocument(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidDocument, err)
	}
	sum := sha256.Sum256(canonical)
	if !ed25519.Verify(pub, append([]byte(signaturePrefix), sum[:]...), s) {
		return nil, ErrBadSignature
	}
	return pub, nil
}

// canonicalDocument: the top-level object without "signature", members
// sorted by key, no insignificant whitespace, numbers as written, strings
// with only '"', '\' and control characters escaped.
func canonicalDocument(doc []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var top map[string]any
	if err := dec.Decode(&top); err != nil {
		return nil, err
	}
	if top == nil {
		return nil, errors.New("not a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing data after the document")
	}
	delete(top, "signature")
	var b bytes.Buffer
	if err := writeCanonical(&b, top); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func writeCanonical(b *bytes.Buffer, v any) error {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case json.Number:
		b.WriteString(string(x))
	case string:
		writeCanonicalString(b, x)
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			if err := writeCanonical(b, e); err != nil {
				return err
			}
		}
		b.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			writeCanonicalString(b, k)
			b.WriteByte(':')
			if err := writeCanonical(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("unexpected JSON value %T", v)
	}
	return nil
}

func writeCanonicalString(b *bytes.Buffer, s string) {
	const hex = "0123456789abcdef"
	b.WriteByte('"')
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r < 0x20:
			b.WriteString(`\u00`)
			b.WriteByte(hex[r>>4])
			b.WriteByte(hex[r&0xf])
		default:
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	b.WriteByte('"')
}
