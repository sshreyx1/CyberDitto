package ports

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// Job kinds: the long-running work that must outlive the request that
// started it and the process that first picked it up (docs/adr/0019).
const (
	JobTwinBuild    = "twin.build"
	JobEmulationRun = "emulation.run"
)

// Job is one claimed unit of background work. Attempts counts claims: a
// job claimed more than once was held by a worker that died.
type Job struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Kind        string
	SubjectID   uuid.UUID
	ActorID     *uuid.UUID
	Attempts    int
}

// Recovered reports whether a previous worker held this job and stopped.
func (j Job) Recovered() bool { return j.Attempts > 1 }

// Lease renewal results.
const (
	LeaseOK     = "ok"
	LeaseCancel = "cancel" // someone asked for the job to stop
	LeaseLost   = "lost"   // another worker owns it now, or it finished
)

// JobQueue is the durable queue behind twin builds and attack runs.
type JobQueue interface {
	Enqueue(ctx context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID, actorID *uuid.UUID) error
	// Claim takes the oldest queued job, or one whose lease ran out, and
	// returns nil when there is none.
	Claim(ctx context.Context, owner string, lease time.Duration) (*Job, error)
	Renew(ctx context.Context, id uuid.UUID, owner string, lease time.Duration) (string, error)
	Finish(ctx context.Context, id uuid.UUID, owner string, errMsg string) error
	// RequestCancel flags a job to stop and reports whether a live worker
	// holds it (so the caller knows whether to wait or to clean up itself).
	RequestCancel(ctx context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID) (live bool, err error)
}
