package ports

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// StepFunc is supplied by the app layer to a LabProvider's Build call so the
// provider can drive a twin through its build steps without owning
// persistence, the state-machine rules, or event delivery itself
// (docs/MASTER_PLAN.md §5.1: adapters are swappable; business rules live in
// domain/app, never in an adapter). Returning a non-nil error stops the
// build early.
type StepFunc func(ctx context.Context, state twin.State, message string) error

// BuildSpec is what a provider needs to build one twin: which twin, the
// source machine's snapshot to make it match, and where to record the
// measured fidelity (a provider that can't measure never calls it).
type BuildSpec struct {
	TwinID         uuid.UUID
	Snapshot       asset.Document
	ReportFidelity func(ctx context.Context, score *float64, report json.RawMessage) error
}

// LabProvider builds, starts, stops, and destroys twin VMs. The fake
// adapter (internal/adapters/fake) simulates this with timers for CI, unit
// tests, and demo mode; real adapters (Hyper-V, libvirt, Proxmox) are
// Phase 2 (docs/MASTER_PLAN.md §5.4, §5.9, §10).
type LabProvider interface {
	// Build drives twinID from Requested toward Ready, calling step once
	// per intermediate state in order. It returns once the build reaches a
	// terminal outcome for this attempt (step returns an error, e.g.
	// because the twin was deleted mid-build) or ctx is cancelled; it never
	// itself decides that the twin has failed — the caller does, based on
	// the state it was left in.
	Build(ctx context.Context, spec BuildSpec, step StepFunc)
	Start(ctx context.Context, twinID uuid.UUID) error
	Stop(ctx context.Context, twinID uuid.UUID) error
	Destroy(ctx context.Context, twinID uuid.UUID) error

	// VerifyIsolation checks, right now, that nothing in the twin can reach
	// outside the lab network (§6.4 invariant 2). Called before every run.
	VerifyIsolation(ctx context.Context, twinID uuid.UUID) (emulation.IsolationReport, error)
	// Execute runs one catalog test inside the twin and reports what
	// happened. The parameter is a twin ID: there is deliberately no way to
	// hand a provider an asset, a host, or a command string (§6.4
	// invariants 1 and 6). A provider that cannot really execute must
	// return OutcomeNotExecuted, never a guessed outcome (docs/adr/0014).
	Execute(ctx context.Context, twinID uuid.UUID, test emulation.Test) emulation.Execution
	// Revert restores the twin to its clean snapshot — after every run,
	// and as the kill switch (§6.4 invariant 5).
	Revert(ctx context.Context, twinID uuid.UUID) error

	// Collect takes a fresh snapshot inside the twin (the same collector
	// as on the source machine), so a fix is judged on what the twin
	// actually reports, never on what was meant to change.
	Collect(ctx context.Context, twinID uuid.UUID) (asset.Document, error)
	// ApplyFixes applies reviewed fix settings to the running twin (it is
	// reverted to its clean snapshot afterwards like every run). It
	// returns how many Windows refused and a sample of why. A provider
	// that can't change a twin returns ErrLabUnsupported.
	ApplyFixes(ctx context.Context, twinID uuid.UUID, settings []protocol.Setting) (failed int, errs []string, err error)
}

// ErrLabUnsupported is returned by providers that can't do an operation
// for real (the fake provider), so callers report it instead of faking it.
var ErrLabUnsupported = errors.New("the lab provider cannot do this for real")

// TwinRepository persists twin records and their append-only event log.
// Every method takes the workspace explicitly so the Postgres adapter can
// run it under RLS rather than trusting the caller (docs/MASTER_PLAN.md
// §6.2).
type TwinRepository interface {
	Create(ctx context.Context, workspaceID, snapshotID uuid.UUID, provider string) (twin.Twin, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (twin.Twin, error)
	List(ctx context.Context, workspaceID uuid.UUID) ([]twin.Twin, error)
	UpdateState(ctx context.Context, workspaceID, id uuid.UUID, state twin.State) (twin.Twin, error)
	// AppendEvent assigns e.Sequence (next for e.TwinID) atomically.
	AppendEvent(ctx context.Context, workspaceID uuid.UUID, e twin.Event) (twin.Event, error)
	ListEvents(ctx context.Context, workspaceID, twinID uuid.UUID, afterSequence int) ([]twin.Event, error)
	// UpdateFidelity records a measured fidelity score and its report.
	UpdateFidelity(ctx context.Context, workspaceID, id uuid.UUID, score *float64, report json.RawMessage) (twin.Twin, error)
	Rename(ctx context.Context, workspaceID, id uuid.UUID, name string) (twin.Twin, error)
}
