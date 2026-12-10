package ports

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
)

// ErrNotFound is what repositories return when a row doesn't exist in the
// caller's workspace — including when it exists in a different one, which
// must be indistinguishable from not existing at all.
var ErrNotFound = errors.New("not found")

// AssetRepository persists assets and their immutable snapshots.
type AssetRepository interface {
	CreateAsset(ctx context.Context, workspaceID uuid.UUID, name string) (asset.Asset, error)
	ListAssets(ctx context.Context, workspaceID uuid.UUID) ([]asset.Asset, error)
	GetAsset(ctx context.Context, workspaceID, id uuid.UUID) (asset.Asset, error)
	// CreateSnapshot assigns the next version for assetID atomically.
	CreateSnapshot(ctx context.Context, workspaceID, assetID uuid.UUID, data []byte, sha256 string) (asset.Snapshot, error)
	// ListSnapshots returns summaries (Data is nil).
	ListSnapshots(ctx context.Context, workspaceID, assetID uuid.UUID) ([]asset.Snapshot, error)
	GetSnapshot(ctx context.Context, workspaceID, id uuid.UUID) (asset.Snapshot, error)
	// DeleteAsset removes the asset with its snapshots and assessments.
	// ErrAssetHasTwins while any of its twins is not destroyed.
	DeleteAsset(ctx context.Context, workspaceID, id uuid.UUID) error
	// RenameAsset sets the asset's name. With onlyIfName set, the name is
	// changed only while it is still exactly onlyIfName (renamed=false
	// otherwise), so an automatic rename never overwrites a person's choice.
	RenameAsset(ctx context.Context, workspaceID, id uuid.UUID, name, onlyIfName string) (a asset.Asset, renamed bool, err error)
}

// LocalScanner runs the collector on the API's own machine.
type LocalScanner interface {
	// Available says whether a local scan can run here, and if not why.
	Available() (bool, string)
	// Scan runs the collector (elevated, after the person at the machine
	// approves) and returns the snapshot JSON it wrote.
	Scan(ctx context.Context) ([]byte, error)
}

// ErrScanDeclined: the person at the machine declined the elevation prompt.
var ErrScanDeclined = errors.New("the administrator prompt was declined, so nothing was scanned")
