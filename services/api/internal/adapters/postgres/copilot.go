package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	pgdb "github.com/sshreyx1/cyberditto/services/api/internal/adapters/postgres/gen"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// CopilotRepo is the Postgres ports.CopilotRepository (RLS-scoped).
type CopilotRepo struct {
	pool *pgxpool.Pool
}

func NewCopilotRepo(pool *pgxpool.Pool) *CopilotRepo { return &CopilotRepo{pool: pool} }

func pgUUID(id *uuid.UUID) pgtype.UUID {
	if id == nil || *id == uuid.Nil {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: *id, Valid: true}
}

func uuidPtr(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	id := uuid.UUID(u.Bytes)
	return &id
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func threadFromRow(r pgdb.CopilotThread) copilot.Thread {
	return copilot.Thread{ID: r.ID, WorkspaceID: r.WorkspaceID, UserID: r.UserID, Title: r.Title,
		CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time}
}

func (r *CopilotRepo) CreateThread(ctx context.Context, t copilot.Thread) (copilot.Thread, error) {
	var row pgdb.CopilotThread
	err := withWorkspaceContext(ctx, r.pool, t.WorkspaceID, &t.UserID, func(q *pgdb.Queries) error {
		var err error
		row, err = q.InsertCopilotThread(ctx, pgdb.InsertCopilotThreadParams{WorkspaceID: t.WorkspaceID, UserID: t.UserID, Title: t.Title})
		return err
	})
	if err != nil {
		return copilot.Thread{}, err
	}
	return threadFromRow(row), nil
}

func (r *CopilotRepo) GetThread(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Thread, error) {
	var row pgdb.CopilotThread
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.GetCopilotThread(ctx, pgdb.GetCopilotThreadParams{ID: id, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return copilot.Thread{}, notFound(err)
	}
	return threadFromRow(row), nil
}

func (r *CopilotRepo) ListThreads(ctx context.Context, workspaceID, userID uuid.UUID, limit int) ([]copilot.Thread, error) {
	var rows []pgdb.CopilotThread
	err := withWorkspaceContext(ctx, r.pool, workspaceID, &userID, func(q *pgdb.Queries) error {
		var err error
		rows, err = q.ListCopilotThreads(ctx, pgdb.ListCopilotThreadsParams{WorkspaceID: workspaceID, UserID: userID, Limit: int32(limit)})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]copilot.Thread, 0, len(rows))
	for _, row := range rows {
		out = append(out, threadFromRow(row))
	}
	return out, nil
}

func (r *CopilotRepo) TouchThread(ctx context.Context, workspaceID, id uuid.UUID, at time.Time) error {
	return withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		n, err := q.TouchCopilotThread(ctx, pgdb.TouchCopilotThreadParams{ID: id, WorkspaceID: workspaceID, UpdatedAt: ts(at)})
		if err != nil {
			return err
		}
		if n == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

func (r *CopilotRepo) AddMessage(ctx context.Context, m copilot.Message) (copilot.Message, error) {
	evidence, err := json.Marshal(nonNil(m.Evidence))
	if err != nil {
		return copilot.Message{}, fmt.Errorf("copilot: encode evidence: %w", err)
	}
	trace, err := json.Marshal(nonNil(m.ToolTrace))
	if err != nil {
		return copilot.Message{}, fmt.Errorf("copilot: encode tool trace: %w", err)
	}
	meta, err := json.Marshal(m.Meta)
	if err != nil {
		return copilot.Message{}, fmt.Errorf("copilot: encode meta: %w", err)
	}
	var row pgdb.CopilotMessage
	err = withWorkspaceContext(ctx, r.pool, m.WorkspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.InsertCopilotMessage(ctx, pgdb.InsertCopilotMessageParams{
			WorkspaceID: m.WorkspaceID, ThreadID: m.ThreadID, Role: string(m.Role), Content: m.Content,
			Intent: m.Intent, Confidence: m.Confidence, Evidence: evidence, ToolTrace: trace, Meta: meta,
			Model: m.Model, PromptTokens: int32(m.PromptTokens), CompletionTokens: int32(m.CompletionTokens),
		})
		return err
	})
	if err != nil {
		return copilot.Message{}, err
	}
	return messageFromRow(row)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func messageFromRow(r pgdb.CopilotMessage) (copilot.Message, error) {
	m := copilot.Message{
		ID: r.ID, WorkspaceID: r.WorkspaceID, ThreadID: r.ThreadID, Role: copilot.Role(r.Role), Content: r.Content,
		Intent: r.Intent, Confidence: r.Confidence, Model: r.Model,
		PromptTokens: int(r.PromptTokens), CompletionTokens: int(r.CompletionTokens), CreatedAt: r.CreatedAt.Time,
	}
	if err := json.Unmarshal(r.Evidence, &m.Evidence); err != nil {
		return m, fmt.Errorf("copilot: decode evidence: %w", err)
	}
	if err := json.Unmarshal(r.ToolTrace, &m.ToolTrace); err != nil {
		return m, fmt.Errorf("copilot: decode tool trace: %w", err)
	}
	if err := json.Unmarshal(r.Meta, &m.Meta); err != nil {
		return m, fmt.Errorf("copilot: decode meta: %w", err)
	}
	return m, nil
}

func (r *CopilotRepo) ListMessages(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Message, error) {
	var rows []pgdb.CopilotMessage
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		rows, err = q.ListCopilotMessages(ctx, pgdb.ListCopilotMessagesParams{ThreadID: threadID, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]copilot.Message, 0, len(rows))
	for _, row := range rows {
		m, err := messageFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (r *CopilotRepo) TokensUsedSince(ctx context.Context, workspaceID uuid.UUID, since time.Time) (int, error) {
	var n int64
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		n, err = q.SumCopilotTokensSince(ctx, pgdb.SumCopilotTokensSinceParams{WorkspaceID: workspaceID, CreatedAt: ts(since)})
		return err
	})
	return int(n), err
}

func approvalFromRow(r pgdb.CopilotApproval) (copilot.Approval, error) {
	a := copilot.Approval{
		ID: r.ID, WorkspaceID: r.WorkspaceID, ThreadID: r.ThreadID, MessageID: r.MessageID,
		Status: copilot.ApprovalStatus(r.Status), DecidedBy: uuidPtr(r.DecidedBy), DecidedAt: timePtr(r.DecidedAt),
		RunID: uuidPtr(r.RunID), Note: r.DecisionNote, CreatedAt: r.CreatedAt.Time,
	}
	if p := uuidPtr(r.RequestedBy); p != nil {
		a.RequestedBy = *p
	}
	if err := json.Unmarshal(r.Proposal, &a.Proposal); err != nil {
		return a, fmt.Errorf("copilot: decode proposal: %w", err)
	}
	return a, nil
}

func (r *CopilotRepo) CreateApproval(ctx context.Context, a copilot.Approval) (copilot.Approval, error) {
	proposal, err := json.Marshal(a.Proposal)
	if err != nil {
		return copilot.Approval{}, err
	}
	var row pgdb.CopilotApproval
	err = withWorkspaceContext(ctx, r.pool, a.WorkspaceID, &a.RequestedBy, func(q *pgdb.Queries) error {
		var err error
		row, err = q.InsertCopilotApproval(ctx, pgdb.InsertCopilotApprovalParams{
			WorkspaceID: a.WorkspaceID, ThreadID: a.ThreadID, MessageID: a.MessageID,
			RequestedBy: pgUUID(&a.RequestedBy), Status: string(a.Status), Proposal: proposal,
		})
		return err
	})
	if err != nil {
		return copilot.Approval{}, err
	}
	return approvalFromRow(row)
}

func (r *CopilotRepo) GetApproval(ctx context.Context, workspaceID, id uuid.UUID) (copilot.Approval, error) {
	var row pgdb.CopilotApproval
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		row, err = q.GetCopilotApproval(ctx, pgdb.GetCopilotApprovalParams{ID: id, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return copilot.Approval{}, notFound(err)
	}
	return approvalFromRow(row)
}

func (r *CopilotRepo) ListApprovalsForThread(ctx context.Context, workspaceID, threadID uuid.UUID) ([]copilot.Approval, error) {
	var rows []pgdb.CopilotApproval
	err := withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		var err error
		rows, err = q.ListCopilotApprovalsForThread(ctx, pgdb.ListCopilotApprovalsForThreadParams{ThreadID: threadID, WorkspaceID: workspaceID})
		return err
	})
	if err != nil {
		return nil, err
	}
	out := make([]copilot.Approval, 0, len(rows))
	for _, row := range rows {
		a, err := approvalFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

func (r *CopilotRepo) DecideApproval(ctx context.Context, workspaceID, id uuid.UUID, status copilot.ApprovalStatus, decidedBy uuid.UUID, at time.Time, note string) (copilot.Approval, error) {
	var row pgdb.CopilotApproval
	err := withWorkspaceContext(ctx, r.pool, workspaceID, &decidedBy, func(q *pgdb.Queries) error {
		current, err := q.GetCopilotApproval(ctx, pgdb.GetCopilotApprovalParams{ID: id, WorkspaceID: workspaceID})
		if err != nil {
			return notFound(err)
		}
		row = current
		row, err = q.DecideCopilotApproval(ctx, pgdb.DecideCopilotApprovalParams{
			ID: id, WorkspaceID: workspaceID, Status: string(status),
			DecidedBy: pgUUID(&decidedBy), DecidedAt: ts(at), DecisionNote: note,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			row = current
			return copilot.ErrNotPending
		}
		return err
	})
	if err != nil && !errors.Is(err, copilot.ErrNotPending) {
		return copilot.Approval{}, err
	}
	a, decodeErr := approvalFromRow(row)
	if decodeErr != nil {
		return a, decodeErr
	}
	return a, err
}

func (r *CopilotRepo) SetApprovalRun(ctx context.Context, workspaceID, id, runID uuid.UUID) error {
	return withWorkspaceContext(ctx, r.pool, workspaceID, nil, func(q *pgdb.Queries) error {
		n, err := q.SetCopilotApprovalRun(ctx, pgdb.SetCopilotApprovalRunParams{ID: id, WorkspaceID: workspaceID, RunID: pgUUID(&runID)})
		if err != nil {
			return err
		}
		if n == 0 {
			return ports.ErrNotFound
		}
		return nil
	})
}

// APITokenRepo is the Postgres ports.APITokenRepository. api_tokens is an
// identity table like sessions (no RLS; see migration 0005).
type APITokenRepo struct {
	pool *pgxpool.Pool
}

func NewAPITokenRepo(pool *pgxpool.Pool) *APITokenRepo { return &APITokenRepo{pool: pool} }

func apiTokenFromRow(r pgdb.ApiToken) iam.APIToken {
	return iam.APIToken{
		ID: r.ID, WorkspaceID: r.WorkspaceID, UserID: r.UserID, Name: r.Name, TokenHash: r.TokenHash,
		Scope: iam.Scope(r.Scope), CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time,
		LastUsedAt: timePtr(r.LastUsedAt), RevokedAt: timePtr(r.RevokedAt),
	}
}

func (r *APITokenRepo) CreateAPIToken(ctx context.Context, t iam.APIToken) (iam.APIToken, error) {
	row, err := pgdb.New(r.pool).InsertAPIToken(ctx, pgdb.InsertAPITokenParams{
		WorkspaceID: t.WorkspaceID, UserID: t.UserID, Name: t.Name, TokenHash: t.TokenHash,
		Scope: string(t.Scope), ExpiresAt: ts(t.ExpiresAt),
	})
	if err != nil {
		return iam.APIToken{}, err
	}
	return apiTokenFromRow(row), nil
}

func (r *APITokenRepo) GetAPITokenByHash(ctx context.Context, tokenHash string) (iam.APIToken, error) {
	row, err := pgdb.New(r.pool).GetAPITokenByHash(ctx, tokenHash)
	if err != nil {
		return iam.APIToken{}, notFound(err)
	}
	return apiTokenFromRow(row), nil
}

func (r *APITokenRepo) ListAPITokens(ctx context.Context, userID uuid.UUID) ([]iam.APIToken, error) {
	rows, err := pgdb.New(r.pool).ListAPITokensForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]iam.APIToken, 0, len(rows))
	for _, row := range rows {
		out = append(out, apiTokenFromRow(row))
	}
	return out, nil
}

func (r *APITokenRepo) RevokeAPIToken(ctx context.Context, userID, id uuid.UUID, at time.Time) error {
	n, err := pgdb.New(r.pool).RevokeAPIToken(ctx, pgdb.RevokeAPITokenParams{ID: id, UserID: userID, RevokedAt: ts(at)})
	if err != nil {
		return err
	}
	if n == 0 {
		return ports.ErrNotFound
	}
	return nil
}

func (r *APITokenRepo) TouchAPIToken(ctx context.Context, id uuid.UUID, at time.Time) error {
	return pgdb.New(r.pool).TouchAPIToken(ctx, pgdb.TouchAPITokenParams{ID: id, LastUsedAt: ts(at)})
}
