package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
)

// ScheduledScan is one scan a schedule queued, and what the server made of
// it once it finished.
type ScheduledScan struct {
	ScanRequestID  uuid.UUID
	WorkspaceID    uuid.UUID
	ScheduleID     *uuid.UUID
	AssetID        uuid.UUID
	CreatedAt      time.Time
	CheckedAt      *time.Time
	Outcome        string
	Detail         string
	UndoneControls []string
	RunID          *uuid.UUID
}

// What the server concluded about a finished scheduled scan.
const (
	CheckScanFailed    = "scan_failed"
	CheckNoChange      = "no_change"
	CheckRegressed     = "regressed"      // settings got worse; none was a proven fix
	CheckUndoneAlert   = "undone_alert"   // a proven fix was undone; no authorisation, alert only
	CheckRetestStarted = "retest_started" // a re-test ran under a standing authorisation
	CheckRetestRefused = "retest_refused" // an authorisation applied but the run was refused
	CheckNotComparable = "not_comparable" // first scan, or a different rule version
)

// Due is a row a scheduler claimed, with the workspace it belongs to.
type Due struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
}

// ErrRunLimitReached: the authorisation's runs for the current period are
// used up.
var ErrRunLimitReached = errors.New("this authorisation's run limit for the period is used up")

// ErrAuthorisationInactive: revoked or expired.
var ErrAuthorisationInactive = errors.New("this authorisation has expired or been revoked")

// ErrActiveAuthorisationExists: a machine has at most one active
// authorisation at a time, so its limit can't be multiplied.
var ErrActiveAuthorisationExists = errors.New("this machine already has an active standing authorisation; revoke it first")

// ContinuousRepository stores scan schedules, scheduled scans and
// standing authorisations. Workspace methods run under row-level
// security; the Claim methods serve the scheduler across workspaces and
// return only ids.
type ContinuousRepository interface {
	GetSchedule(ctx context.Context, workspaceID, assetID uuid.UUID) (continuous.ScanSchedule, error)
	GetScheduleByID(ctx context.Context, workspaceID, id uuid.UUID) (continuous.ScanSchedule, error)
	// PutSchedule creates or replaces the machine's schedule.
	PutSchedule(ctx context.Context, s continuous.ScanSchedule) (continuous.ScanSchedule, error)
	DeleteSchedule(ctx context.Context, workspaceID, assetID uuid.UUID) error
	// ScheduleRan moves the schedule on, records what happened and
	// releases its claim.
	ScheduleRan(ctx context.Context, workspaceID, id uuid.UUID, ranAt, next time.Time, result string) error
	ClaimDueSchedules(ctx context.Context, lease time.Duration, limit int) ([]Due, error)

	RecordScheduledScan(ctx context.Context, s ScheduledScan) error
	GetScheduledScan(ctx context.Context, workspaceID, scanRequestID uuid.UUID) (ScheduledScan, error)
	ListScheduledScans(ctx context.Context, workspaceID, assetID uuid.UUID, limit int) ([]ScheduledScan, error)
	// CheckScheduledScan records the conclusion; the scan is not claimed
	// again afterwards.
	CheckScheduledScan(ctx context.Context, s ScheduledScan) error
	ClaimFinishedScheduledScans(ctx context.Context, lease time.Duration, limit int) ([]Due, error)

	// CreateAuthorisation stores a validated authorisation, refusing with
	// ErrActiveAuthorisationExists if the machine already has an active one.
	CreateAuthorisation(ctx context.Context, a continuous.Authorisation, now time.Time) (continuous.Authorisation, error)
	GetAuthorisation(ctx context.Context, workspaceID, id uuid.UUID) (continuous.Authorisation, error)
	// ListAuthorisations lists newest first; assetID nil for every machine.
	ListAuthorisations(ctx context.Context, workspaceID uuid.UUID, assetID *uuid.UUID) ([]continuous.Authorisation, error)
	RevokeAuthorisation(ctx context.Context, workspaceID, id, by uuid.UUID, at time.Time) (continuous.Authorisation, error)
	// ReserveRun counts the runs in the current period under a lock and,
	// if one is left, records a reservation (ErrRunLimitReached,
	// ErrAuthorisationInactive otherwise).
	ReserveRun(ctx context.Context, workspaceID, authorisationID uuid.UUID, reason continuous.RunReason, controls []string, now time.Time) (continuous.StandingRun, error)
	// AttachRun records the run a reservation started, or why it didn't.
	AttachRun(ctx context.Context, workspaceID, standingRunID uuid.UUID, runID *uuid.UUID, detail string) error
	ListStandingRuns(ctx context.Context, workspaceID, authorisationID uuid.UUID, limit int) ([]continuous.StandingRun, error)
	ClaimDueValidations(ctx context.Context, limit int) ([]Due, error)
}
