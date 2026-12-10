package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/envelope"
	pgdb "github.com/sshreyx1/cyberditto/services/api/internal/adapters/postgres/gen"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type AssetRepo struct {
	pool *pgxpool.Pool
	keys *envelope.Keyring // nil: snapshots are written in plaintext
}

func NewAssetRepo(pool *pgxpool.Pool) *AssetRepo {
	return &AssetRepo{pool: pool}
}

// WithSnapshotKeys encrypts new snapshot documents and decrypts sealed
// ones (docs/adr/0021). Without keys, new documents are stored in
// plaintext and reading a sealed one fails with ErrSnapshotKeyMissing.
func (r *AssetRepo) WithSnapshotKeys(k *envelope.Keyring) *AssetRepo {
	r.keys = k
	return r
}

// ErrSnapshotKeyMissing means a snapshot is encrypted but this process has
// no key that opens it.
var ErrSnapshotKeyMissing = errors.New("postgres: snapshot is encrypted and no key for it is configured (CD_SNAPSHOT_KEYS)")

// notFound maps "no row" to ports.ErrNotFound. Under RLS, a row in another
// workspace also comes back as no row, which is exactly the
// indistinguishability ports.ErrNotFound promises.
func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ports.ErrNotFound
	}
	return err
}

func (r *AssetRepo) CreateAsset(ctx context.Context, workspaceID uuid.UUID, name string) (asset.Asset, error) {
	var row pgdb.Asset
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.CreateAsset(ctx, pgdb.CreateAssetParams{WorkspaceID: workspaceID, Name: name})
		return err
	})
	if err != nil {
		return asset.Asset{}, err
	}
	return assetFromRow(row), nil
}

func (r *AssetRepo) ListAssets(ctx context.Context, workspaceID uuid.UUID) ([]asset.Asset, error) {
	var rows []pgdb.Asset
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		rows, err = q.ListAssets(ctx, workspaceID)
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]asset.Asset, 0, len(rows))
	for _, row := range rows {
		out = append(out, assetFromRow(row))
	}
	return out, nil
}

func (r *AssetRepo) GetAsset(ctx context.Context, workspaceID, id uuid.UUID) (asset.Asset, error) {
	var row pgdb.Asset
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.GetAsset(ctx, pgdb.GetAssetParams{ID: id, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return asset.Asset{}, notFound(err)
	}
	return assetFromRow(row), nil
}

// CreateSnapshot takes a per-asset advisory lock so concurrent uploads for
// the same asset can't both read the same "next version" (the UNIQUE
// (asset_id, version) constraint would reject the loser anyway; the lock
// turns that into a clean serialisation instead of an error).
func (r *AssetRepo) CreateSnapshot(ctx context.Context, workspaceID, assetID uuid.UUID, data []byte, sha256 string) (asset.Snapshot, error) {
	// The id is part of the associated data, so it is chosen here.
	params := pgdb.CreateSnapshotParams{ID: uuid.New(), WorkspaceID: workspaceID, AssetID: assetID, Sha256: sha256}
	if r.keys != nil {
		s, err := r.keys.Seal(data, envelope.SnapshotAAD(workspaceID, params.ID))
		if err != nil {
			return asset.Snapshot{}, err
		}
		params.DataCiphertext, params.DataNonce = s.Ciphertext, s.Nonce
		params.DekWrapped, params.DekNonce, params.KeyID = s.WrappedDEK, s.WrapNonce, &s.KeyID
	} else {
		params.Data = data
	}
	var row pgdb.CreateSnapshotRow
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		if _, err := q.GetAsset(ctx, pgdb.GetAssetParams{ID: assetID, WorkspaceID: workspaceID}); err != nil {
			return notFound(err)
		}
		if err := advisoryLock(ctx, q, "snapshot:"+assetID.String()); err != nil {
			return err
		}
		version, err := q.NextSnapshotVersion(ctx, assetID)
		if err != nil {
			return err
		}
		params.Version = version
		row, err = q.CreateSnapshot(ctx, params)
		return err
	})
	if err != nil {
		return asset.Snapshot{}, err
	}
	return asset.Snapshot{
		ID: row.ID, WorkspaceID: row.WorkspaceID, AssetID: row.AssetID,
		Version: int(row.Version), SHA256: row.Sha256, Data: data,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

func (r *AssetRepo) ListSnapshots(ctx context.Context, workspaceID, assetID uuid.UUID) ([]asset.Snapshot, error) {
	var rows []pgdb.ListSnapshotSummariesForAssetRow
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		rows, err = q.ListSnapshotSummariesForAsset(ctx, pgdb.ListSnapshotSummariesForAssetParams{AssetID: assetID, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]asset.Snapshot, 0, len(rows))
	for _, row := range rows {
		out = append(out, asset.Snapshot{
			ID: row.ID, WorkspaceID: row.WorkspaceID, AssetID: row.AssetID,
			Version: int(row.Version), SHA256: row.Sha256, CreatedAt: row.CreatedAt.Time,
		})
	}
	return out, nil
}

func (r *AssetRepo) GetSnapshot(ctx context.Context, workspaceID, id uuid.UUID) (asset.Snapshot, error) {
	var row pgdb.Snapshot
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.GetSnapshot(ctx, pgdb.GetSnapshotParams{ID: id, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return asset.Snapshot{}, notFound(err)
	}
	return r.snapshotFromRow(row)
}

func assetFromRow(row pgdb.Asset) asset.Asset {
	return asset.Asset{
		ID: row.ID, WorkspaceID: row.WorkspaceID, Name: row.Name,
		CreatedAt: row.CreatedAt.Time, UpdatedAt: row.UpdatedAt.Time,
	}
}

// snapshotFromRow returns the document in plaintext, opening it when the
// row is sealed. A row that fails to open is an error, never empty data.
func (r *AssetRepo) snapshotFromRow(row pgdb.Snapshot) (asset.Snapshot, error) {
	data := row.Data
	if row.KeyID != nil {
		if r.keys == nil {
			return asset.Snapshot{}, ErrSnapshotKeyMissing
		}
		var err error
		data, err = r.keys.Open(sealedFromRow(row.DataCiphertext, row.DataNonce, row.DekWrapped, row.DekNonce, *row.KeyID),
			envelope.SnapshotAAD(row.WorkspaceID, row.ID))
		if err != nil {
			return asset.Snapshot{}, fmt.Errorf("open snapshot %s: %w", row.ID, err)
		}
	}
	return asset.Snapshot{
		ID: row.ID, WorkspaceID: row.WorkspaceID, AssetID: row.AssetID,
		Version: int(row.Version), SHA256: row.Sha256, Data: data,
		CreatedAt: row.CreatedAt.Time,
	}, nil
}

func sealedFromRow(ct, nonce, wrapped, wrapNonce []byte, keyID string) envelope.Sealed {
	return envelope.Sealed{Ciphertext: ct, Nonce: nonce, WrappedDEK: wrapped, WrapNonce: wrapNonce, KeyID: keyID}
}

func (r *AssetRepo) DeleteAsset(ctx context.Context, workspaceID, id uuid.UUID) error {
	return withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		// Lock the asset so no twin can be built from it meanwhile.
		var locked uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM assets WHERE id = $1 FOR UPDATE`, id).Scan(&locked); err != nil {
			return notFound(err)
		}
		var live int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM twins t JOIN snapshots s ON s.id = t.snapshot_id
			  WHERE s.asset_id = $1 AND t.state <> 'destroyed'`, id).Scan(&live); err != nil {
			return err
		}
		if live > 0 {
			return ports.ErrAssetHasTwins
		}
		_, err := tx.Exec(ctx, `DELETE FROM assets WHERE id = $1`, id)
		return err
	})
}
