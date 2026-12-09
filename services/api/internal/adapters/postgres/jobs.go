package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// JobQueue is ports.JobQueue on the jobs table (migration 0011). Enqueue
// and RequestCancel run under the caller's workspace (row-level
// security); claiming, renewing and finishing go through the
// cd_*_job functions, which are the only cross-workspace path.
type JobQueue struct {
	pool *pgxpool.Pool
}

func NewJobQueue(pool *pgxpool.Pool) *JobQueue { return &JobQueue{pool: pool} }

var _ ports.JobQueue = (*JobQueue)(nil)

func (q *JobQueue) inWorkspace(ctx context.Context, workspaceID uuid.UUID, fn func(tx pgx.Tx) error) error {
	tx, err := q.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_workspace_id', $1, true)`, workspaceID.String()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('app.current_user_id', $1, true)`, uuid.Nil.String()); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (q *JobQueue) Enqueue(ctx context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID, actorID *uuid.UUID) error {
	return q.inWorkspace(ctx, workspaceID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO jobs (workspace_id, kind, subject_id, actor_id) VALUES ($1, $2, $3, $4)`,
			workspaceID, kind, subjectID, actorID)
		return err
	})
}

func seconds(d time.Duration) int {
	if s := int(d / time.Second); s > 0 {
		return s
	}
	return 1
}

func (q *JobQueue) Claim(ctx context.Context, owner string, lease time.Duration) (*ports.Job, error) {
	var j ports.Job
	err := q.pool.QueryRow(ctx, `SELECT id, workspace_id, kind, subject_id, actor_id, attempts FROM cd_claim_job($1, $2)`,
		owner, seconds(lease)).Scan(&j.ID, &j.WorkspaceID, &j.Kind, &j.SubjectID, &j.ActorID, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &j, nil
}

func (q *JobQueue) Renew(ctx context.Context, id uuid.UUID, owner string, lease time.Duration) (string, error) {
	var res string
	err := q.pool.QueryRow(ctx, `SELECT cd_renew_job($1, $2, $3)`, id, owner, seconds(lease)).Scan(&res)
	return res, err
}

func (q *JobQueue) Finish(ctx context.Context, id uuid.UUID, owner string, errMsg string) error {
	_, err := q.pool.Exec(ctx, `SELECT cd_finish_job($1, $2, $3)`, id, owner, errMsg)
	return err
}

func (q *JobQueue) RequestCancel(ctx context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID) (bool, error) {
	var live bool
	err := q.inWorkspace(ctx, workspaceID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx,
			`UPDATE jobs SET cancel_requested = true, updated_at = now()
			  WHERE workspace_id = $1 AND kind = $2 AND subject_id = $3
			  RETURNING state = 'running' AND COALESCE(lease_until > now(), false)`,
			workspaceID, kind, subjectID).Scan(&live)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return nil
	})
	return live, err
}
