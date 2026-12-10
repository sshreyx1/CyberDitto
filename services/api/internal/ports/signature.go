package ports

import (
	"context"
	"crypto/ed25519"
	"errors"

	"github.com/google/uuid"
)

// SnapshotSignatureRepository keeps the machine key pinned per asset and
// each signed snapshot's verification result (migration 0018,
// docs/adr/0021). Unsigned snapshots have no row.
type SnapshotSignatureRepository interface {
	// RecordSignature stores a verified snapshot signature. The first
	// signed snapshot of an asset pins its key (trust on first use); a
	// later one by another key is recorded as asset.SignatureKeyChanged.
	// It returns the status recorded.
	RecordSignature(ctx context.Context, workspaceID, assetID, snapshotID uuid.UUID, publicKey ed25519.PublicKey) (string, error)
	// SignatureStatuses returns the recorded status of each signed
	// snapshot among ids; ids missing from the map are unsigned.
	// A snapshot recorded as asset.SignatureKeyChanged whose key is now the
	// asset's pinned key (see TrustSnapshotKey) reads as verified.
	SignatureStatuses(ctx context.Context, workspaceID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
	// TrustSnapshotKey re-pins the asset to the key that signed snapshotID,
	// for a machine that was reinstalled and made a new key. Recorded
	// results are never rewritten. It returns the key that was pinned
	// before and the one pinned now. ErrNotFound when the snapshot is not
	// this asset's or was not signed; ErrNothingToTrust when its key is
	// already the pinned one.
	TrustSnapshotKey(ctx context.Context, workspaceID, actorID, assetID, snapshotID uuid.UUID) (before, after ed25519.PublicKey, err error)
}

// ErrNothingToTrust: the snapshot's key is already the asset's pinned key.
var ErrNothingToTrust = errors.New("snapshot key is already trusted")
