package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ScanQueue is an in-memory ports.ScanQueue.
type ScanQueue struct {
	mu     sync.Mutex
	reqs   map[uuid.UUID]*ports.ScanRequest
	owners map[uuid.UUID]string
	seen   time.Time
}

func NewScanQueue() *ScanQueue {
	return &ScanQueue{reqs: map[uuid.UUID]*ports.ScanRequest{}, owners: map[uuid.UUID]string{}}
}

var _ ports.ScanQueue = (*ScanQueue)(nil)

func (q *ScanQueue) Request(_ context.Context, workspaceID, assetID, userID uuid.UUID) (ports.ScanRequest, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, r := range q.reqs {
		if r.AssetID == assetID && r.Open() {
			return *r, nil
		}
	}
	r := &ports.ScanRequest{ID: uuid.New(), WorkspaceID: workspaceID, AssetID: assetID, RequestedBy: userID, Status: ports.ScanQueued, CreatedAt: time.Now()}
	q.reqs[r.ID] = r
	return *r, nil
}

func (q *ScanQueue) Get(_ context.Context, workspaceID, id uuid.UUID) (ports.ScanRequest, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.reqs[id]
	if !ok || r.WorkspaceID != workspaceID {
		return ports.ScanRequest{}, ports.ErrNotFound
	}
	return *r, nil
}

func (q *ScanQueue) List(_ context.Context, workspaceID uuid.UUID, assetID *uuid.UUID, since time.Time, limit int) ([]ports.ScanRequest, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := []ports.ScanRequest{}
	for _, r := range q.reqs {
		if r.WorkspaceID != workspaceID || (assetID != nil && r.AssetID != *assetID) {
			continue
		}
		at := r.CreatedAt
		if r.FinishedAt != nil {
			at = *r.FinishedAt
		}
		if r.Open() || !at.Before(since) {
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (q *ScanQueue) Claim(_ context.Context, owner string, _ time.Duration) (*ports.ScanClaim, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.seen = time.Now()
	var oldest *ports.ScanRequest
	for _, r := range q.reqs {
		if r.Status == ports.ScanQueued && (oldest == nil || r.CreatedAt.Before(oldest.CreatedAt)) {
			oldest = r
		}
	}
	if oldest == nil {
		return nil, nil
	}
	now := time.Now()
	oldest.Status, oldest.StartedAt = ports.ScanRunning, &now
	q.owners[oldest.ID] = owner
	return &ports.ScanClaim{ID: oldest.ID, WorkspaceID: oldest.WorkspaceID, AssetID: oldest.AssetID, RequestedBy: oldest.RequestedBy}, nil
}

func (q *ScanQueue) Claimed(_ context.Context, id uuid.UUID, owner string) (*ports.ScanClaim, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.reqs[id]
	if !ok || r.Status != ports.ScanRunning || q.owners[id] != owner {
		return nil, nil
	}
	return &ports.ScanClaim{ID: r.ID, WorkspaceID: r.WorkspaceID, AssetID: r.AssetID, RequestedBy: r.RequestedBy}, nil
}

func (q *ScanQueue) Finish(_ context.Context, id uuid.UUID, owner string, res ports.ScanResult) (bool, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	r, ok := q.reqs[id]
	if !ok || r.Status != ports.ScanRunning || q.owners[id] != owner {
		return false, nil
	}
	now := time.Now()
	r.Status, r.FinishedAt, r.Detail = ports.ScanSucceeded, &now, res.Error
	if res.Error != "" {
		r.Status = ports.ScanFailed
	}
	r.SnapshotID, r.AssessmentID, r.Score = res.SnapshotID, res.AssessmentID, res.Score
	delete(q.owners, id)
	return true, nil
}

func (q *ScanQueue) HelperSeen(context.Context) (time.Time, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.seen, nil
}
