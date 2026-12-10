package main

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"io"

	"github.com/sshreyx1/cyberditto/services/collector/internal/elevation"
	"github.com/sshreyx1/cyberditto/services/collector/internal/signing"
	"github.com/sshreyx1/cyberditto/services/collector/internal/snapshot"
)

// Seams for tests: the real ones read this process's token and show a UAC
// prompt, neither of which a unit test may do.
var (
	isElevated = elevation.Elevated
	relaunch   = elevation.Relaunch
	loadKey    = signing.LoadOrCreate
)

// signSnapshot embeds key's signature over snap (docs/adr/0021).
func signSnapshot(snap *snapshot.Snapshot, key ed25519.PrivateKey) error {
	snap.Signature = nil
	doc, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("encode snapshot for signing: %w", err)
	}
	e, err := signing.Sign(doc, key)
	if err != nil {
		return err
	}
	snap.Signature = &snapshot.Signature{Alg: e.Alg, PublicKey: e.PublicKey, Value: e.Signature}
	return nil
}

// machineKey returns the signing key, or nil with the reason it is not
// available. The default key directory is only for an elevated run: it is
// restricted to administrators, and creating it from a standard account
// would leave that account owning the machine's key.
func machineKey(keyDir string, elevated bool, stderr io.Writer) ed25519.PrivateKey {
	dir := keyDir
	if dir == "" {
		if !elevated {
			fmt.Fprintln(stderr, "collector: not elevated, so the snapshot is not signed (the machine key is readable by administrators only)")
			return nil
		}
		dir = signing.DefaultKeyDir()
	}
	key, err := loadKey(dir)
	if err != nil {
		fmt.Fprintf(stderr, "collector: the snapshot is not signed: %v\n", err)
		return nil
	}
	return key
}
