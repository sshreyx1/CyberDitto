// Package envelope encrypts snapshot documents at rest (docs/adr/0021).
//
// Each snapshot gets its own random 256-bit data key (DEK). The document is
// sealed with AES-256-GCM under the DEK; the DEK is sealed (wrapped) with
// AES-256-GCM under a key-encryption key (KEK) from configuration. Both
// seals carry associated data naming the workspace and the snapshot, so a
// ciphertext or a wrapped key copied onto another row fails to open.
//
// Only the Go standard library's crypto is used.
package envelope

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/google/uuid"
)

const (
	// KeySize is the size of every KEK and DEK: AES-256.
	KeySize = 32

	// EnvKeys holds the KEKs inline; EnvKeysFile names a file (a mounted
	// secret) with the same content. Setting both is an error.
	EnvKeys     = "CD_SNAPSHOT_KEYS"
	EnvKeysFile = "CD_SNAPSHOT_KEYS_FILE"

	dataAADPrefix = "cyberditto/snapshot/v1"
	wrapAADPrefix = "cyberditto/snapshot-dek/v1"
)

var (
	// ErrNoKey means a sealed value names a key id this keyring lacks: an
	// old KEK was removed before every row was re-wrapped.
	ErrNoKey = errors.New("envelope: no key with that id")
	// ErrOpen means authentication failed: wrong key, tampered data, or
	// the value belongs to another row.
	ErrOpen = errors.New("envelope: cannot decrypt (wrong key, tampered data or wrong row)")

	keyIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
)

// Sealed is one encrypted document as stored next to its row.
type Sealed struct {
	Ciphertext []byte // document under the DEK, with the GCM tag
	Nonce      []byte // nonce for Ciphertext
	WrappedDEK []byte // DEK under the KEK, with the GCM tag
	WrapNonce  []byte // nonce for WrappedDEK
	KeyID      string // which KEK wrapped the DEK
}

// Keyring holds the KEKs. The first one seals new data; every one can open.
type Keyring struct {
	primary string
	keys    map[string][]byte
}

// ParseKeys reads "id:base64(32 bytes)" entries separated by commas or
// newlines. The first entry is the primary (write) key. Error messages
// never include key material.
func ParseKeys(spec string) (*Keyring, error) {
	k := &Keyring{keys: map[string][]byte{}}
	fields := strings.FieldsFunc(spec, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' })
	for i, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		id, b64, ok := strings.Cut(f, ":")
		id = strings.TrimSpace(id)
		if !ok || !keyIDPattern.MatchString(id) {
			return nil, fmt.Errorf("envelope: key entry %d: want id:base64, with an id of 1-32 letters, digits, - or _", i+1)
		}
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
		if err != nil || len(key) != KeySize {
			return nil, fmt.Errorf("envelope: key %q: want the base64 of exactly %d random bytes (openssl rand -base64 32)", id, KeySize)
		}
		if _, dup := k.keys[id]; dup {
			return nil, fmt.Errorf("envelope: key id %q appears twice", id)
		}
		k.keys[id] = key
		if k.primary == "" {
			k.primary = id
		}
	}
	if k.primary == "" {
		return nil, errors.New("envelope: no keys given")
	}
	return k, nil
}

// FromEnv loads the keyring from CD_SNAPSHOT_KEYS or the file named by
// CD_SNAPSHOT_KEYS_FILE. It returns nil, nil when neither is set.
func FromEnv(getenv func(string) string) (*Keyring, error) {
	inline, file := getenv(EnvKeys), getenv(EnvKeysFile)
	switch {
	case inline != "" && file != "":
		return nil, fmt.Errorf("envelope: set %s or %s, not both", EnvKeys, EnvKeysFile)
	case inline != "":
		return ParseKeys(inline)
	case file != "":
		b, err := os.ReadFile(file) //nolint:gosec // operator-chosen path to a mounted secret
		if err != nil {
			return nil, fmt.Errorf("envelope: read %s: %w", EnvKeysFile, err)
		}
		return ParseKeys(string(b))
	}
	return nil, nil
}

// Required reports whether this CD_ENV must have a key: everything except
// dev and test, so a deployment that forgets CD_ENV fails safe.
func Required(env string) bool {
	return env != "dev" && env != "test"
}

// PrimaryID is the id of the key that seals new data.
func (k *Keyring) PrimaryID() string { return k.primary }

// Has reports whether the keyring holds a key with this id.
func (k *Keyring) Has(id string) bool {
	_, ok := k.keys[id]
	return ok
}

// SnapshotAAD binds a ciphertext to its row.
func SnapshotAAD(workspaceID, snapshotID uuid.UUID) []byte {
	b := make([]byte, 0, len(dataAADPrefix)+1+32)
	b = append(b, dataAADPrefix...)
	b = append(b, 0)
	b = append(b, workspaceID[:]...)
	return append(b, snapshotID[:]...)
}

// wrapAAD binds a wrapped DEK to the row's AAD and to the key id.
func wrapAAD(aad []byte, keyID string) []byte {
	b := make([]byte, 0, len(wrapAADPrefix)+2+len(aad)+len(keyID))
	b = append(b, wrapAADPrefix...)
	b = append(b, 0)
	b = append(b, aad...)
	b = append(b, 0)
	return append(b, keyID...)
}

// Seal encrypts plaintext under a fresh DEK wrapped by the primary key.
func (k *Keyring) Seal(plaintext, aad []byte) (Sealed, error) {
	dek := make([]byte, KeySize)
	if _, err := rand.Read(dek); err != nil {
		return Sealed{}, err
	}
	ct, nonce, err := seal(dek, plaintext, aad)
	if err != nil {
		return Sealed{}, err
	}
	wrapped, wrapNonce, err := seal(k.keys[k.primary], dek, wrapAAD(aad, k.primary))
	if err != nil {
		return Sealed{}, err
	}
	return Sealed{Ciphertext: ct, Nonce: nonce, WrappedDEK: wrapped, WrapNonce: wrapNonce, KeyID: k.primary}, nil
}

// Open decrypts a sealed document for the row named by aad.
func (k *Keyring) Open(s Sealed, aad []byte) ([]byte, error) {
	dek, err := k.unwrap(s, aad)
	if err != nil {
		return nil, err
	}
	return open(dek, s.Ciphertext, s.Nonce, aad)
}

// Rewrap re-wraps the DEK under the primary key, leaving the document's
// ciphertext as it is. changed is false when it is already on the primary.
func (k *Keyring) Rewrap(s Sealed, aad []byte) (out Sealed, changed bool, err error) {
	if s.KeyID == k.primary {
		return s, false, nil
	}
	dek, err := k.unwrap(s, aad)
	if err != nil {
		return Sealed{}, false, err
	}
	// The ciphertext must still open: never re-wrap a DEK onto a row
	// whose document it does not decrypt.
	if _, err := open(dek, s.Ciphertext, s.Nonce, aad); err != nil {
		return Sealed{}, false, err
	}
	wrapped, wrapNonce, err := seal(k.keys[k.primary], dek, wrapAAD(aad, k.primary))
	if err != nil {
		return Sealed{}, false, err
	}
	s.WrappedDEK, s.WrapNonce, s.KeyID = wrapped, wrapNonce, k.primary
	return s, true, nil
}

func (k *Keyring) unwrap(s Sealed, aad []byte) ([]byte, error) {
	kek, ok := k.keys[s.KeyID]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrNoKey, s.KeyID)
	}
	dek, err := open(kek, s.WrappedDEK, s.WrapNonce, wrapAAD(aad, s.KeyID))
	if err != nil {
		return nil, err
	}
	if len(dek) != KeySize {
		return nil, ErrOpen
	}
	return dek, nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// seal uses a random 96-bit nonce. Each DEK seals exactly one document;
// a KEK seals one DEK per snapshot, far below GCM's random-nonce limit.
func seal(key, plaintext, aad []byte) (ct, nonce []byte, err error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, aad), nonce, nil
}

func open(key, ct, nonce, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, ErrOpen
	}
	pt, err := gcm.Open(nil, nonce, ct, aad)
	if err != nil {
		return nil, ErrOpen
	}
	return pt, nil
}
