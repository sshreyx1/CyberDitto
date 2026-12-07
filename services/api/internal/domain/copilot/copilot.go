// Package copilot holds the pure rules of Ditto Copilot (docs/MASTER_PLAN.md
// §7, docs/adr/0015): evidence and citations, pseudonymisation of what a
// language model sees, prompt construction with untrusted-data framing,
// the deterministic template narrator, and run-approval records. No I/O.
package copilot

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// Role of a stored message.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Thread is one conversation. Threads are private to the user who
// started them (the app layer filters by user; RLS by workspace).
type Thread struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	UserID      uuid.UUID
	Title       string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// MaxTitleLen bounds a thread title (derived from the first message).
const MaxTitleLen = 80

// MaxMessageLen bounds a user message. Long pasted text isn't a use case
// the router was trained for, and it bounds prompt size.
const MaxMessageLen = 2000

// ErrMessageTooLong / ErrEmptyMessage are input validation errors.
var (
	ErrEmptyMessage   = errors.New("copilot: message is empty")
	ErrMessageTooLong = fmt.Errorf("copilot: message is longer than %d characters", MaxMessageLen)
)

// TitleFrom derives a thread title from its first message.
func TitleFrom(text string) string {
	r := []rune(text)
	if len(r) > MaxTitleLen {
		return string(r[:MaxTitleLen-1]) + "…"
	}
	return string(r)
}

// Message is a stored turn. Assistant messages carry everything needed to
// audit how the answer was produced: intent, evidence, tool trace, model
// and token counts (docs/MASTER_PLAN.md §7.4 "Auditability").
type Message struct {
	ID               uuid.UUID
	WorkspaceID      uuid.UUID
	ThreadID         uuid.UUID
	Role             Role
	Content          string
	Intent           string
	Confidence       float64
	Evidence         []Evidence
	ToolTrace        []ToolCall
	Model            string
	PromptTokens     int
	CompletionTokens int
	Meta             Meta
	CreatedAt        time.Time
}

// Meta is per-answer bookkeeping shown in the UI's trace panel.
type Meta struct {
	Narrator           string   `json:"narrator"` // "llm" | "template" | "refusal" | "fixed"
	FallbackReason     string   `json:"fallback_reason,omitempty"`
	InvalidCitations   []string `json:"invalid_citations,omitempty"`
	AppendedEvidence   bool     `json:"appended_evidence,omitempty"`
	Clarify            bool     `json:"clarify,omitempty"`
	SafetyRule         string   `json:"safety_rule,omitempty"`
	PredictedIntent    string   `json:"predicted_intent,omitempty"`
	ApprovalID         string   `json:"approval_id,omitempty"`
	ToolCallsTruncated bool     `json:"tool_calls_truncated,omitempty"`
}

// ToolCall records one read-only tool invocation in a turn.
type ToolCall struct {
	Name       string            `json:"name"`
	Args       map[string]string `json:"args,omitempty"`
	OK         bool              `json:"ok"`
	Error      string            `json:"error,omitempty"`
	Evidence   []string          `json:"evidence,omitempty"`
	DurationMS int64             `json:"duration_ms"`
}

// ApprovalStatus of a proposed run.
type ApprovalStatus string

const (
	ApprovalPending  ApprovalStatus = "pending"
	ApprovalApproved ApprovalStatus = "approved"
	ApprovalDenied   ApprovalStatus = "denied"
)

// ProposedTest is one catalog test in a proposal, copied from the catalog
// (never from model output) so the approval card shows what would run.
type ProposedTest struct {
	GUID        string             `json:"guid"`
	Name        string             `json:"name"`
	TechniqueID string             `json:"technique_id"`
	RiskTier    emulation.RiskTier `json:"risk_tier"`
	Executor    string             `json:"executor"`
	Command     string             `json:"command"`
}

// RunProposal is what an approver approves: a twin and catalog tests.
type RunProposal struct {
	TwinID       uuid.UUID      `json:"twin_id"`
	TwinState    string         `json:"twin_state"`
	ScenarioID   string         `json:"scenario_id,omitempty"`
	ScenarioName string         `json:"scenario_name,omitempty"`
	Tests        []ProposedTest `json:"tests"`
	Rationale    string         `json:"rationale"`
}

// Approval is a pending/decided request to start a run. Creating one never
// starts anything; only an approver's explicit decision does, and then the
// emulation service's preflight is still the final authority.
type Approval struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ThreadID    uuid.UUID
	MessageID   uuid.UUID
	RequestedBy uuid.UUID
	Status      ApprovalStatus
	Proposal    RunProposal
	DecidedBy   *uuid.UUID
	DecidedAt   *time.Time
	RunID       *uuid.UUID
	Note        string
	CreatedAt   time.Time
}

// Approval errors.
var (
	ErrNotPending      = errors.New("copilot: approval is not pending")
	ErrInvalidProposal = errors.New("copilot: invalid run proposal")
)

// ValidateProposal checks a proposal is something preflight could accept
// at all. It is a convenience check, not the authority: preflight runs
// again, fully, when the approval is acted on.
func ValidateProposal(p RunProposal) error {
	if p.TwinID == uuid.Nil {
		return fmt.Errorf("%w: no twin", ErrInvalidProposal)
	}
	if len(p.Tests) == 0 {
		return fmt.Errorf("%w: no tests", ErrInvalidProposal)
	}
	if len(p.Tests) > emulation.MaxTestsPerRun {
		return fmt.Errorf("%w: %d tests exceeds the per-run limit of %d", ErrInvalidProposal, len(p.Tests), emulation.MaxTestsPerRun)
	}
	for _, t := range p.Tests {
		if t.RiskTier != emulation.TierBenign && t.RiskTier != emulation.TierIntrusive {
			return fmt.Errorf("%w: test %s has tier %q", ErrInvalidProposal, t.GUID, t.RiskTier)
		}
	}
	return nil
}

// CanDecide reports whether an approval can still be approved or denied.
func (a Approval) CanDecide() error {
	if a.Status != ApprovalPending {
		return fmt.Errorf("%w (status %s)", ErrNotPending, a.Status)
	}
	return nil
}
