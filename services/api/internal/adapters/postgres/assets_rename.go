package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
)

func (r *AssetRepo) RenameAsset(ctx context.Context, workspaceID, id uuid.UUID, name, onlyIfName string) (asset.Asset, bool, error) {
	var out asset.Asset
	renamed := false
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		row := tx.QueryRow(ctx,
			`UPDATE assets SET name = $2, updated_at = now()
			  WHERE id = $1 AND ($3 = '' OR name = $3)
			  RETURNING id, workspace_id, name, created_at, updated_at`, id, name, onlyIfName)
		err := row.Scan(&out.ID, &out.WorkspaceID, &out.Name, &out.CreatedAt, &out.UpdatedAt)
		if err == nil {
			renamed = true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Not renamed: either there is no such asset, or its name had
		// already changed.
		err = tx.QueryRow(ctx, `SELECT id, workspace_id, name, created_at, updated_at FROM assets WHERE id = $1`, id).
			Scan(&out.ID, &out.WorkspaceID, &out.Name, &out.CreatedAt, &out.UpdatedAt)
		return notFound(err)
	})
	return out, renamed, err
}
