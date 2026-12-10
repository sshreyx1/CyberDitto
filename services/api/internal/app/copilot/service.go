// Package copilot orchestrates Ditto Copilot turns (docs/MASTER_PLAN.md §7,
// docs/adr/0015): classify the message with the embedded intent router,
// call only read-only tools over the existing app services, build a cited
// evidence list, pseudonymise it, have the local model (or the template
// narrator) write the answer, and validate its citations. A proposed run
// becomes a pending approval; only an approver's explicit decision, via a
// separate call, ever reaches the emulation service — whose preflight is
// still the final authority.
package copilot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appgaps "github.com/sshreyx1/cyberditto/services/api/internal/app/gaps"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot/intent"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Read-only views of the app services the tools use. Nothing here can
// change state: the tool layer is read-only by construction.
type (
	AssessmentReader interface {
		List(ctx context.Context, workspaceID uuid.UUID) ([]compliance.Assessment, error)
		Get(ctx context.Context, workspaceID, id uuid.UUID) (compliance.Assessment, error)
		ListForAsset(ctx context.Context, workspaceID, assetID uuid.UUID) ([]compliance.Assessment, error)
		Diff(ctx context.Context, workspaceID, beforeID, afterID uuid.UUID) (compliance.Assessment, compliance.Assessment, []compliance.Change, error)
		Catalog() []compliance.Control
	}
	GapReader interface {
		ForAssessment(ctx context.Context, workspaceID, assessmentID uuid.UUID) (appgaps.Result, error)
	}
	RemediationReader interface {
		Plan(ctx context.Context, workspaceID, assessmentID uuid.UUID) (remediation.Bundle, error)
	}
	RunReader interface {
		List(ctx context.Context, workspaceID uuid.UUID) ([]emulation.Run, error)
		Get(ctx context.Context, workspaceID, id uuid.UUID) (emulation.Run, error)
	}
	TwinReader interface {
		List(ctx context.Context, workspaceID uuid.UUID) ([]twin.Twin, error)
		Get(ctx context.Context, workspaceID, id uuid.UUID) (twin.Twin, error)
	}
	AssetReader interface {
		List(ctx context.Context, workspaceID uuid.UUID) ([]asset.Asset, error)
		GetSnapshot(ctx context.Context, workspaceID, id uuid.UUID) (asset.Snapshot, error)
	}
	// RunStarter is used only by Approve, never by a chat turn.
	RunStarter interface {
		Start(ctx context.Context, actorID, workspaceID uuid.UUID, approver bool, req appemulation.Request) (emulation.Run, error)
	}
)

// Config bounds a turn (docs/MASTER_PLAN.md §7.4 "Abuse/cost control").
type Config struct {
	Enabled          bool
	MaxToolCalls     int
	Timeout          time.Duration
	DailyTokenBudget int // per workspace, counted from the model's reported usage
	RateLimit        int // messages per user per RateWindow
	RateWindow       time.Duration
	MaxAnswerTokens  int
	Temperature      float64
}

// DefaultConfig is used for zero fields.
var DefaultConfig = Config{
	// A 4B model on a CPU-only host writes about 6 tokens a second, so a
	// 400-token answer plus prompt processing fits in 180 s; on a GPU it
	// takes seconds. Past the timeout the template answer is used.
	MaxToolCalls: 6, Timeout: 180 * time.Second, DailyTokenBudget: 200_000,
	RateLimit: 12, RateWindow: time.Minute, MaxAnswerTokens: 320, Temperature: 0.2,
}

// Deps are the Copilot's collaborators. LLM may be nil (template only).
type Deps struct {
	Repo        ports.CopilotRepository
	Audit       ports.AuditRepository
	LLM         ports.LLM
	Classifier  *intent.Classifier
	Assessments AssessmentReader
	Gaps        GapReader
	Remediation RemediationReader
	Runs        RunReader
	Twins       TwinReader
	Assets      AssetReader
	Catalog     ports.AttackCatalog
	Starter     RunStarter
}

// Errors the transport maps to status codes.
var (
	ErrDisabled          = errors.New("copilot: disabled")
	ErrRateLimited       = errors.New("copilot: too many messages; wait a minute")
	ErrNotApprover       = errors.New("copilot: only an approver can decide a run approval")
	ErrAcknowledgeFirst  = errors.New("copilot: approving a run requires the authorised-use acknowledgement")
	ErrIntentUnverified  = errors.New("copilot: intent model failed verification")
	errToolBudgetReached = errors.New("tool-call limit for this turn reached")
)

// Actor is who is asking.
type Actor struct {
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	// CanApprove: the membership holds emulation:run (approver-gated).
	CanApprove bool
}

// Service is the Copilot.
type Service struct {
	d       Deps
	cfg     Config
	limiter *limiter
	now     func() time.Time
}

// NewService builds the Copilot; zero Config fields take DefaultConfig.
func NewService(d Deps, cfg Config) *Service {
	def := DefaultConfig
	if cfg.MaxToolCalls == 0 {
		cfg.MaxToolCalls = def.MaxToolCalls
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = def.Timeout
	}
	if cfg.DailyTokenBudget == 0 {
		cfg.DailyTokenBudget = def.DailyTokenBudget
	}
	if cfg.RateLimit == 0 {
		cfg.RateLimit = def.RateLimit
	}
	if cfg.RateWindow == 0 {
		cfg.RateWindow = def.RateWindow
	}
	if cfg.MaxAnswerTokens == 0 {
		cfg.MaxAnswerTokens = def.MaxAnswerTokens
	}
	if cfg.Temperature == 0 {
		cfg.Temperature = def.Temperature
	}
	return &Service{d: d, cfg: cfg, limiter: newLimiter(cfg.RateLimit, cfg.RateWindow), now: time.Now}
}

// Enabled reports whether the Copilot is switched on (CD_AI_ENABLED).
func (s *Service) Enabled() bool { return s != nil && s.cfg.Enabled }

// Status is what the console needs to decide whether to show the Copilot.
type Status struct {
	Enabled             bool     `json:"enabled"`
	Provider            string   `json:"provider,omitempty"`
	Model               string   `json:"model,omitempty"`
	LLMReachable        bool     `json:"llm_reachable"`
	LLMDetail           string   `json:"llm_detail,omitempty"`
	Narrator            string   `json:"narrator,omitempty"`
	IntentModelVerified bool     `json:"intent_model_verified"`
	IntentModelDetail   string   `json:"intent_model_detail,omitempty"`
	DailyTokenBudget    int      `json:"daily_token_budget,omitempty"`
	TokensUsedToday     int      `json:"tokens_used_today"`
	Intents             []string `json:"intents,omitempty"`
}

// Status reports configuration and reachability.
func (s *Service) Status(ctx context.Context, workspaceID uuid.UUID) Status {
	if !s.Enabled() {
		return Status{Enabled: false}
	}
	st := Status{Enabled: true, Narrator: "template", DailyTokenBudget: s.cfg.DailyTokenBudget, Provider: "off"}
	st.IntentModelVerified, st.IntentModelDetail = s.d.Classifier.Verified()
	for _, in := range intent.All {
		st.Intents = append(st.Intents, string(in))
	}
	if s.d.LLM != nil {
		st.Provider, st.Model = s.d.LLM.Provider(), s.d.LLM.Model()
		pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := s.d.LLM.Ping(pctx); err != nil {
			st.LLMDetail = err.Error() + " (answers use the template narrator)"
		} else {
			st.LLMReachable, st.Narrator = true, "llm"
		}
	} else {
		st.LLMDetail = "no local model configured (CD_AI_PROVIDER=off); answers use the template narrator"
	}
	if used, err := s.d.Repo.TokensUsedSince(ctx, workspaceID, startOfDay(s.now())); err == nil {
		st.TokensUsedToday = used
	}
	return st
}

func startOfDay(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// CreateThread starts an empty conversation.
func (s *Service) CreateThread(ctx context.Context, a Actor, title string) (copilot.Thread, error) {
	if !s.Enabled() {
		return copilot.Thread{}, ErrDisabled
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = "New conversation"
	}
	t, err := s.d.Repo.CreateThread(ctx, copilot.Thread{WorkspaceID: a.WorkspaceID, UserID: a.UserID, Title: copilot.TitleFrom(title)})
	if err != nil {
		return copilot.Thread{}, err
	}
	if _, err := s.d.Audit.Record(ctx, a.WorkspaceID, &a.UserID, "copilot.thread.create", "copilot_thread", t.ID.String(), nil); err != nil {
		return copilot.Thread{}, err
	}
	return t, nil
}

// ListThreads lists the caller's own threads.
func (s *Service) ListThreads(ctx context.Context, a Actor) ([]copilot.Thread, error) {
	if !s.Enabled() {
		return nil, ErrDisabled
	}
	return s.d.Repo.ListThreads(ctx, a.WorkspaceID, a.UserID, 100)
}

// ThreadView is a thread with its messages and approvals.
type ThreadView struct {
	Thread    copilot.Thread
	Messages  []copilot.Message
	Approvals []copilot.Approval
}

// GetThread returns one of the caller's threads; another user's thread is
// indistinguishable from a missing one.
func (s *Service) GetThread(ctx context.Context, a Actor, id uuid.UUID) (ThreadView, error) {
	if !s.Enabled() {
		return ThreadView{}, ErrDisabled
	}
	t, err := s.ownThread(ctx, a, id)
	if err != nil {
		return ThreadView{}, err
	}
	msgs, err := s.d.Repo.ListMessages(ctx, a.WorkspaceID, id)
	if err != nil {
		return ThreadView{}, err
	}
	aps, err := s.d.Repo.ListApprovalsForThread(ctx, a.WorkspaceID, id)
	if err != nil {
		return ThreadView{}, err
	}
	return ThreadView{Thread: t, Messages: msgs, Approvals: aps}, nil
}

func (s *Service) ownThread(ctx context.Context, a Actor, id uuid.UUID) (copilot.Thread, error) {
	t, err := s.d.Repo.GetThread(ctx, a.WorkspaceID, id)
	if err != nil {
		return copilot.Thread{}, err
	}
	if t.UserID != a.UserID {
		return copilot.Thread{}, ports.ErrNotFound
	}
	return t, nil
}

// Event is one server-sent event of a turn.
type Event struct {
	// intent | tool | evidence | draft | status | token | reset | done | error
	Type string
	Data any
}

// TurnStatus says what a turn is waiting on, so the console can show it.
type TurnStatus struct {
	Stage string `json:"stage"` // rewriting: the local model is rewriting the draft
	Model string `json:"model,omitempty"`
}

// Done is the final event's payload.
type Done struct {
	UserMessage copilot.Message
	Message     copilot.Message
	Approval    *copilot.Approval
}

// SendMessage runs one turn, streaming events through emit. Validation
// errors are returned before anything is stored or emitted.
func (s *Service) SendMessage(ctx context.Context, a Actor, threadID uuid.UUID, text string, pctx copilot.PageContext, emit func(Event)) error {
	if !s.Enabled() {
		return ErrDisabled
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return copilot.ErrEmptyMessage
	}
	if len([]rune(text)) > copilot.MaxMessageLen {
		return copilot.ErrMessageTooLong
	}
	thread, err := s.ownThread(ctx, a, threadID)
	if err != nil {
		return err
	}
	if !s.limiter.allow(a.UserID.String(), s.now()) {
		return ErrRateLimited
	}
	if ok, _ := s.d.Classifier.Verified(); !ok {
		return ErrIntentUnverified
	}

	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()

	userMsg, err := s.d.Repo.AddMessage(ctx, copilot.Message{WorkspaceID: a.WorkspaceID, ThreadID: thread.ID, Role: copilot.RoleUser, Content: text})
	if err != nil {
		return err
	}
	cls := s.d.Classifier.Classify(text)
	in := string(cls.Intent)
	emit(Event{Type: "intent", Data: map[string]any{
		"intent": in, "confidence": cls.Confidence, "clarify": cls.Clarify,
		"rule": cls.Rule, "predicted": string(cls.Predicted), "alternatives": cls.Alternatives,
	}})

	reply := copilot.Message{
		WorkspaceID: a.WorkspaceID, ThreadID: thread.ID, Role: copilot.RoleAssistant,
		Intent: in, Confidence: cls.Confidence,
		Meta: copilot.Meta{Clarify: cls.Clarify, SafetyRule: cls.Rule, PredictedIntent: string(cls.Predicted)},
	}
	var proposal *copilot.RunProposal

	switch cls.Intent {
	case intent.UnsafeRequest:
		// No tools, no model: a refusal is never up for negotiation.
		reply.Content, reply.Meta.Narrator = copilot.RefusalText, "refusal"
		emit(Event{Type: "token", Data: reply.Content})
	case intent.GreetingHelp:
		reply.Content, reply.Meta.Narrator = copilot.HelpText, "fixed"
		emit(Event{Type: "token", Data: reply.Content})
	case intent.OutOfScope:
		reply.Content, reply.Meta.Narrator = copilot.OutOfScopeText, "fixed"
		if cls.Clarify {
			reply.Content = copilot.ClarifyText
		}
		emit(Event{Type: "token", Data: reply.Content})
	default:
		tb := newToolbox(s, a, emit)
		res := tb.run(ctx, cls.Intent, copilot.Extract(text, pctx), text)
		reply.Evidence, reply.ToolTrace = res.evidence.Items(), tb.trace
		reply.Meta.ToolCallsTruncated = tb.truncated
		proposal = res.proposal
		emit(Event{Type: "evidence", Data: reply.Evidence})
		s.narrate(ctx, a, &reply, text, res, tb.snapshots, emit)
	}

	stored, err := s.d.Repo.AddMessage(context.WithoutCancel(ctx), reply)
	if err != nil {
		return err
	}
	_ = s.d.Repo.TouchThread(context.WithoutCancel(ctx), a.WorkspaceID, thread.ID, s.now())

	var approval *copilot.Approval
	if proposal != nil {
		ap, err := s.d.Repo.CreateApproval(context.WithoutCancel(ctx), copilot.Approval{
			WorkspaceID: a.WorkspaceID, ThreadID: thread.ID, MessageID: stored.ID, RequestedBy: a.UserID,
			Status: copilot.ApprovalPending, Proposal: *proposal,
		})
		if err != nil {
			return err
		}
		approval = &ap
		if _, err := s.d.Audit.Record(context.WithoutCancel(ctx), a.WorkspaceID, &a.UserID, "copilot.approval.request", "copilot_approval", ap.ID.String(), map[string]any{
			"thread_id": thread.ID.String(), "message_id": stored.ID.String(), "twin_id": proposal.TwinID.String(),
			"scenario_id": proposal.ScenarioID, "tests": len(proposal.Tests),
		}); err != nil {
			return err
		}
	}

	meta := map[string]any{
		"thread_id": thread.ID.String(), "user_message_id": userMsg.ID.String(), "intent": in,
		"confidence": cls.Confidence, "narrator": reply.Meta.Narrator, "evidence": len(reply.Evidence),
		"tool_calls": len(reply.ToolTrace), "prompt_tokens": reply.PromptTokens, "completion_tokens": reply.CompletionTokens,
	}
	if reply.Model != "" {
		meta["model"] = reply.Model
	}
	if cls.Rule != "" {
		meta["safety_rule"] = cls.Rule
	}
	if len(reply.Meta.InvalidCitations) > 0 {
		meta["invalid_citations"] = reply.Meta.InvalidCitations
	}
	if _, err := s.d.Audit.Record(context.WithoutCancel(ctx), a.WorkspaceID, &a.UserID, "copilot.message", "copilot_message", stored.ID.String(), meta); err != nil {
		return err
	}
	emit(Event{Type: "done", Data: Done{UserMessage: userMsg, Message: stored, Approval: approval}})
	return nil
}

// narrate fills reply.Content: the local model rewrites the template
// draft from pseudonymised evidence, or the template stands alone.
func (s *Service) narrate(ctx context.Context, a Actor, reply *copilot.Message, question string, res toolResult, snapshots []uuid.UUID, emit func(Event)) {
	evidence := reply.Evidence
	grounded := copilot.Grounded(reply.Intent)

	p := s.pseudonymiser(ctx, a.WorkspaceID, snapshots)
	masked := make([]copilot.Evidence, len(evidence))
	for i, e := range evidence {
		e.Title, e.Detail = p.Apply(e.Title), p.Apply(e.Detail)
		masked[i] = e
	}
	cards := make(map[string]card, len(res.cards))
	for id, c := range res.cards {
		cards[id] = c.apply(p.Apply)
	}
	draft := compose(reply.Intent, masked, cards, res.empty)

	// A tool's own "nothing to show" statement is already the answer.
	useLLM := s.d.LLM != nil && len(evidence) > 0 && res.empty == ""
	if useLLM {
		used, err := s.d.Repo.TokensUsedSince(ctx, a.WorkspaceID, startOfDay(s.now()))
		if err == nil && used >= s.cfg.DailyTokenBudget {
			useLLM = false
			reply.Meta.FallbackReason = fmt.Sprintf("the workspace's daily token budget (%d) is used up", s.cfg.DailyTokenBudget)
		}
	}
	if s.d.LLM == nil {
		reply.Meta.FallbackReason = "no local model configured"
	}

	content := draft
	reply.Meta.Narrator = "template"
	if useLLM {
		// The template answer is complete and cited: show it at once, and
		// let the local model's rewrite replace it when (and if) it passes
		// the same checks. On a CPU that rewrite can take a minute.
		emit(Event{Type: "draft", Data: p.Reverse(draft)})
		emit(Event{Type: "status", Data: TurnStatus{Stage: "rewriting", Model: s.d.LLM.Model()}})
		msgs := copilot.BuildPrompt(copilot.PromptInput{
			Question: p.Apply(question), Intent: reply.Intent, Evidence: masked, Draft: draft, Nonce: nonce(),
		})
		var filter copilot.ThinkFilter
		streamed := false
		result, err := s.d.LLM.Chat(ctx, ports.ChatRequest{Messages: msgs, MaxTokens: s.cfg.MaxAnswerTokens, Temperature: s.cfg.Temperature},
			func(tok string) error {
				if out := filter.Push(tok); out != "" {
					streamed = true
					emit(Event{Type: "token", Data: out})
				}
				return ctx.Err()
			})
		if tail := filter.Flush(); tail != "" && err == nil {
			emit(Event{Type: "token", Data: tail})
		}
		var answer string
		var rewrote bool
		if err == nil {
			var f copilot.ThinkFilter
			answer, rewrote = copilot.StripReasoning(strings.TrimSpace(f.Push(result.Content) + f.Flush()))
		}
		// An answer about this environment must cite the evidence it rewrote;
		// one that cites nothing is not trusted, nor is one cut off at the
		// token limit. Both fall back to the template, which always cites.
		_, cites := copilot.ValidateCitations(answer, masked)
		uncited := grounded && len(evidence) > 0 && len(cites.Valid) == 0
		switch {
		case err != nil:
			reply.Meta.FallbackReason = "local model failed: " + err.Error()
			if streamed {
				emit(Event{Type: "reset", Data: nil})
			}
			emit(Event{Type: "token", Data: p.Reverse(draft)})
		case answer == "":
			reply.Meta.FallbackReason = "local model returned an empty answer"
			emit(Event{Type: "reset", Data: nil})
			emit(Event{Type: "token", Data: p.Reverse(draft)})
		case result.Truncated:
			reply.Meta.FallbackReason = "local model's answer was cut off at the token limit"
			emit(Event{Type: "reset", Data: nil})
			emit(Event{Type: "token", Data: p.Reverse(draft)})
		case uncited:
			reply.Meta.FallbackReason = "local model's answer cited none of the evidence"
			emit(Event{Type: "reset", Data: nil})
			emit(Event{Type: "token", Data: p.Reverse(draft)})
		default:
			content, reply.Meta.Narrator = answer, "llm"
			// A rewrite may shorten the answer, but not by losing a source:
			// whatever the draft cited and the rewrite dropped is listed
			// after it, still cited.
			missing := missingCitations(draft, cites.Valid)
			if len(missing) > 0 {
				content = restoreCitations(answer, masked, cards, missing)
				reply.Meta.AppendedEvidence = true
			}
			if rewrote || len(missing) > 0 {
				// The stream showed reasoning before the closing tag, or
				// lacks the restored sources: replace it with the answer.
				emit(Event{Type: "reset", Data: nil})
				emit(Event{Type: "token", Data: p.Reverse(content)})
			}
		}
		reply.Model = result.Model
		reply.PromptTokens, reply.CompletionTokens = result.PromptTokens, result.CompletionTokens
	} else {
		emit(Event{Type: "token", Data: p.Reverse(draft)})
	}

	grounded = grounded && len(evidence) > 0
	cleaned, check, appended := copilot.Ground(content, masked, grounded)
	reply.Meta.InvalidCitations = check.Invalid
	reply.Meta.AppendedEvidence = reply.Meta.AppendedEvidence || appended
	reply.Content = p.Reverse(cleaned)
}

// pseudonymiser registers every name a model must not see: asset names,
// and the hostname and local account names of each snapshot this turn
// touched.
func (s *Service) pseudonymiser(ctx context.Context, workspaceID uuid.UUID, snapshots []uuid.UUID) *copilot.Pseudonymiser {
	p := copilot.NewPseudonymiser()
	if assets, err := s.d.Assets.List(ctx, workspaceID); err == nil {
		for _, as := range assets {
			p.AddAsset(as.Name)
		}
	}
	for _, id := range snapshots {
		snap, err := s.d.Assets.GetSnapshot(ctx, workspaceID, id)
		if err != nil {
			continue
		}
		doc, err := asset.ParseDocument(snap.Data)
		if err != nil {
			continue
		}
		p.AddHost(doc.Hostname)
		for _, u := range localUserNames(doc) {
			p.AddUser(u)
		}
	}
	return p
}

func nonce() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Approve records the decision and only then asks the emulation service to
// start the run exactly as proposed. Preflight runs inside Start and can
// still refuse it; the refused run is recorded and linked like any other.
func (s *Service) Approve(ctx context.Context, a Actor, id uuid.UUID, acknowledged bool) (copilot.Approval, *emulation.Run, error) {
	if !s.Enabled() {
		return copilot.Approval{}, nil, ErrDisabled
	}
	if !a.CanApprove {
		return copilot.Approval{}, nil, ErrNotApprover
	}
	ap, err := s.d.Repo.GetApproval(ctx, a.WorkspaceID, id)
	if err != nil {
		return copilot.Approval{}, nil, err
	}
	if err := ap.CanDecide(); err != nil {
		return ap, nil, err
	}
	if !acknowledged {
		return ap, nil, ErrAcknowledgeFirst
	}
	ap, err = s.d.Repo.DecideApproval(ctx, a.WorkspaceID, id, copilot.ApprovalApproved, a.UserID, s.now(), "")
	if err != nil {
		return ap, nil, err
	}
	guids := make([]string, 0, len(ap.Proposal.Tests))
	for _, t := range ap.Proposal.Tests {
		guids = append(guids, t.GUID)
	}
	run, startErr := s.d.Starter.Start(ctx, a.UserID, a.WorkspaceID, a.CanApprove, appemulation.Request{
		TwinID: ap.Proposal.TwinID, ScenarioID: ap.Proposal.ScenarioID, TestGUIDs: guids, Acknowledged: true,
	})
	meta := map[string]any{"twin_id": ap.Proposal.TwinID.String(), "tests": len(guids)}
	var runPtr *emulation.Run
	if run.ID != uuid.Nil {
		runPtr = &run
		meta["run_id"], meta["run_status"] = run.ID.String(), string(run.Status)
		if err := s.d.Repo.SetApprovalRun(ctx, a.WorkspaceID, id, run.ID); err != nil {
			return ap, runPtr, err
		}
		ap.RunID = &run.ID
	}
	if startErr != nil {
		meta["start_error"] = startErr.Error()
	}
	if _, err := s.d.Audit.Record(ctx, a.WorkspaceID, &a.UserID, "copilot.approval.approve", "copilot_approval", id.String(), meta); err != nil {
		return ap, runPtr, err
	}
	if startErr != nil && !errors.Is(startErr, appemulation.ErrPreflightFailed) {
		return ap, runPtr, startErr
	}
	return ap, runPtr, nil
}

// Deny records a refusal; nothing runs.
func (s *Service) Deny(ctx context.Context, a Actor, id uuid.UUID, note string) (copilot.Approval, error) {
	if !s.Enabled() {
		return copilot.Approval{}, ErrDisabled
	}
	if !a.CanApprove {
		return copilot.Approval{}, ErrNotApprover
	}
	note = strings.TrimSpace(note)
	if r := []rune(note); len(r) > 500 {
		note = string(r[:500])
	}
	ap, err := s.d.Repo.DecideApproval(ctx, a.WorkspaceID, id, copilot.ApprovalDenied, a.UserID, s.now(), note)
	if err != nil {
		return ap, err
	}
	if _, err := s.d.Audit.Record(ctx, a.WorkspaceID, &a.UserID, "copilot.approval.deny", "copilot_approval", id.String(), map[string]any{"note": note}); err != nil {
		return ap, err
	}
	return ap, nil
}
