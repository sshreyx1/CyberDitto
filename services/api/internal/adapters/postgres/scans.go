package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ScanQueue is ports.ScanQueue on scan_requests (migration 0014).
type ScanQueue struct {
	pool *pgxpool.Pool
	// QueuedTimeout: a request nothing claimed in this long fails.
	QueuedTimeout time.Duration
}

func NewScanQueue(pool *pgxpool.Pool) *ScanQueue {
	return &ScanQueue{pool: pool, QueuedTimeout: 2 * time.Minute}
}

var _ ports.ScanQueue = (*ScanQueue)(nil)

const scanColumns = `id, workspace_id, asset_id, requested_by, status, COALESCE(detail, ''), snapshot_id, assessment_id,
	score::float8, created_at, started_at, finished_at`

func scanScan(row pgx.Row) (ports.ScanRequest, error) {
	var s ports.ScanRequest
	err := row.Scan(&s.ID, &s.WorkspaceID, &s.AssetID, &s.RequestedBy, &s.Status, &s.Detail, &s.SnapshotID, &s.AssessmentID,
		&s.Score, &s.CreatedAt, &s.StartedAt, &s.FinishedAt)
	return s, err
}

func (q *ScanQueue) expire(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT cd_expire_scans($1)`, seconds(q.QueuedTimeout))
	return err
}

func (q *ScanQueue) Request(ctx context.Context, workspaceID, assetID, userID uuid.UUID) (ports.ScanRequest, error) {
	var out ports.ScanRequest
	err := withWorkspaceTx(ctx, q.pool, workspaceID, &userID, func(tx pgx.Tx) error {
		if err := q.expire(ctx, tx); err != nil {
			return err
		}
		var err error
		out, err = scanScan(tx.QueryRow(ctx,
			`INSERT INTO scan_requests (workspace_id, asset_id, requested_by) VALUES ($1, $2, $3)
			 RETURNING `+scanColumns, workspaceID, assetID, userID))
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return errOpenScan
		}
		return err
	})
	if errors.Is(err, errOpenScan) {
		// A scan of this machine is already open: join it.
		err = withWorkspaceTx(ctx, q.pool, workspaceID, &userID, func(tx pgx.Tx) error {
			var err error
			out, err = scanScan(tx.QueryRow(ctx,
				`SELECT `+scanColumns+` FROM scan_requests WHERE asset_id = $1 AND status IN ('queued', 'running')`, assetID))
			return err
		})
	}
	return out, err
}

var errOpenScan = errors.New("scan already open")

func (q *ScanQueue) Get(ctx context.Context, workspaceID, id uuid.UUID) (ports.ScanRequest, error) {
	var out ports.ScanRequest
	err := withWorkspaceTx(ctx, q.pool, workspaceID, nil, func(tx pgx.Tx) error {
		if err := q.expire(ctx, tx); err != nil {
			return err
		}
		var err error
		out, err = scanScan(tx.QueryRow(ctx, `SELECT `+scanColumns+` FROM scan_requests WHERE id = $1`, id))
		return notFound(err)
	})
	return out, err
}

func (q *ScanQueue) List(ctx context.Context, workspaceID uuid.UUID, assetID *uuid.UUID, since time.Time, limit int) ([]ports.ScanRequest, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var out []ports.ScanRequest
	err := withWorkspaceTx(ctx, q.pool, workspaceID, nil, func(tx pgx.Tx) error {
		if err := q.expire(ctx, tx); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`SELECT `+scanColumns+` FROM scan_requests
			  WHERE ($1::uuid IS NULL OR asset_id = $1)
			    AND (status IN ('queued', 'running') OR COALESCE(finished_at, created_at) >= $2)
			  ORDER BY created_at DESC LIMIT $3`, assetID, since, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, err := scanScan(rows)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (q *ScanQueue) Claim(ctx context.Context, owner string, lease time.Duration) (*ports.ScanClaim, error) {
	var c ports.ScanClaim
	err := q.pool.QueryRow(ctx, `SELECT id, workspace_id, asset_id, requested_by FROM cd_claim_scan($1, $2)`,
		owner, seconds(lease)).Scan(&c.ID, &c.WorkspaceID, &c.AssetID, &c.RequestedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (q *ScanQueue) Claimed(ctx context.Context, id uuid.UUID, owner string) (*ports.ScanClaim, error) {
	var c ports.ScanClaim
	err := q.pool.QueryRow(ctx, `SELECT id, workspace_id, asset_id, requested_by FROM cd_claimed_scan($1, $2)`,
		id, owner).Scan(&c.ID, &c.WorkspaceID, &c.AssetID, &c.RequestedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (q *ScanQueue) Finish(ctx context.Context, id uuid.UUID, owner string, res ports.ScanResult) (bool, error) {
	var ok bool
	err := q.pool.QueryRow(ctx, `SELECT cd_finish_scan($1, $2, $3, $4, $5, $6)`,
		id, owner, res.Error, res.SnapshotID, res.AssessmentID, res.Score).Scan(&ok)
	return ok, err
}

func (q *ScanQueue) HelperSeen(ctx context.Context) (time.Time, error) {
	var t *time.Time
	if err := q.pool.QueryRow(ctx, `SELECT cd_scan_helper_seen()`).Scan(&t); err != nil {
		return time.Time{}, err
	}
	if t == nil {
		return time.Time{}, nil
	}
	return *t, nil
}
