package fake

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// BaselineRepo is an in-memory ports.BaselineRepository.
type BaselineRepo struct {
	mu          sync.Mutex
	baselines   map[uuid.UUID]baseline.Baseline
	validations map[uuid.UUID]ports.BaselineValidation
}

func NewBaselineRepo() *BaselineRepo {
	return &BaselineRepo{baselines: map[uuid.UUID]baseline.Baseline{}, validations: map[uuid.UUID]ports.BaselineValidation{}}
}

var _ ports.BaselineRepository = (*BaselineRepo)(nil)

// clone deep-copies through JSON so callers can't alias stored slices.
func clone[T any](v T) T {
	raw, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(raw, &out)
	return out
}

func (r *BaselineRepo) Create(_ context.Context, b baseline.Baseline) (baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b.ID = uuid.New()
	b.CreatedAt = time.Now()
	r.baselines[b.ID] = b
	return b, nil
}

func (r *BaselineRepo) Get(_ context.Context, workspaceID, id uuid.UUID) (baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.baselines[id]
	if !ok || b.WorkspaceID != workspaceID {
		return baseline.Baseline{}, errNotFound
	}
	b.Plan = clone(b.Plan)
	return b, nil
}

func (r *BaselineRepo) List(_ context.Context, workspaceID uuid.UUID, limit int) ([]baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []baseline.Baseline{}
	for _, b := range r.baselines {
		if b.WorkspaceID == workspaceID {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *BaselineRepo) Approve(_ context.Context, workspaceID, id, approverID uuid.UUID, sha string, at time.Time) (baseline.Baseline, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.baselines[id]
	if !ok || b.WorkspaceID != workspaceID {
		return baseline.Baseline{}, errNotFound
	}
	if b.Status != baseline.StatusPendingApproval {
		return baseline.Baseline{}, ports.ErrBaselineNotPending
	}
	if b.SHA256 != sha {
		return baseline.Baseline{}, ports.ErrBaselineChanged
	}
	b.Status, b.ApprovedBy, b.ApprovedAt = baseline.StatusApproved, &approverID, &at
	r.baselines[id] = b
	return b, nil
}

func (r *BaselineRepo) CreateValidation(_ context.Context, v ports.BaselineValidation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.baselines[v.BaselineID]
	if !ok || b.WorkspaceID != v.WorkspaceID {
		return errNotFound
	}
	v.CreatedAt = time.Now()
	r.validations[v.RunID] = v
	return nil
}

func (r *BaselineRepo) SetValidationReport(_ context.Context, workspaceID, runID uuid.UUID, rep baseline.Report) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.validations[runID]
	if !ok || v.WorkspaceID != workspaceID {
		return errNotFound
	}
	v.Report = clone(rep)
	r.validations[runID] = v
	return nil
}

func (r *BaselineRepo) GetValidation(_ context.Context, workspaceID, runID uuid.UUID) (ports.BaselineValidation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.validations[runID]
	if !ok || v.WorkspaceID != workspaceID {
		return ports.BaselineValidation{}, errNotFound
	}
	v.Report = clone(v.Report)
	return v, nil
}

func (r *BaselineRepo) ListValidations(_ context.Context, workspaceID uuid.UUID, limit int) ([]ports.BaselineValidation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []ports.BaselineValidation{}
	for _, v := range r.validations {
		if v.WorkspaceID == workspaceID {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
