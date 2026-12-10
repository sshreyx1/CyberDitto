package fake

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ContinuousRepo is an in-memory ports.ContinuousRepository. Scans holds
// the scan queue it reads finished statuses from (nil: every scheduled
// scan counts as finished).
type ContinuousRepo struct {
	Scans *ScanQueue
	Now   func() time.Time

	mu        sync.Mutex
	schedules map[uuid.UUID]*continuous.ScanSchedule
	claimed   map[uuid.UUID]time.Time
	scans     map[uuid.UUID]*ports.ScheduledScan
	auths     map[uuid.UUID]*continuous.Authorisation
	runs      []continuous.StandingRun
}

func NewContinuousRepo(scans *ScanQueue) *ContinuousRepo {
	return &ContinuousRepo{
		Scans:     scans,
		schedules: map[uuid.UUID]*continuous.ScanSchedule{},
		claimed:   map[uuid.UUID]time.Time{},
		scans:     map[uuid.UUID]*ports.ScheduledScan{},
		auths:     map[uuid.UUID]*continuous.Authorisation{},
	}
}

var _ ports.ContinuousRepository = (*ContinuousRepo)(nil)

func (r *ContinuousRepo) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *ContinuousRepo) GetSchedule(_ context.Context, workspaceID, assetID uuid.UUID) (continuous.ScanSchedule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.schedules {
		if s.WorkspaceID == workspaceID && s.AssetID == assetID {
			return *s, nil
		}
	}
	return continuous.ScanSchedule{}, ports.ErrNotFound
}

func (r *ContinuousRepo) GetScheduleByID(_ context.Context, workspaceID, id uuid.UUID) (continuous.ScanSchedule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.schedules[id]
	if !ok || s.WorkspaceID != workspaceID {
		return continuous.ScanSchedule{}, ports.ErrNotFound
	}
	return *s, nil
}

func (r *ContinuousRepo) PutSchedule(_ context.Context, s continuous.ScanSchedule) (continuous.ScanSchedule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	for _, cur := range r.schedules {
		if cur.WorkspaceID == s.WorkspaceID && cur.AssetID == s.AssetID {
			s.ID, s.CreatedBy, s.CreatedAt, s.LastRunAt = cur.ID, cur.CreatedBy, cur.CreatedAt, cur.LastRunAt
			s.UpdatedAt = now
			*cur = s
			delete(r.claimed, cur.ID)
			return s, nil
		}
	}
	s.ID, s.CreatedAt, s.UpdatedAt = uuid.New(), now, now
	r.schedules[s.ID] = &s
	return s, nil
}

func (r *ContinuousRepo) DeleteSchedule(_ context.Context, workspaceID, assetID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, s := range r.schedules {
		if s.WorkspaceID == workspaceID && s.AssetID == assetID {
			delete(r.schedules, id)
			return nil
		}
	}
	return ports.ErrNotFound
}

func (r *ContinuousRepo) ScheduleRan(_ context.Context, workspaceID, id uuid.UUID, ranAt, next time.Time, result string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.schedules[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ports.ErrNotFound
	}
	s.LastRunAt, s.NextRunAt, s.LastResult = &ranAt, next, result
	delete(r.claimed, id)
	return nil
}

func (r *ContinuousRepo) ClaimDueSchedules(_ context.Context, lease time.Duration, limit int) ([]ports.Due, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var out []ports.Due
	for id, s := range r.schedules {
		if len(out) >= limit {
			break
		}
		if !s.Enabled || s.NextRunAt.After(now) || r.claimed[id].After(now) {
			continue
		}
		r.claimed[id] = now.Add(lease)
		out = append(out, ports.Due{ID: id, WorkspaceID: s.WorkspaceID})
	}
	return out, nil
}

func (r *ContinuousRepo) RecordScheduledScan(_ context.Context, s ports.ScheduledScan) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.scans[s.ScanRequestID]; ok {
		return nil
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = r.now()
	}
	r.scans[s.ScanRequestID] = &s
	return nil
}

func (r *ContinuousRepo) GetScheduledScan(_ context.Context, workspaceID, id uuid.UUID) (ports.ScheduledScan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s, ok := r.scans[id]
	if !ok || s.WorkspaceID != workspaceID {
		return ports.ScheduledScan{}, ports.ErrNotFound
	}
	return *s, nil
}

func (r *ContinuousRepo) ListScheduledScans(_ context.Context, workspaceID, assetID uuid.UUID, limit int) ([]ports.ScheduledScan, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ports.ScheduledScan
	for _, s := range r.scans {
		if s.WorkspaceID == workspaceID && s.AssetID == assetID {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *ContinuousRepo) CheckScheduledScan(_ context.Context, s ports.ScheduledScan) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.scans[s.ScanRequestID]
	if !ok || cur.WorkspaceID != s.WorkspaceID {
		return ports.ErrNotFound
	}
	at := r.now()
	cur.CheckedAt, cur.Outcome, cur.Detail, cur.UndoneControls, cur.RunID = &at, s.Outcome, s.Detail, s.UndoneControls, s.RunID
	delete(r.claimed, s.ScanRequestID)
	return nil
}

func (r *ContinuousRepo) ClaimFinishedScheduledScans(ctx context.Context, lease time.Duration, limit int) ([]ports.Due, error) {
	r.mu.Lock()
	var cands []ports.ScheduledScan
	now := r.now()
	for id, s := range r.scans {
		if s.CheckedAt == nil && !r.claimed[id].After(now) {
			cands = append(cands, *s)
		}
	}
	r.mu.Unlock()
	var out []ports.Due
	for _, s := range cands {
		if len(out) >= limit {
			break
		}
		if r.Scans != nil {
			req, err := r.Scans.Get(ctx, s.WorkspaceID, s.ScanRequestID)
			if err != nil || req.Open() {
				continue
			}
		}
		r.mu.Lock()
		r.claimed[s.ScanRequestID] = now.Add(lease)
		r.mu.Unlock()
		out = append(out, ports.Due{ID: s.ScanRequestID, WorkspaceID: s.WorkspaceID})
	}
	return out, nil
}

func (r *ContinuousRepo) CreateAuthorisation(_ context.Context, a continuous.Authorisation, now time.Time) (continuous.Authorisation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, cur := range r.auths {
		if cur.WorkspaceID == a.WorkspaceID && cur.AssetID == a.AssetID && cur.Active(now) {
			return continuous.Authorisation{}, ports.ErrActiveAuthorisationExists
		}
	}
	a.ID, a.CreatedAt = uuid.New(), now
	a.ControlIDs, a.TestGUIDs = slices.Clone(a.ControlIDs), slices.Clone(a.TestGUIDs)
	r.auths[a.ID] = &a
	return a, nil
}

func (r *ContinuousRepo) GetAuthorisation(_ context.Context, workspaceID, id uuid.UUID) (continuous.Authorisation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.auths[id]
	if !ok || a.WorkspaceID != workspaceID {
		return continuous.Authorisation{}, ports.ErrNotFound
	}
	return *a, nil
}

func (r *ContinuousRepo) ListAuthorisations(_ context.Context, workspaceID uuid.UUID, assetID *uuid.UUID) ([]continuous.Authorisation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []continuous.Authorisation{}
	for _, a := range r.auths {
		if a.WorkspaceID == workspaceID && (assetID == nil || a.AssetID == *assetID) {
			out = append(out, *a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *ContinuousRepo) RevokeAuthorisation(_ context.Context, workspaceID, id, by uuid.UUID, at time.Time) (continuous.Authorisation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.auths[id]
	if !ok || a.WorkspaceID != workspaceID {
		return continuous.Authorisation{}, ports.ErrNotFound
	}
	if a.RevokedAt == nil {
		a.RevokedAt, a.RevokedBy = &at, &by
	}
	return *a, nil
}

func (r *ContinuousRepo) ReserveRun(_ context.Context, workspaceID, authID uuid.UUID, reason continuous.RunReason, controls []string, now time.Time) (continuous.StandingRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.auths[authID]
	if !ok || a.WorkspaceID != workspaceID {
		return continuous.StandingRun{}, ports.ErrNotFound
	}
	if !a.Active(now) {
		return continuous.StandingRun{}, ports.ErrAuthorisationInactive
	}
	since := now.Add(-a.Period.Duration())
	n := 0
	for _, sr := range r.runs {
		if sr.AuthorisationID == authID && sr.CreatedAt.After(since) {
			n++
		}
	}
	if n >= a.MaxRuns {
		return continuous.StandingRun{}, ports.ErrRunLimitReached
	}
	sr := continuous.StandingRun{ID: uuid.New(), WorkspaceID: workspaceID, AuthorisationID: authID, Reason: reason, ControlIDs: slices.Clone(controls), CreatedAt: now}
	r.runs = append(r.runs, sr)
	return sr, nil
}

func (r *ContinuousRepo) AttachRun(_ context.Context, workspaceID, id uuid.UUID, runID *uuid.UUID, detail string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.runs {
		if r.runs[i].ID == id && r.runs[i].WorkspaceID == workspaceID {
			r.runs[i].RunID, r.runs[i].Detail = runID, detail
			return nil
		}
	}
	return ports.ErrNotFound
}

func (r *ContinuousRepo) ListStandingRuns(_ context.Context, workspaceID, authID uuid.UUID, limit int) ([]continuous.StandingRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []continuous.StandingRun{}
	for i := len(r.runs) - 1; i >= 0 && len(out) < limit; i-- {
		if r.runs[i].WorkspaceID == workspaceID && r.runs[i].AuthorisationID == authID {
			out = append(out, r.runs[i])
		}
	}
	return out, nil
}

func (r *ContinuousRepo) ClaimDueValidations(_ context.Context, limit int) ([]ports.Due, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	var out []ports.Due
	for _, a := range r.auths {
		if len(out) >= limit {
			break
		}
		if !a.Active(now) || a.ValidateEvery == nil || a.NextValidationAt == nil || a.NextValidationAt.After(now) {
			continue
		}
		next := now.Add(a.ValidateEvery.Duration())
		a.NextValidationAt = &next
		out = append(out, ports.Due{ID: a.ID, WorkspaceID: a.WorkspaceID})
	}
	return out, nil
}
