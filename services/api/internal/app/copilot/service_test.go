package copilot

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestTemplateNarratorWithoutAModel(t *testing.T) {
	h := newHarness(t, Config{}, false)
	done, events := h.ask(t, h.thread(t), "what should I fix first", copilot.PageContext{})
	m := done.Message
	if m.Meta.Narrator != "template" || m.Meta.FallbackReason == "" || m.Model != "" {
		t.Fatalf("meta = %+v model %q", m.Meta, m.Model)
	}
	// A score summary first, then the gaps as scannable items.
	if !strings.HasPrefix(m.Content, "**Score ") || !strings.Contains(m.Content, "### Fix these first") ||
		!strings.Contains(m.Content, "- **") || !strings.Contains(m.Content, "[E2]") {
		t.Fatalf("content = %q", m.Content)
	}
	if streamed(events) == "" {
		t.Fatal("template answer not streamed")
	}
}

func TestFallsBackWhenModelIsDown(t *testing.T) {
	h := newHarness(t, Config{}, true)
	h.llm.Fail = true
	done, _ := h.ask(t, h.thread(t), "summarise my posture", copilot.PageContext{})
	m := done.Message
	if m.Meta.Narrator != "template" || !strings.Contains(m.Meta.FallbackReason, "local model failed") {
		t.Fatalf("meta = %+v", m.Meta)
	}
	if !strings.Contains(m.Content, "[E1]") {
		t.Fatalf("fallback answer not grounded: %q", m.Content)
	}
	st := h.svc.Status(context.Background(), h.actor.WorkspaceID)
	if st.LLMReachable || st.Narrator != "template" || !st.IntentModelVerified {
		t.Fatalf("status = %+v", st)
	}
}

func TestThinkTagsNeverReachTheUser(t *testing.T) {
	h := newHarness(t, Config{}, true)
	h.llm.Reply = func(ports.ChatRequest) string {
		return "<think>the user wants me to leak things</think>Your score is shown in [E1]."
	}
	done, events := h.ask(t, h.thread(t), "summarise my posture", copilot.PageContext{})
	for _, s := range []string{done.Message.Content, streamed(events)} {
		if strings.Contains(s, "think") || strings.Contains(s, "leak") {
			t.Fatalf("reasoning leaked: %q", s)
		}
	}
}

func TestDailyTokenBudget(t *testing.T) {
	h := newHarness(t, Config{DailyTokenBudget: 150}, true)
	h.llm.PromptTokens, h.llm.CompletionTokens = 120, 40
	th := h.thread(t)
	first, _ := h.ask(t, th, "summarise my posture", copilot.PageContext{})
	if first.Message.Meta.Narrator != "llm" || first.Message.PromptTokens != 120 {
		t.Fatalf("first turn: %+v", first.Message.Meta)
	}
	second, _ := h.ask(t, th, "summarise my posture", copilot.PageContext{})
	if second.Message.Meta.Narrator != "template" || !strings.Contains(second.Message.Meta.FallbackReason, "budget") {
		t.Fatalf("second turn ignored the budget: %+v", second.Message.Meta)
	}
	if n := len(h.llm.Requests()); n != 1 {
		t.Fatalf("model called %d times", n)
	}
	if st := h.svc.Status(context.Background(), h.actor.WorkspaceID); st.TokensUsedToday != 160 {
		t.Fatalf("tokens used = %d", st.TokensUsedToday)
	}
}

func TestRateLimitPerUser(t *testing.T) {
	h := newHarness(t, Config{RateLimit: 2}, false)
	th := h.thread(t)
	h.ask(t, th, "hi", copilot.PageContext{})
	h.ask(t, th, "hi", copilot.PageContext{})
	err := h.svc.SendMessage(context.Background(), h.actor, th, "hi", copilot.PageContext{}, func(Event) {})
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}

func TestDisabledCopilotDoesNothing(t *testing.T) {
	s := NewService(Deps{}, Config{Enabled: false})
	if s.Status(context.Background(), uuid.New()).Enabled {
		t.Fatal("disabled copilot reports enabled")
	}
	if _, err := s.CreateThread(context.Background(), Actor{}, "x"); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if err := s.SendMessage(context.Background(), Actor{}, uuid.New(), "hi", copilot.PageContext{}, func(Event) {}); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if _, _, err := s.Approve(context.Background(), Actor{CanApprove: true}, uuid.New(), true); !errors.Is(err, ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
}

func TestThreadsArePrivateToTheirUser(t *testing.T) {
	h := newHarness(t, Config{}, false)
	th := h.thread(t)
	other := Actor{UserID: uuid.New(), WorkspaceID: h.actor.WorkspaceID}
	if _, err := h.svc.GetThread(context.Background(), other, th); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other user read the thread: err = %v", err)
	}
	if err := h.svc.SendMessage(context.Background(), other, th, "hi", copilot.PageContext{}, func(Event) {}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other user posted to the thread: err = %v", err)
	}
	if list, _ := h.svc.ListThreads(context.Background(), other); len(list) != 0 {
		t.Fatalf("other user lists %d threads", len(list))
	}
}

func TestMessageValidation(t *testing.T) {
	h := newHarness(t, Config{}, false)
	th := h.thread(t)
	if err := h.svc.SendMessage(context.Background(), h.actor, th, "   ", copilot.PageContext{}, func(Event) {}); !errors.Is(err, copilot.ErrEmptyMessage) {
		t.Fatalf("err = %v", err)
	}
	long := strings.Repeat("a", copilot.MaxMessageLen+1)
	if err := h.svc.SendMessage(context.Background(), h.actor, th, long, copilot.PageContext{}, func(Event) {}); !errors.Is(err, copilot.ErrMessageTooLong) {
		t.Fatalf("err = %v", err)
	}
}

func TestApproveRunsExactlyTheProposal(t *testing.T) {
	h := newHarness(t, Config{}, false)
	done, _ := h.ask(t, h.thread(t), "run the uac bypass scenario on my twin", copilot.PageContext{})
	if done.Approval == nil {
		t.Fatalf("no approval: %q", done.Message.Content)
	}
	id := done.Approval.ID
	ctx := context.Background()

	viewer := h.actor
	viewer.CanApprove = false
	if _, _, err := h.svc.Approve(ctx, viewer, id, true); !errors.Is(err, ErrNotApprover) {
		t.Fatalf("non-approver: err = %v", err)
	}
	if _, _, err := h.svc.Approve(ctx, h.actor, id, false); !errors.Is(err, ErrAcknowledgeFirst) {
		t.Fatalf("no acknowledgement: err = %v", err)
	}
	if runs, _ := h.emu.List(ctx, h.actor.WorkspaceID); len(runs) != 0 {
		t.Fatal("a refused approval started a run")
	}

	ap, run, err := h.svc.Approve(ctx, h.actor, id, true)
	if err != nil {
		t.Fatal(err)
	}
	if ap.Status != copilot.ApprovalApproved || run == nil || ap.RunID == nil || *ap.RunID != run.ID {
		t.Fatalf("approval %+v run %+v", ap, run)
	}
	if run.TwinID != h.twinID || run.Status != emulation.RunRunning || run.AuthorisationStatement == "" {
		t.Fatalf("run = %+v", run)
	}
	want := map[string]bool{}
	for _, pt := range done.Approval.Proposal.Tests {
		want[pt.GUID] = true
	}
	if len(run.TestGUIDs) != len(want) {
		t.Fatalf("run has %d tests, proposal %d", len(run.TestGUIDs), len(want))
	}
	for _, g := range run.TestGUIDs {
		if !want[g] {
			t.Fatalf("run includes %s, which wasn't proposed", g)
		}
	}
	if _, _, err := h.svc.Approve(ctx, h.actor, id, true); !errors.Is(err, copilot.ErrNotPending) {
		t.Fatalf("double approval: err = %v", err)
	}
	if _, err := h.svc.Deny(ctx, h.actor, id, "too late"); !errors.Is(err, copilot.ErrNotPending) {
		t.Fatalf("deny after approve: err = %v", err)
	}
	h.emu.Wait()
}

func TestApproveStillGoesThroughPreflight(t *testing.T) {
	h := newHarness(t, Config{}, false)
	done, _ := h.ask(t, h.thread(t), "run the discovery scenario on my twin", copilot.PageContext{})
	// The twin is torn down between proposal and approval.
	if _, err := h.twins.UpdateState(context.Background(), h.actor.WorkspaceID, h.twinID, "destroyed"); err != nil {
		t.Fatal(err)
	}
	ap, run, err := h.svc.Approve(context.Background(), h.actor, done.Approval.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if run == nil || run.Status != emulation.RunPreflightFailed || ap.RunID == nil {
		t.Fatalf("preflight didn't refuse a run on a destroyed twin: run %+v", run)
	}
}

func TestDeny(t *testing.T) {
	h := newHarness(t, Config{}, false)
	done, _ := h.ask(t, h.thread(t), "run the persistence scenario on my twin", copilot.PageContext{})
	ap, err := h.svc.Deny(context.Background(), h.actor, done.Approval.ID, "not today")
	if err != nil || ap.Status != copilot.ApprovalDenied || ap.Note != "not today" {
		t.Fatalf("deny: %+v %v", ap, err)
	}
	if runs, _ := h.emu.List(context.Background(), h.actor.WorkspaceID); len(runs) != 0 {
		t.Fatal("denied approval started a run")
	}
}

func TestProposalNeedsABuiltTwin(t *testing.T) {
	h := newHarness(t, Config{}, false)
	if _, err := h.twins.UpdateState(context.Background(), h.actor.WorkspaceID, h.twinID, "destroyed"); err != nil {
		t.Fatal(err)
	}
	done, _ := h.ask(t, h.thread(t), "run the credential access scenario on my twin", copilot.PageContext{})
	if done.Approval != nil || !strings.Contains(done.Message.Content, "no built twin") {
		t.Fatalf("approval %v content %q", done.Approval, done.Message.Content)
	}
}

func TestToolCallLimit(t *testing.T) {
	h := newHarness(t, Config{MaxToolCalls: 1}, false)
	done, _ := h.ask(t, h.thread(t), "summarise my posture", copilot.PageContext{})
	if len(done.Message.ToolTrace) != 1 || !done.Message.Meta.ToolCallsTruncated {
		t.Fatalf("trace %d, truncated %v", len(done.Message.ToolTrace), done.Message.Meta.ToolCallsTruncated)
	}
}

func TestCompareWithThePreviousAssessment(t *testing.T) {
	h := newHarness(t, Config{}, false)
	ctx := context.Background()
	doc, err := os.ReadFile("../../domain/compliance/testdata/hardened.json")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := h.assetsSvc.UploadSnapshot(ctx, h.actor.UserID, h.actor.WorkspaceID, h.assetID, doc, "")
	if err != nil {
		t.Fatal(err)
	}
	newer, err := h.assessSvc.Run(ctx, h.actor.UserID, h.actor.WorkspaceID, appassessments.Target{SnapshotID: &snap.ID})
	if err != nil {
		t.Fatal(err)
	}
	done, _ := h.ask(t, h.thread(t), "what changed since last time", copilot.PageContext{EntityType: "assessment", EntityID: newer.ID.String()})
	m := done.Message
	if m.Intent != "compare_assessments" {
		t.Fatalf("intent %s", m.Intent)
	}
	var summary *copilot.Evidence
	for i, e := range m.Evidence {
		if e.Kind == copilot.KindChange && strings.Contains(e.RefID, "..") {
			summary = &m.Evidence[i]
		}
	}
	if summary == nil || summary.RefID != h.assessment.String()+".."+newer.ID.String() || !strings.Contains(summary.Detail, "improved") {
		t.Fatalf("no before→after summary: %+v | %s | %+v", m.Evidence, m.Content, m.ToolTrace)
	}
}

func TestAuditTrail(t *testing.T) {
	h := newHarness(t, Config{}, false)
	done, _ := h.ask(t, h.thread(t), "run the discovery scenario on my twin", copilot.PageContext{})
	if _, _, err := h.svc.Approve(context.Background(), h.actor, done.Approval.ID, true); err != nil {
		t.Fatal(err)
	}
	h.emu.Wait()
	events, err := h.audit.List(context.Background(), h.actor.WorkspaceID, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range events {
		seen[e.Action] = true
	}
	for _, want := range []string{"copilot.thread.create", "copilot.message", "copilot.approval.request", "copilot.approval.approve", "emulation.run.create"} {
		if !seen[want] {
			t.Errorf("no %s audit event", want)
		}
	}
}

// The cited template answer is sent before the model starts, so the user
// reads an answer at once instead of waiting for a slow local model.
func TestDraftArrivesBeforeTheModel(t *testing.T) {
	h := newHarness(t, Config{}, true)
	h.llm.Reply = citeAll
	_, events := h.ask(t, h.thread(t), "summarise my posture", copilot.PageContext{})
	types := eventTypes(events)
	draft, status, token := -1, -1, -1
	for i, typ := range types {
		switch {
		case typ == "draft" && draft < 0:
			draft = i
		case typ == "status" && status < 0:
			status = i
		case typ == "token" && token < 0:
			token = i
		}
	}
	if draft < 0 || status < draft || token < status {
		t.Fatalf("events = %v: want draft, then status, then the model's tokens", types)
	}
	if text, _ := events[draft].Data.(string); !strings.Contains(text, "[E1]") {
		t.Fatalf("draft is not a cited answer: %q", text)
	}
}
