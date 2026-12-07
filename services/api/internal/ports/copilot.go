package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// ChatRequest is one narration request to a language model.
type ChatRequest struct {
	Messages    []copilot.ChatMessage
	MaxTokens   int
	Temperature float64
}

// ChatResult is what the model produced, with the token counts it
// reported (used for the per-workspace daily budget).
type ChatResult struct {
	Content          string
	Model            string
	PromptTokens     int
	CompletionTokens int
	// Truncated is true when the model stopped at the token limit, so the
	// answer may end mid-sentence.
	Truncated bool
}

// ErrLLMUnavailable wraps every "the model couldn't be used" failure, so
// the Copilot can fall back to the template narrator.
var ErrLLMUnavailable = errors.New("llm unavailable")

// LLM is a streaming chat model used only to narrate evidence: it is given
// no tools and its output is post-validated (docs/adr/0015).
type LLM interface {
	// Provider names the adapter ("local", "fake").
	Provider() string
	// Model is the configured model name.
	Model() string
	// Chat streams the answer, calling onToken for each piece of text as
	// it arrives; returning an error from onToken stops the stream.
	Chat(ctx context.Context, req ChatRequest, onToken func(string) error) (ChatResult, error)
	// Ping reports whether the model server is reachable and has the model.
	Ping(ctx context.Context) error
}

// CopilotRepository persists threads, messages and run approvals. Every
// method is workspace-scoped so the Postgres adapter runs under RLS.
type CopilotRepository interface {
	CreateThread(ctx context.Context, t copilot.Thread) (copilot.Thread, error)
	GetThread(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Thread, error)
	// ListThreads returns one user's threads, most recently updated first.
	ListThreads(ctx context.Context, workspaceID, userID uuid.UUID, limit int) ([]copilot.Thread, error)
	TouchThread(ctx context.Context, workspaceID, id uuid.UUID, at time.Time) error
	AddMessage(ctx context.Context, m copilot.Message) (copilot.Message, error)
	ListMessages(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Message, error)
	// TokensUsedSince sums prompt+completion tokens of the workspace's
	// messages created at or after since.
	TokensUsedSince(ctx context.Context, workspaceID uuid.UUID, since time.Time) (int, error)

	CreateApproval(ctx context.Context, a copilot.Approval) (copilot.Approval, error)
	GetApproval(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Approval, error)
	ListApprovalsForThread(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Approval, error)
	// DecideApproval moves a pending approval to approved/denied; it
	// returns copilot.ErrNotPending if it was already decided (the update
	// is conditional, so two approvers can't both act on one request).
	DecideApproval(ctx context.Context, workspaceID, id uuid.UUID, status copilot.ApprovalStatus, decidedBy uuid.UUID, at time.Time, note string) (copilot.Approval, error)
	SetApprovalRun(ctx context.Context, workspaceID, id, runID uuid.UUID) error
}

// APITokenRepository persists hashed API tokens. Lookup by hash precedes
// knowing the workspace (like sessions), so it isn't workspace-scoped.
type APITokenRepository interface {
	CreateAPIToken(ctx context.Context, t iam.APIToken) (iam.APIToken, error)
	GetAPITokenByHash(ctx context.Context, tokenHash string) (iam.APIToken, error)
	ListAPITokens(ctx context.Context, userID uuid.UUID) ([]iam.APIToken, error)
	RevokeAPIToken(ctx context.Context, userID, id uuid.UUID, at time.Time) error
	TouchAPIToken(ctx context.Context, id uuid.UUID, at time.Time) error
}
