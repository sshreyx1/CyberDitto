package fake

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// JobQueue is an in-memory ports.JobQueue with the same lease rules as
// the Postgres one, for tests.
type JobQueue struct {
	mu   sync.Mutex
	jobs []*memJob
	Now  func() time.Time
}

type memJob struct {
	job        ports.Job
	state      string
	owner      string
	leaseUntil time.Time
	cancel     bool
	LastError  string
}

var _ ports.JobQueue = (*JobQueue)(nil)

func (q *JobQueue) now() time.Time {
	if q.Now != nil {
		return q.Now()
	}
	return time.Now()
}

func (q *JobQueue) Enqueue(_ context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID, actorID *uuid.UUID) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = append(q.jobs, &memJob{
		job:   ports.Job{ID: uuid.New(), WorkspaceID: workspaceID, Kind: kind, SubjectID: subjectID, ActorID: actorID},
		state: "queued",
	})
	return nil
}

func (q *JobQueue) Claim(_ context.Context, owner string, lease time.Duration) (*ports.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	now := q.now()
	for _, j := range q.jobs {
		if j.state == "queued" || (j.state == "running" && j.leaseUntil.Before(now)) {
			j.state, j.owner, j.leaseUntil = "running", owner, now.Add(lease)
			j.job.Attempts++
			c := j.job
			return &c, nil
		}
	}
	return nil, nil
}

func (q *JobQueue) Renew(_ context.Context, id uuid.UUID, owner string, lease time.Duration) (string, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.job.ID == id && j.owner == owner && j.state == "running" {
			j.leaseUntil = q.now().Add(lease)
			if j.cancel {
				return ports.LeaseCancel, nil
			}
			return ports.LeaseOK, nil
		}
	}
	return ports.LeaseLost, nil
}

func (q *JobQueue) Finish(_ context.Context, id uuid.UUID, owner string, errMsg string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.job.ID == id && j.owner == owner {
			j.state, j.owner, j.LastError = "done", "", errMsg
			if errMsg != "" {
				j.state = "failed"
			}
		}
	}
	return nil
}

func (q *JobQueue) RequestCancel(_ context.Context, workspaceID uuid.UUID, kind string, subjectID uuid.UUID) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.job.WorkspaceID == workspaceID && j.job.Kind == kind && j.job.SubjectID == subjectID {
			j.cancel = true
			return j.state == "running" && j.leaseUntil.After(q.now()), nil
		}
	}
	return false, nil
}

// States returns each job's state, in enqueue order.
func (q *JobQueue) States() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]string, len(q.jobs))
	for i, j := range q.jobs {
		out[i] = j.state
	}
	return out
}

// Expire makes every running lease run out, as if its worker died.
func (q *JobQueue) Expire() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.state == "running" {
			j.leaseUntil = q.now().Add(-time.Second)
		}
	}
}
