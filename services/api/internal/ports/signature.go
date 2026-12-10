package ports

import (
	"context"
	"crypto/ed25519"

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
	SignatureStatuses(ctx context.Context, workspaceID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error)
}
