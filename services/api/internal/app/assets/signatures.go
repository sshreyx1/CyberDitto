package assets

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// WithSignatures turns on snapshot signature checking and key pinning
// (docs/adr/0023). Without it signatures are still verified on upload (a
// bad one is always refused), but nothing is pinned and every snapshot
// summary leaves the signature state out.
func (s *Service) WithSignatures(repo ports.SnapshotSignatureRepository) *Service {
	s.signatures = repo
	return s
}

// verifySignature refuses a snapshot whose signature does not verify and
// returns the signing key (nil when unsigned).
func verifySignature(body []byte) (ed25519.PublicKey, error) {
	return asset.VerifySignature(body)
}

// recordSignature pins or checks the key for a stored snapshot and
// returns its signature state.
func (s *Service) recordSignature(ctx context.Context, workspaceID, assetID, snapshotID uuid.UUID, pub ed25519.PublicKey) (string, error) {
	if s.signatures == nil {
		return "", nil
	}
	if pub == nil {
		return asset.SignatureUnsigned, nil
	}
	status, err := s.signatures.RecordSignature(ctx, workspaceID, assetID, snapshotID, pub)
	if err != nil {
		return "", fmt.Errorf("assets: record snapshot signature: %w", err)
	}
	return status, nil
}

// withSignatureStatus fills in Signature on each snapshot.
func (s *Service) withSignatureStatus(ctx context.Context, workspaceID uuid.UUID, snaps []asset.Snapshot) error {
	if s.signatures == nil || len(snaps) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(snaps))
	for i, sn := range snaps {
		ids[i] = sn.ID
	}
	st, err := s.signatures.SignatureStatuses(ctx, workspaceID, ids)
	if err != nil {
		return fmt.Errorf("assets: snapshot signatures: %w", err)
	}
	for i := range snaps {
		if v, ok := st[snaps[i].ID]; ok {
			snaps[i].Signature = v
		} else {
			snaps[i].Signature = asset.SignatureUnsigned
		}
	}
	return nil
}

// ErrSigningDisabled: the service runs without signature pinning.
var ErrSigningDisabled = errors.New("assets: snapshot signing is not enabled")

// TrustSnapshotKey makes the key that signed snapshotID the machine's
// trusted key, for a machine that was reinstalled (docs/adr/0023). Only a
// person can tell a reinstall from a snapshot made somewhere else, so this
// is an explicit, audited action; the asset's earlier results stand.
func (s *Service) TrustSnapshotKey(ctx context.Context, actorID, workspaceID, assetID, snapshotID uuid.UUID) error {
	if s.signatures == nil {
		return ErrSigningDisabled
	}
	before, after, err := s.signatures.TrustSnapshotKey(ctx, workspaceID, actorID, assetID, snapshotID)
	if err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, workspaceID, &actorID, "asset.signing_key.trust", "asset", assetID.String(),
		map[string]any{"snapshot_id": snapshotID.String(), "from": KeyFingerprint(before), "to": KeyFingerprint(after)})
	return err
}

// KeyFingerprint is the first 16 hex digits of the key's SHA-256, enough to
// tell keys apart in the audit log.
func KeyFingerprint(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}
