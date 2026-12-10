package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
)

var (
	// ErrBaselineNotPending: Approve on a baseline that is not waiting
	// for approval (already approved, or built from templates).
	ErrBaselineNotPending = errors.New("the baseline is not waiting for approval")
	// ErrBaselineChanged: the approval named a different file (SHA-256)
	// than the one stored.
	ErrBaselineChanged = errors.New("the approval does not match the stored baseline")
)

// BaselineValidation links a run to the baseline it tried on a twin, with
// the run's before/after report (docs/adr/0028).
type BaselineValidation struct {
	RunID       uuid.UUID
	WorkspaceID uuid.UUID
	BaselineID  uuid.UUID
	Report      baseline.Report
	CreatedAt   time.Time
}

// BaselineRepository stores proposed baselines and their validations.
type BaselineRepository interface {
	Create(ctx context.Context, b baseline.Baseline) (baseline.Baseline, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (baseline.Baseline, error)
	List(ctx context.Context, workspaceID uuid.UUID, limit int) ([]baseline.Baseline, error)
	// Approve records approverID's approval of a pending upload, only if
	// sha256 is still the stored file's digest.
	Approve(ctx context.Context, workspaceID, id, approverID uuid.UUID, sha256 string, at time.Time) (baseline.Baseline, error)

	CreateValidation(ctx context.Context, v BaselineValidation) error
	SetValidationReport(ctx context.Context, workspaceID, runID uuid.UUID, r baseline.Report) error
	GetValidation(ctx context.Context, workspaceID, runID uuid.UUID) (BaselineValidation, error)
	ListValidations(ctx context.Context, workspaceID uuid.UUID, limit int) ([]BaselineValidation, error)
}
