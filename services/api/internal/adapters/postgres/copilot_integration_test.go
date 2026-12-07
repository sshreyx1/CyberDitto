//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestCopilotRepo_RoundTripAndIsolation(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	repo := NewCopilotRepo(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	user, _ := iamRepo.CreateUser(ctx, "copilot-"+uuid.NewString()[:8]+"@example.com", "hash")

	th, err := repo.CreateThread(ctx, copilot.Thread{WorkspaceID: wsA.ID, UserID: user.ID, Title: "posture"})
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}
	if _, err := repo.GetThread(ctx, wsB.ID, th.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("thread visible from another workspace: err = %v", err)
	}

	before := time.Now().Add(-time.Second)
	if _, err := repo.AddMessage(ctx, copilot.Message{WorkspaceID: wsA.ID, ThreadID: th.ID, Role: copilot.RoleUser, Content: "hi"}); err != nil {
		t.Fatalf("AddMessage user: %v", err)
	}
	reply, err := repo.AddMessage(ctx, copilot.Message{
		WorkspaceID: wsA.ID, ThreadID: th.ID, Role: copilot.RoleAssistant, Content: "score [E1]",
		Intent: "posture_summary", Confidence: 0.93, Model: "qwen3:4b", PromptTokens: 300, CompletionTokens: 40,
		Evidence:  []copilot.Evidence{{ID: "E1", Kind: copilot.KindAssessment, RefID: uuid.NewString(), Title: "A", Detail: "d"}},
		ToolTrace: []copilot.ToolCall{{Name: "get_assessment", OK: true, Evidence: []string{"E1"}}},
		Meta:      copilot.Meta{Narrator: "llm", InvalidCitations: []string{"E9"}},
	})
	if err != nil {
		t.Fatalf("AddMessage assistant: %v", err)
	}
	msgs, err := repo.ListMessages(ctx, wsA.ID, th.ID)
	if err != nil || len(msgs) != 2 {
		t.Fatalf("ListMessages = %d, %v", len(msgs), err)
	}
	got := msgs[1]
	if got.ID != reply.ID || got.Evidence[0].ID != "E1" || got.ToolTrace[0].Name != "get_assessment" ||
		got.Meta.Narrator != "llm" || got.Meta.InvalidCitations[0] != "E9" || got.PromptTokens != 300 {
		t.Fatalf("round trip = %+v", got)
	}
	if n, err := repo.TokensUsedSince(ctx, wsA.ID, before); err != nil || n != 340 {
		t.Fatalf("TokensUsedSince = %d, %v", n, err)
	}
	if n, _ := repo.TokensUsedSince(ctx, wsB.ID, before); n != 0 {
		t.Fatalf("another workspace sees %d tokens", n)
	}

	ap, err := repo.CreateApproval(ctx, copilot.Approval{
		WorkspaceID: wsA.ID, ThreadID: th.ID, MessageID: reply.ID, RequestedBy: user.ID, Status: copilot.ApprovalPending,
		Proposal: copilot.RunProposal{TwinID: uuid.New(), ScenarioID: "discovery", Tests: []copilot.ProposedTest{{GUID: "g", RiskTier: emulation.TierBenign}}},
	})
	if err != nil {
		t.Fatalf("CreateApproval: %v", err)
	}
	if _, err := repo.GetApproval(ctx, wsB.ID, ap.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("approval visible from another workspace: err = %v", err)
	}
	decided, err := repo.DecideApproval(ctx, wsA.ID, ap.ID, copilot.ApprovalDenied, user.ID, time.Now(), "no")
	if err != nil || decided.Status != copilot.ApprovalDenied || decided.DecidedBy == nil || decided.Note != "no" {
		t.Fatalf("DecideApproval = %+v, %v", decided, err)
	}
	if _, err := repo.DecideApproval(ctx, wsA.ID, ap.ID, copilot.ApprovalApproved, user.ID, time.Now(), ""); !errors.Is(err, copilot.ErrNotPending) {
		t.Fatalf("second decision: err = %v", err)
	}
	if err := repo.SetApprovalRun(ctx, wsA.ID, ap.ID, uuid.New()); err == nil {
		t.Fatal("a denied approval accepted a run link")
	}
	list, err := repo.ListApprovalsForThread(ctx, wsA.ID, th.ID)
	if err != nil || len(list) != 1 || list[0].Proposal.ScenarioID != "discovery" {
		t.Fatalf("ListApprovalsForThread = %+v, %v", list, err)
	}
	threads, err := repo.ListThreads(ctx, wsA.ID, user.ID, 10)
	if err != nil || len(threads) != 1 {
		t.Fatalf("ListThreads = %d, %v", len(threads), err)
	}
}

func TestAPITokenRepo(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	repo := NewAPITokenRepo(appPool)
	ws, _ := iamRepo.CreateWorkspace(ctx, "T")
	user, _ := iamRepo.CreateUser(ctx, "tokens-"+uuid.NewString()[:8]+"@example.com", "hash")
	hash := "h-" + uuid.NewString()
	tok, err := repo.CreateAPIToken(ctx, iam.APIToken{WorkspaceID: ws.ID, UserID: user.ID, Name: "mcp", TokenHash: hash, Scope: iam.ScopeRead, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	got, err := repo.GetAPITokenByHash(ctx, hash)
	if err != nil || got.ID != tok.ID || got.Scope != iam.ScopeRead {
		t.Fatalf("GetAPITokenByHash = %+v, %v", got, err)
	}
	if err := repo.TouchAPIToken(ctx, tok.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := repo.RevokeAPIToken(ctx, uuid.New(), tok.ID, time.Now()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("another user revoked the token: err = %v", err)
	}
	if err := repo.RevokeAPIToken(ctx, user.ID, tok.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	list, _ := repo.ListAPITokens(ctx, user.ID)
	if len(list) != 1 || list[0].RevokedAt == nil || list[0].LastUsedAt == nil {
		t.Fatalf("ListAPITokens = %+v", list)
	}
	if _, err := iamRepo.pool.Exec(ctx, `INSERT INTO api_tokens (workspace_id, user_id, name, token_hash, scope, expires_at) VALUES ($1, $2, 'x', 'y', 'admin', now())`, ws.ID, user.ID); err == nil {
		t.Fatal("a non-read token scope was accepted by the schema")
	}
}
