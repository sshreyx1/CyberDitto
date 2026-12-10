package signing

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// KeyFile is the private key's file name inside the key directory.
const KeyFile = "signing-key.pem"

// LoadOrCreate returns the machine's signing key from dir, creating the
// directory (restricted to administrators/SYSTEM, or root, and the owner)
// and a new key on first use. It refuses a directory or key file that
// someone other than an administrator, SYSTEM/root or the current user
// owns, or (outside Windows) that others can read or write: a key planted
// by another user would let them sign as this machine.
//
// The private key never leaves this directory: it is not written to the
// snapshot, the pseudonymisation map, or anything uploaded.
func LoadOrCreate(dir string) (ed25519.PrivateKey, error) {
	if err := ensureKeyDir(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, KeyFile)
	key, err := readKey(path)
	if err == nil {
		return key, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("signing: generate key: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("signing: encode key: %w", err)
	}
	// O_EXCL: if another run created the key a moment ago, use theirs.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return readKey(path)
	}
	if err != nil {
		return nil, fmt.Errorf("signing: create key file: %w", err)
	}
	werr := pem.Encode(f, &pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("signing: write key file: %w", werr)
	}
	return priv, nil
}

func readKey(path string) (ed25519.PrivateKey, error) {
	if err := checkKeyFile(path); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, fmt.Errorf("signing: %s is not a PEM private key", path)
	}
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("signing: %s: %w", path, err)
	}
	priv, ok := k.(ed25519.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("signing: %s is not an Ed25519 key", path)
	}
	return priv, nil
}
