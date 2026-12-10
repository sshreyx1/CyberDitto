// Package signing signs collector snapshots with the machine's Ed25519
// key (docs/adr/0023-collector-output-signing.md).
//
// What is signed: the snapshot document is parsed, its top-level
// "signature" member is removed, and the rest is written in a canonical
// form (Canonical). The signature is Ed25519 over
//
//	"cyberditto.snapshot.v1:" || SHA-256(canonical bytes)
//
// and is embedded back into the document as
// {"alg":"ed25519","public_key":<b64>,"signature":<b64>}. Because the
// canonical form does not depend on whitespace or member order, the
// signature survives pretty-printing, and the server can check it on the
// exact bytes it received without a second file.
//
// The server (services/api/internal/domain/asset/signature.go) carries its
// own copy of Canonical; testdata/signed_vector.json is shared by both
// test suites so the two cannot drift apart unnoticed.
package signing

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

// Alg is the only signature algorithm the collector produces.
const Alg = "ed25519"

// messagePrefix separates snapshot signatures from anything else the same
// key could ever be asked to sign.
const messagePrefix = "cyberditto.snapshot.v1:"

// ErrBadSignature: the document carries a signature that does not verify.
var ErrBadSignature = errors.New("signing: snapshot signature does not verify")

// Embedded is the signature member as it appears in a document.
type Embedded struct {
	Alg       string `json:"alg"`
	PublicKey string `json:"public_key"`
	Signature string `json:"signature"`
}

// Canonical returns doc in canonical form without its top-level
// "signature" member: object members sorted by key (bytewise), no
// insignificant whitespace, numbers exactly as written, strings with only
// '"', '\' and control characters escaped. doc must be one JSON object.
func Canonical(doc []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var top map[string]any
	if err := dec.Decode(&top); err != nil {
		return nil, fmt.Errorf("signing: parse document: %w", err)
	}
	if top == nil {
		return nil, errors.New("signing: document is not a JSON object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("signing: trailing data after the document")
	}
	delete(top, "signature")
	var buf bytes.Buffer
	if err := writeCanonical(&buf, top); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
		writeString(b, x)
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
			writeString(b, k)
			b.WriteByte(':')
			if err := writeCanonical(b, x[k]); err != nil {
				return err
			}
		}
		b.WriteByte('}')
	default:
		return fmt.Errorf("signing: unexpected JSON value %T", v)
	}
	return nil
}

func writeString(b *bytes.Buffer, s string) {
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

// message is what Ed25519 signs for a canonical document.
func message(canonical []byte) []byte {
	sum := sha256.Sum256(canonical)
	return append([]byte(messagePrefix), sum[:]...)
}

// Sign returns the embedded signature for doc (any "signature" member
// already in doc is ignored).
func Sign(doc []byte, key ed25519.PrivateKey) (Embedded, error) {
	canonical, err := Canonical(doc)
	if err != nil {
		return Embedded{}, err
	}
	pub := key.Public().(ed25519.PublicKey)
	return Embedded{
		Alg:       Alg,
		PublicKey: base64.StdEncoding.EncodeToString(pub),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, message(canonical))),
	}, nil
}

// Verify checks doc's embedded signature. It returns the signing public
// key, or nil with no error when doc is unsigned. A signature that is
// malformed or does not verify is ErrBadSignature.
func Verify(doc []byte) (ed25519.PublicKey, error) {
	var top struct {
		Signature json.RawMessage `json:"signature"`
	}
	if err := json.Unmarshal(doc, &top); err != nil {
		return nil, fmt.Errorf("signing: parse document: %w", err)
	}
	if len(top.Signature) == 0 || string(top.Signature) == "null" {
		return nil, nil
	}
	var e Embedded
	dec := json.NewDecoder(bytes.NewReader(top.Signature))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&e); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadSignature, err)
	}
	if e.Alg != Alg {
		return nil, fmt.Errorf("%w: alg %q is not supported", ErrBadSignature, e.Alg)
	}
	pub, err := base64.StdEncoding.DecodeString(e.PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: public_key is not a base64 Ed25519 key", ErrBadSignature)
	}
	sig, err := base64.StdEncoding.DecodeString(e.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return nil, fmt.Errorf("%w: signature is not a base64 Ed25519 signature", ErrBadSignature)
	}
	canonical, err := Canonical(doc)
	if err != nil {
		return nil, err
	}
	if !ed25519.Verify(pub, message(canonical), sig) {
		return nil, ErrBadSignature
	}
	return pub, nil
}
