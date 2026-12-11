package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// AttackCatalog is the pinned, verified set of executable tests and the
// curated scenarios built from them (docs/adr/0006).
type AttackCatalog interface {
	Source() string
	Repository() string
	Commit() string
	CommitDate() string
	License() string
	Verified() (bool, string)
	Tests() []emulation.Test
	Test(guid string) (emulation.Test, bool)
	Scenarios() []emulation.Scenario
	Scenario(id string) (emulation.Scenario, bool)
	// Campaigns are ordered kill-chains built from the curated tests
	// (docs/adr/0027); a campaign runs as a kind of run.
	Campaigns() []emulation.Campaign
	Campaign(id string) (emulation.Campaign, bool)
}

// ErrTwinBusy: Create refused a running run because another run on the
// same twin is still running. One twin runs one run at a time: a second
// run's tests (and its closing revert) would corrupt the first's outcomes.
var ErrTwinBusy = errors.New("another run is already using this twin")

// RunRepository persists emulation runs and their per-test executions.
type RunRepository interface {
	// Create records a run. A running run for a twin that already has one
	// running fails with ErrTwinBusy, atomically.
	Create(ctx context.Context, r emulation.Run) (emulation.Run, error)
	AddExecution(ctx context.Context, workspaceID, runID uuid.UUID, e emulation.Execution) error
	Finish(ctx context.Context, workspaceID, runID uuid.UUID, status emulation.RunStatus, detail string, at time.Time) error
	// SetPreflight replaces a run's preflight checks once the deferred
	// isolation check is settled.
	SetPreflight(ctx context.Context, workspaceID, runID uuid.UUID, checks []emulation.Check) error
	// SetVerification records (or updates) a run's fix verification.
	SetVerification(ctx context.Context, workspaceID, runID uuid.UUID, v emulation.Verification) error
	Get(ctx context.Context, workspaceID, id uuid.UUID) (emulation.Run, error)
	// List returns runs with their executions, newest first.
	List(ctx context.Context, workspaceID uuid.UUID, limit int) ([]emulation.Run, error)
}
