package fake

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// CopilotRepo is an in-memory ports.CopilotRepository.
type CopilotRepo struct {
	mu        sync.Mutex
	threads   map[uuid.UUID]copilot.Thread
	messages  []copilot.Message
	approvals map[uuid.UUID]copilot.Approval
	seq       int64
}

func NewCopilotRepo() *CopilotRepo {
	return &CopilotRepo{threads: map[uuid.UUID]copilot.Thread{}, approvals: map[uuid.UUID]copilot.Approval{}}
}

func (r *CopilotRepo) CreateThread(ctx context.Context, t copilot.Thread) (copilot.Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.ID = uuid.New()
	t.CreatedAt = time.Now()
	t.UpdatedAt = t.CreatedAt
	r.threads[t.ID] = t
	return t, nil
}

func (r *CopilotRepo) GetThread(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.threads[id]
	if !ok || t.WorkspaceID != workspaceID {
		return copilot.Thread{}, errNotFound
	}
	return t, nil
}

func (r *CopilotRepo) ListThreads(ctx context.Context, workspaceID, userID uuid.UUID, limit int) ([]copilot.Thread, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]copilot.Thread, 0)
	for _, t := range r.threads {
		if t.WorkspaceID == workspaceID && t.UserID == userID {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UpdatedAt.After(out[j].UpdatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *CopilotRepo) TouchThread(ctx context.Context, workspaceID, id uuid.UUID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.threads[id]
	if !ok || t.WorkspaceID != workspaceID {
		return errNotFound
	}
	t.UpdatedAt = at
	r.threads[id] = t
	return nil
}

func (r *CopilotRepo) AddMessage(ctx context.Context, m copilot.Message) (copilot.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.threads[m.ThreadID]
	if !ok || t.WorkspaceID != m.WorkspaceID {
		return copilot.Message{}, errNotFound
	}
	m.ID = uuid.New()
	// A strictly increasing timestamp keeps ordering stable in tests that
	// add messages faster than the clock ticks.
	r.seq++
	m.CreatedAt = time.Now().Add(time.Duration(r.seq))
	r.messages = append(r.messages, m)
	return m, nil
}

func (r *CopilotRepo) ListMessages(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]copilot.Message, 0)
	for _, m := range r.messages {
		if m.WorkspaceID == workspaceID && m.ThreadID == threadID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (r *CopilotRepo) TokensUsedSince(ctx context.Context, workspaceID uuid.UUID, since time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, m := range r.messages {
		if m.WorkspaceID == workspaceID && !m.CreatedAt.Before(since) {
			n += m.PromptTokens + m.CompletionTokens
		}
	}
	return n, nil
}

func (r *CopilotRepo) CreateApproval(ctx context.Context, a copilot.Approval) (copilot.Approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a.ID = uuid.New()
	a.CreatedAt = time.Now()
	r.approvals[a.ID] = a
	return a, nil
}

func (r *CopilotRepo) GetApproval(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.approvals[id]
	if !ok || a.WorkspaceID != workspaceID {
		return copilot.Approval{}, errNotFound
	}
	return a, nil
}

func (r *CopilotRepo) ListApprovalsForThread(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]copilot.Approval, 0)
	for _, a := range r.approvals {
		if a.WorkspaceID == workspaceID && a.ThreadID == threadID {
			out = append(out, a)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (r *CopilotRepo) DecideApproval(ctx context.Context, workspaceID, id uuid.UUID, status copilot.ApprovalStatus, decidedBy uuid.UUID, at time.Time, note string) (copilot.Approval, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.approvals[id]
	if !ok || a.WorkspaceID != workspaceID {
		return copilot.Approval{}, errNotFound
	}
	if err := a.CanDecide(); err != nil {
		return a, err
	}
	a.Status, a.DecidedBy, a.DecidedAt, a.Note = status, &decidedBy, &at, note
	r.approvals[id] = a
	return a, nil
}

func (r *CopilotRepo) SetApprovalRun(ctx context.Context, workspaceID, id, runID uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	a, ok := r.approvals[id]
	if !ok || a.WorkspaceID != workspaceID {
		return errNotFound
	}
	a.RunID = &runID
	r.approvals[id] = a
	return nil
}

// Approvals returns every approval (test support).
func (r *CopilotRepo) Approvals() []copilot.Approval {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]copilot.Approval, 0, len(r.approvals))
	for _, a := range r.approvals {
		out = append(out, a)
	}
	return out
}

// APITokenRepo is an in-memory ports.APITokenRepository.
type APITokenRepo struct {
	mu     sync.Mutex
	tokens map[uuid.UUID]iam.APIToken
}

func NewAPITokenRepo() *APITokenRepo { return &APITokenRepo{tokens: map[uuid.UUID]iam.APIToken{}} }

func (r *APITokenRepo) CreateAPIToken(ctx context.Context, t iam.APIToken) (iam.APIToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.ID = uuid.New()
	t.CreatedAt = time.Now()
	r.tokens[t.ID] = t
	return t, nil
}

func (r *APITokenRepo) GetAPITokenByHash(ctx context.Context, tokenHash string) (iam.APIToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.tokens {
		if t.TokenHash == tokenHash {
			return t, nil
		}
	}
	return iam.APIToken{}, errNotFound
}

func (r *APITokenRepo) ListAPITokens(ctx context.Context, userID uuid.UUID) ([]iam.APIToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]iam.APIToken, 0)
	for _, t := range r.tokens {
		if t.UserID == userID {
			out = append(out, t)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

func (r *APITokenRepo) RevokeAPIToken(ctx context.Context, userID, id uuid.UUID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tokens[id]
	if !ok || t.UserID != userID {
		return errNotFound
	}
	if t.RevokedAt == nil {
		t.RevokedAt = &at
		r.tokens[id] = t
	}
	return nil
}

func (r *APITokenRepo) TouchAPIToken(ctx context.Context, id uuid.UUID, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.tokens[id]; ok {
		t.LastUsedAt = &at
		r.tokens[id] = t
	}
	return nil
}
