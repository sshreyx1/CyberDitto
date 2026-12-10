package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ContinuousRepo is ports.ContinuousRepository on the tables of migration
// 0022 (docs/adr/0026).
type ContinuousRepo struct {
	pool *pgxpool.Pool
	// ScanQueuedTimeout matches ScanQueue.QueuedTimeout: a scheduled scan
	// nothing picked up in this long is failed before finished scans are
	// claimed. Otherwise stale requests expire only when someone reads the
	// queue, and an unattended schedule would never conclude.
	ScanQueuedTimeout time.Duration
}

func NewContinuousRepo(pool *pgxpool.Pool) *ContinuousRepo {
	return &ContinuousRepo{pool: pool, ScanQueuedTimeout: NewScanQueue(nil).QueuedTimeout}
}

var _ ports.ContinuousRepository = (*ContinuousRepo)(nil)

// ---- schedules ----

const scheduleColumns = `id, workspace_id, asset_id, cadence, weekday, minute_of_day, timezone, enabled,
	next_run_at, last_run_at, last_result, created_by, updated_by, created_at, updated_at`

func scanSchedule(row pgx.Row) (continuous.ScanSchedule, error) {
	var s continuous.ScanSchedule
	var cadence string
	var weekday *int16
	var minute int16
	err := row.Scan(&s.ID, &s.WorkspaceID, &s.AssetID, &cadence, &weekday, &minute, &s.Timezone, &s.Enabled,
		&s.NextRunAt, &s.LastRunAt, &s.LastResult, &s.CreatedBy, &s.UpdatedBy, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return s, notFound(err)
	}
	s.Cadence, s.MinuteOfDay = continuous.Cadence(cadence), int(minute)
	if weekday != nil {
		wd := time.Weekday(*weekday)
		s.Weekday = &wd
	}
	return s, nil
}

func weekdayArg(w *time.Weekday) *int16 {
	if w == nil {
		return nil
	}
	v := int16(*w)
	return &v
}

func (r *ContinuousRepo) GetSchedule(ctx context.Context, workspaceID, assetID uuid.UUID) (continuous.ScanSchedule, error) {
	var out continuous.ScanSchedule
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanSchedule(tx.QueryRow(ctx, `SELECT `+scheduleColumns+` FROM scan_schedules WHERE asset_id = $1`, assetID))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) GetScheduleByID(ctx context.Context, workspaceID, id uuid.UUID) (continuous.ScanSchedule, error) {
	var out continuous.ScanSchedule
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanSchedule(tx.QueryRow(ctx, `SELECT `+scheduleColumns+` FROM scan_schedules WHERE id = $1`, id))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) PutSchedule(ctx context.Context, s continuous.ScanSchedule) (continuous.ScanSchedule, error) {
	var out continuous.ScanSchedule
	err := withWorkspaceTx(ctx, r.pool, s.WorkspaceID, &s.UpdatedBy, func(tx pgx.Tx) error {
		// Insert-or-update by hand: ON CONFLICT DO UPDATE would need an
		// UPDATE grant on created_by, which the app role doesn't have.
		var err error
		out, err = scanSchedule(tx.QueryRow(ctx,
			`UPDATE scan_schedules
			    SET cadence = $2, weekday = $3, minute_of_day = $4, timezone = $5, enabled = $6,
			        next_run_at = $7, claimed_until = NULL, updated_by = $8, updated_at = now()
			  WHERE asset_id = $1
			 RETURNING `+scheduleColumns,
			s.AssetID, string(s.Cadence), weekdayArg(s.Weekday), int16(s.MinuteOfDay), s.Timezone, s.Enabled, s.NextRunAt, s.UpdatedBy))
		if !errors.Is(err, ports.ErrNotFound) {
			return err
		}
		out, err = scanSchedule(tx.QueryRow(ctx,
			`INSERT INTO scan_schedules (workspace_id, asset_id, cadence, weekday, minute_of_day, timezone, enabled, next_run_at, created_by, updated_by)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
			 RETURNING `+scheduleColumns,
			s.WorkspaceID, s.AssetID, string(s.Cadence), weekdayArg(s.Weekday), int16(s.MinuteOfDay), s.Timezone, s.Enabled, s.NextRunAt, s.UpdatedBy))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) DeleteSchedule(ctx context.Context, workspaceID, assetID uuid.UUID) error {
	return withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM scan_schedules WHERE asset_id = $1`, assetID)
		if err == nil && tag.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return err
	})
}

func (r *ContinuousRepo) ScheduleRan(ctx context.Context, workspaceID, id uuid.UUID, ranAt, next time.Time, result string) error {
	return withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE scan_schedules SET last_run_at = $2, next_run_at = $3, last_result = $4, claimed_until = NULL WHERE id = $1`,
			id, ranAt, next, result)
		if err == nil && tag.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return err
	})
}

func (r *ContinuousRepo) claim(ctx context.Context, sql string, args ...any) ([]ports.Due, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ports.Due
	for rows.Next() {
		var d ports.Due
		if err := rows.Scan(&d.ID, &d.WorkspaceID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *ContinuousRepo) ClaimDueSchedules(ctx context.Context, lease time.Duration, limit int) ([]ports.Due, error) {
	return r.claim(ctx, `SELECT id, workspace_id FROM cd_claim_due_scan_schedules($1, $2)`, seconds(lease), limit)
}

// ---- scheduled scans ----

const scheduledScanColumns = `scan_request_id, workspace_id, schedule_id, asset_id, created_at, checked_at,
	COALESCE(outcome, ''), COALESCE(detail, ''), undone_controls, run_id`

func scanScheduledScan(row pgx.Row) (ports.ScheduledScan, error) {
	var s ports.ScheduledScan
	err := row.Scan(&s.ScanRequestID, &s.WorkspaceID, &s.ScheduleID, &s.AssetID, &s.CreatedAt, &s.CheckedAt,
		&s.Outcome, &s.Detail, &s.UndoneControls, &s.RunID)
	return s, notFound(err)
}

func (r *ContinuousRepo) RecordScheduledScan(ctx context.Context, s ports.ScheduledScan) error {
	return withWorkspaceTx(ctx, r.pool, s.WorkspaceID, nil, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx,
			`INSERT INTO scheduled_scans (scan_request_id, workspace_id, schedule_id, asset_id)
			 VALUES ($1, $2, $3, $4) ON CONFLICT (scan_request_id) DO NOTHING`,
			s.ScanRequestID, s.WorkspaceID, s.ScheduleID, s.AssetID)
		return err
	})
}

func (r *ContinuousRepo) GetScheduledScan(ctx context.Context, workspaceID, id uuid.UUID) (ports.ScheduledScan, error) {
	var out ports.ScheduledScan
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanScheduledScan(tx.QueryRow(ctx, `SELECT `+scheduledScanColumns+` FROM scheduled_scans WHERE scan_request_id = $1`, id))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) ListScheduledScans(ctx context.Context, workspaceID, assetID uuid.UUID, limit int) ([]ports.ScheduledScan, error) {
	out := []ports.ScheduledScan{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+scheduledScanColumns+` FROM scheduled_scans WHERE asset_id = $1 ORDER BY created_at DESC LIMIT $2`, assetID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			s, err := scanScheduledScan(rows)
			if err != nil {
				return err
			}
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (r *ContinuousRepo) CheckScheduledScan(ctx context.Context, s ports.ScheduledScan) error {
	undone := s.UndoneControls
	if undone == nil {
		undone = []string{}
	}
	return withWorkspaceTx(ctx, r.pool, s.WorkspaceID, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE scheduled_scans SET checked_at = now(), outcome = $2, detail = $3, undone_controls = $4, run_id = $5, claimed_until = NULL
			  WHERE scan_request_id = $1`,
			s.ScanRequestID, s.Outcome, s.Detail, undone, s.RunID)
		if err == nil && tag.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return err
	})
}

func (r *ContinuousRepo) ClaimFinishedScheduledScans(ctx context.Context, lease time.Duration, limit int) ([]ports.Due, error) {
	// cd_expire_scans is SECURITY DEFINER and not workspace-scoped.
	if _, err := r.pool.Exec(ctx, `SELECT cd_expire_scans($1)`, seconds(r.ScanQueuedTimeout)); err != nil {
		return nil, fmt.Errorf("expire stale scans: %w", err)
	}
	return r.claim(ctx, `SELECT scan_request_id, workspace_id FROM cd_claim_finished_scheduled_scans($1, $2)`, seconds(lease), limit)
}

// ---- standing authorisations ----

const authColumns = `id, workspace_id, asset_id, twin_id, control_ids, test_guids, max_runs, period, validate_every,
	next_validation_at, statement, note, created_by, created_at, expires_at, revoked_at, revoked_by`

func scanAuthorisation(row pgx.Row) (continuous.Authorisation, error) {
	var a continuous.Authorisation
	var maxRuns int16
	var period string
	var every *string
	err := row.Scan(&a.ID, &a.WorkspaceID, &a.AssetID, &a.TwinID, &a.ControlIDs, &a.TestGUIDs, &maxRuns, &period, &every,
		&a.NextValidationAt, &a.Statement, &a.Note, &a.CreatedBy, &a.CreatedAt, &a.ExpiresAt, &a.RevokedAt, &a.RevokedBy)
	if err != nil {
		return a, notFound(err)
	}
	a.MaxRuns, a.Period = int(maxRuns), continuous.Period(period)
	if every != nil {
		p := continuous.Period(*every)
		a.ValidateEvery = &p
	}
	return a, nil
}

// lockAsset serialises authorisation changes for one machine.
func lockAsset(ctx context.Context, tx pgx.Tx, assetID uuid.UUID) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('standing_authorisation:' || $1::text, 0))`, assetID)
	return err
}

func (r *ContinuousRepo) CreateAuthorisation(ctx context.Context, a continuous.Authorisation, now time.Time) (continuous.Authorisation, error) {
	var out continuous.Authorisation
	err := withWorkspaceTx(ctx, r.pool, a.WorkspaceID, &a.CreatedBy, func(tx pgx.Tx) error {
		if err := lockAsset(ctx, tx, a.AssetID); err != nil {
			return err
		}
		var active bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM standing_authorisations WHERE asset_id = $1 AND revoked_at IS NULL AND expires_at > $2)`,
			a.AssetID, now).Scan(&active); err != nil {
			return err
		}
		if active {
			return ports.ErrActiveAuthorisationExists
		}
		var every *string
		if a.ValidateEvery != nil {
			v := string(*a.ValidateEvery)
			every = &v
		}
		var err error
		out, err = scanAuthorisation(tx.QueryRow(ctx,
			`INSERT INTO standing_authorisations (workspace_id, asset_id, twin_id, control_ids, test_guids, max_runs, period,
			        validate_every, next_validation_at, statement, note, created_by, created_at, expires_at)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
			 RETURNING `+authColumns,
			a.WorkspaceID, a.AssetID, a.TwinID, a.ControlIDs, a.TestGUIDs, int16(a.MaxRuns), string(a.Period),
			every, a.NextValidationAt, a.Statement, a.Note, a.CreatedBy, now, a.ExpiresAt))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) GetAuthorisation(ctx context.Context, workspaceID, id uuid.UUID) (continuous.Authorisation, error) {
	var out continuous.Authorisation
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		var err error
		out, err = scanAuthorisation(tx.QueryRow(ctx, `SELECT `+authColumns+` FROM standing_authorisations WHERE id = $1`, id))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) ListAuthorisations(ctx context.Context, workspaceID uuid.UUID, assetID *uuid.UUID) ([]continuous.Authorisation, error) {
	out := []continuous.Authorisation{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT `+authColumns+` FROM standing_authorisations
			WHERE ($1::uuid IS NULL OR asset_id = $1) ORDER BY created_at DESC LIMIT 100`, assetID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAuthorisation(rows)
			if err != nil {
				return err
			}
			out = append(out, a)
		}
		return rows.Err()
	})
	return out, err
}

func (r *ContinuousRepo) RevokeAuthorisation(ctx context.Context, workspaceID, id, by uuid.UUID, at time.Time) (continuous.Authorisation, error) {
	var out continuous.Authorisation
	err := withWorkspaceTx(ctx, r.pool, workspaceID, &by, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`UPDATE standing_authorisations SET revoked_at = $2, revoked_by = $3 WHERE id = $1 AND revoked_at IS NULL`,
			id, at, by); err != nil {
			return err
		}
		var err error
		out, err = scanAuthorisation(tx.QueryRow(ctx, `SELECT `+authColumns+` FROM standing_authorisations WHERE id = $1`, id))
		return err
	})
	return out, err
}

func (r *ContinuousRepo) ReserveRun(ctx context.Context, workspaceID, authID uuid.UUID, reason continuous.RunReason, controls []string, now time.Time) (continuous.StandingRun, error) {
	var out continuous.StandingRun
	if controls == nil {
		controls = []string{}
	}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		a, err := scanAuthorisation(tx.QueryRow(ctx, `SELECT `+authColumns+` FROM standing_authorisations WHERE id = $1`, authID))
		if err != nil {
			return err
		}
		// One reservation at a time per machine, so two replicas can't
		// both take the last run of the period.
		if err := lockAsset(ctx, tx, a.AssetID); err != nil {
			return err
		}
		// Re-read after the lock: a revoke that committed while we waited
		// must be seen.
		if a, err = scanAuthorisation(tx.QueryRow(ctx, `SELECT `+authColumns+` FROM standing_authorisations WHERE id = $1`, authID)); err != nil {
			return err
		}
		if !a.Active(now) {
			return ports.ErrAuthorisationInactive
		}
		var used int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM standing_runs WHERE authorisation_id = $1 AND created_at > $2`,
			authID, now.Add(-a.Period.Duration())).Scan(&used); err != nil {
			return err
		}
		if used >= a.MaxRuns {
			return ports.ErrRunLimitReached
		}
		out = continuous.StandingRun{WorkspaceID: workspaceID, AuthorisationID: authID, Reason: reason, ControlIDs: controls, CreatedAt: now}
		return tx.QueryRow(ctx,
			`INSERT INTO standing_runs (workspace_id, authorisation_id, reason, control_ids, created_at) VALUES ($1, $2, $3, $4, $5) RETURNING id`,
			workspaceID, authID, string(reason), controls, now).Scan(&out.ID)
	})
	return out, err
}

func (r *ContinuousRepo) AttachRun(ctx context.Context, workspaceID, id uuid.UUID, runID *uuid.UUID, detail string) error {
	return withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE standing_runs SET run_id = $2, detail = $3 WHERE id = $1`, id, runID, detail)
		if err == nil && tag.RowsAffected() == 0 {
			return ports.ErrNotFound
		}
		return err
	})
}

func (r *ContinuousRepo) ListStandingRuns(ctx context.Context, workspaceID, authID uuid.UUID, limit int) ([]continuous.StandingRun, error) {
	out := []continuous.StandingRun{}
	err := withWorkspaceTx(ctx, r.pool, workspaceID, nil, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx,
			`SELECT id, workspace_id, authorisation_id, reason, control_ids, run_id, detail, created_at
			   FROM standing_runs WHERE authorisation_id = $1 ORDER BY created_at DESC LIMIT $2`, authID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s continuous.StandingRun
			var reason string
			if err := rows.Scan(&s.ID, &s.WorkspaceID, &s.AuthorisationID, &reason, &s.ControlIDs, &s.RunID, &s.Detail, &s.CreatedAt); err != nil {
				return err
			}
			s.Reason = continuous.RunReason(reason)
			out = append(out, s)
		}
		return rows.Err()
	})
	return out, err
}

func (r *ContinuousRepo) ClaimDueValidations(ctx context.Context, limit int) ([]ports.Due, error) {
	return r.claim(ctx, `SELECT id, workspace_id FROM cd_claim_due_validations($1)`, limit)
}
