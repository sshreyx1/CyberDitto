package fake

import (
	"context"
	"crypto/ed25519"
	"sync"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// SignatureRepo is an in-memory ports.SnapshotSignatureRepository with the
// same trust-on-first-use rule as the Postgres one.
type SignatureRepo struct {
	mu     sync.Mutex
	pinned map[uuid.UUID]ed25519.PublicKey // asset -> key
	status map[uuid.UUID]sigRow            // snapshot -> status
}

type sigRow struct {
	workspace uuid.UUID
	status    string
}

func NewSignatureRepo() *SignatureRepo {
	return &SignatureRepo{pinned: map[uuid.UUID]ed25519.PublicKey{}, status: map[uuid.UUID]sigRow{}}
}

var _ ports.SnapshotSignatureRepository = (*SignatureRepo)(nil)

func (r *SignatureRepo) RecordSignature(_ context.Context, workspaceID, assetID, snapshotID uuid.UUID, pub ed25519.PublicKey) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := asset.SignatureVerified
	if pin, ok := r.pinned[assetID]; !ok {
		r.pinned[assetID] = append(ed25519.PublicKey(nil), pub...)
	} else if !pin.Equal(pub) {
		status = asset.SignatureKeyChanged
	}
	r.status[snapshotID] = sigRow{workspace: workspaceID, status: status}
	return status, nil
}

func (r *SignatureRepo) SignatureStatuses(_ context.Context, workspaceID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[uuid.UUID]string{}
	for _, id := range ids {
		if row, ok := r.status[id]; ok && row.workspace == workspaceID {
			out[id] = row.status
		}
	}
	return out, nil
}
