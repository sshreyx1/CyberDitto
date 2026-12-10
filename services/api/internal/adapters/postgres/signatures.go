package postgres

import (
	"bytes"
	"context"
	"crypto/ed25519"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// SignatureRepo pins each asset's collector key and records snapshot
// signature results (migration 0018). Hand-written pgx, under RLS.
type SignatureRepo struct {
	pool *pgxpool.Pool
}

func NewSignatureRepo(pool *pgxpool.Pool) *SignatureRepo { return &SignatureRepo{pool: pool} }

var _ ports.SnapshotSignatureRepository = (*SignatureRepo)(nil)

// RecordSignature pins pub for the asset if nothing is pinned yet (of two
// concurrent first uploads, the first insert wins and the other compares
// against it) and records the snapshot's status.
func (r *SignatureRepo) RecordSignature(ctx context.Context, workspaceID, assetID, snapshotID uuid.UUID, pub ed25519.PublicKey) (string, error) {
	var status string
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		// Foreign keys ignore RLS: check under RLS that the snapshot is
		// this asset's and both are in this workspace, so no pin or result
		// can be written against another workspace's asset.
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM snapshots s JOIN assets a ON a.id = s.asset_id
			WHERE s.id = $1 AND s.asset_id = $2 AND s.workspace_id = $3 AND a.workspace_id = $3)`,
			snapshotID, assetID, workspaceID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ports.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_signing_keys (asset_id, workspace_id, public_key, first_snapshot_id)
			VALUES ($1, $2, $3, $4) ON CONFLICT (asset_id) DO NOTHING`,
			assetID, workspaceID, []byte(pub), snapshotID); err != nil {
			return err
		}
		var pinned []byte
		if err := tx.QueryRow(ctx, `SELECT public_key FROM asset_signing_keys WHERE asset_id = $1`, assetID).Scan(&pinned); err != nil {
			return notFound(err)
		}
		status = asset.SignatureVerified
		if !bytes.Equal(pinned, pub) {
			status = asset.SignatureKeyChanged
		}
		_, err := tx.Exec(ctx, `INSERT INTO snapshot_signatures (snapshot_id, workspace_id, asset_id, public_key, status)
			VALUES ($1, $2, $3, $4, $5)`, snapshotID, workspaceID, assetID, []byte(pub), status)
		return err
	})
	if err != nil {
		return "", err
	}
	return status, nil
}

func (r *SignatureRepo) SignatureStatuses(ctx context.Context, workspaceID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		// A flagged snapshot signed by the key the asset trusts now reads
		// as verified (TrustSnapshotKey).
		rows, err := tx.Query(ctx, `SELECT s.snapshot_id,
				CASE WHEN s.status = 'key_changed' AND k.public_key = s.public_key THEN 'verified' ELSE s.status END
			FROM snapshot_signatures s LEFT JOIN asset_signing_keys k ON k.asset_id = s.asset_id
			WHERE s.workspace_id = $1 AND s.snapshot_id = ANY($2)`, workspaceID, ids)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var s string
			if err := rows.Scan(&id, &s); err != nil {
				return err
			}
			out[id] = s
		}
		return rows.Err()
	})
	return out, err
}

// TrustSnapshotKey re-pins the asset to the key that signed snapshotID.
func (r *SignatureRepo) TrustSnapshotKey(ctx context.Context, workspaceID, actorID, assetID, snapshotID uuid.UUID) (before, after ed25519.PublicKey, err error) {
	err = withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var key []byte
		if err := tx.QueryRow(ctx, `SELECT public_key FROM snapshot_signatures
			WHERE snapshot_id = $1 AND asset_id = $2 AND workspace_id = $3`, snapshotID, assetID, workspaceID).Scan(&key); err != nil {
			return notFound(err)
		}
		var pinned []byte
		if err := tx.QueryRow(ctx, `SELECT public_key FROM asset_signing_keys WHERE asset_id = $1 FOR UPDATE`, assetID).Scan(&pinned); err != nil {
			return notFound(err)
		}
		if bytes.Equal(pinned, key) {
			return ports.ErrNothingToTrust
		}
		if _, err := tx.Exec(ctx, `UPDATE asset_signing_keys SET public_key = $2, trusted_by = $3, trusted_at = now()
			WHERE asset_id = $1`, assetID, key, actorID); err != nil {
			return err
		}
		before, after = pinned, key
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return before, after, nil
}
