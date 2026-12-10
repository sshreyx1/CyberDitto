package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// BaselineRepo is ports.BaselineRepository on baselines and
// baseline_validations (migration 0023).
type BaselineRepo struct {
	pool *pgxpool.Pool
}

func NewBaselineRepo(pool *pgxpool.Pool) *BaselineRepo { return &BaselineRepo{pool: pool} }

var _ ports.BaselineRepository = (*BaselineRepo)(nil)

const baselineColumns = `id, workspace_id, name, source, filename, sha256, plan, status, created_by, created_at, approved_by, approved_at`

func scanBaseline(row pgx.Row) (baseline.Baseline, error) {
	var b baseline.Baseline
	var plan []byte
	var source, status string
	if err := row.Scan(&b.ID, &b.WorkspaceID, &b.Name, &source, &b.Filename, &b.SHA256, &plan, &status, &b.CreatedBy, &b.CreatedAt, &b.ApprovedBy, &b.ApprovedAt); err != nil {
		return baseline.Baseline{}, err
	}
	b.Source, b.Status = baseline.Source(source), baseline.Status(status)
	if err := json.Unmarshal(plan, &b.Plan); err != nil {
		return baseline.Baseline{}, fmt.Errorf("baselines: decode plan: %w", err)
	}
	return b, nil
}

func (r *BaselineRepo) Create(ctx context.Context, b baseline.Baseline) (baseline.Baseline, error) {
	plan, err := json.Marshal(b.Plan)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("baselines: encode plan: %w", err)
	}
	var out baseline.Baseline
	actor := b.CreatedBy
	err = withWorkspaceTx(ctx, r.pool, b.WorkspaceID, &actor, func(tx pgx.Tx) error {
		var err error
		out, err = scanBaseline(tx.QueryRow(ctx,
			`INSERT INTO baselines (workspace_id, name, source, filename, sha256, plan, status, created_by)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+baselineColumns,
			b.WorkspaceID, b.Name, string(b.Source), b.Filename, b.SHA256, plan, string(b.Status), b.CreatedBy))
		return err
	})
	return out, err
}

func (r *BaselineRepo) Get(ctx context.Context, workspaceID, id uuid.UUID) (baseline.Baseline, error) {
	var out baseline.Baseline
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanBaseline(tx.QueryRow(ctx, `SELECT `+baselineColumns+` FROM baselines WHERE id = $1 AND workspace_id = $2`, id, workspaceID))
		return err
	})
	return out, notFound(err)
}

func (r *BaselineRepo) List(ctx context.Context, workspaceID uuid.UUID, limit int) ([]baseline.Baseline, error) {
	out := []baseline.Baseline{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+baselineColumns+` FROM baselines WHERE workspace_id = $1 ORDER BY created_at DESC LIMIT $2`, workspaceID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			b, err := scanBaseline(rows)
			if err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func (r *BaselineRepo) Approve(ctx context.Context, workspaceID, id, approverID uuid.UUID, sha string, at time.Time) (baseline.Baseline, error) {
	var out baseline.Baseline
	err := withWorkspaceTx(ctx, r.pool, workspaceID, &approverID, func(tx pgx.Tx) error {
		var status, stored string
		err := tx.QueryRow(ctx, `SELECT status, sha256 FROM baselines WHERE id = $1 AND workspace_id = $2 FOR UPDATE`, id, workspaceID).Scan(&status, &stored)
		if err != nil {
			return err
		}
		if status != string(baseline.StatusPendingApproval) {
			return ports.ErrBaselineNotPending
		}
		if stored != sha {
			return ports.ErrBaselineChanged
		}
		out, err = scanBaseline(tx.QueryRow(ctx,
			`UPDATE baselines SET status = 'approved', approved_by = $3, approved_at = $4
			  WHERE id = $1 AND workspace_id = $2 AND status = 'pending_approval' RETURNING `+baselineColumns,
			id, workspaceID, approverID, at))
		return err
	})
	if errors.Is(err, ports.ErrBaselineNotPending) || errors.Is(err, ports.ErrBaselineChanged) {
		return baseline.Baseline{}, err
	}
	return out, notFound(err)
}

func (r *BaselineRepo) CreateValidation(ctx context.Context, v ports.BaselineValidation) error {
	rep, err := json.Marshal(v.Report)
	if err != nil {
		return fmt.Errorf("baselines: encode report: %w", err)
	}
	return withWorkspaceTx(ctx, r.pool, v.WorkspaceID, nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO baseline_validations (run_id, workspace_id, baseline_id, report) VALUES ($1, $2, $3, $4)`,
			v.RunID, v.WorkspaceID, v.BaselineID, rep)
		return err
	})
}

func (r *BaselineRepo) SetValidationReport(ctx context.Context, workspaceID, runID uuid.UUID, rep baseline.Report) error {
	raw, err := json.Marshal(rep)
	if err != nil {
		return fmt.Errorf("baselines: encode report: %w", err)
	}
	return withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE baseline_validations SET report = $3 WHERE run_id = $1 AND workspace_id = $2`, runID, workspaceID, raw)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

const validationColumns = `run_id, workspace_id, baseline_id, report, created_at`

func scanValidation(row pgx.Row) (ports.BaselineValidation, error) {
	var v ports.BaselineValidation
	var rep []byte
	if err := row.Scan(&v.RunID, &v.WorkspaceID, &v.BaselineID, &rep, &v.CreatedAt); err != nil {
		return ports.BaselineValidation{}, err
	}
	if err := json.Unmarshal(rep, &v.Report); err != nil {
		return ports.BaselineValidation{}, fmt.Errorf("baselines: decode report: %w", err)
	}
	return v, nil
}

func (r *BaselineRepo) GetValidation(ctx context.Context, workspaceID, runID uuid.UUID) (ports.BaselineValidation, error) {
	var out ports.BaselineValidation
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanValidation(tx.QueryRow(ctx, `SELECT `+validationColumns+` FROM baseline_validations WHERE run_id = $1 AND workspace_id = $2`, runID, workspaceID))
		return err
	})
	return out, notFound(err)
}

func (r *BaselineRepo) ListValidations(ctx context.Context, workspaceID uuid.UUID, limit int) ([]ports.BaselineValidation, error) {
	out := []ports.BaselineValidation{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+validationColumns+` FROM baseline_validations WHERE workspace_id = $1 ORDER BY created_at DESC LIMIT $2`, workspaceID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			v, err := scanValidation(rows)
			if err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, err
}
