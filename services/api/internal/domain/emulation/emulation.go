// Package emulation holds the attack-emulation domain: catalog tests,
// scenarios, runs, the destructive-test denylist, and the preflight policy
// engine that enforces the lab safety invariants (docs/MASTER_PLAN.md
// §5.12, §6.4). Pure: no I/O. The policy engine here is the final
// authority on whether a run may start — nothing upstream (UI, API, a
// future AI copilot) can override it.
package emulation

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

type RiskTier string

const (
	TierBenign      RiskTier = "benign"
	TierIntrusive   RiskTier = "intrusive"
	TierDestructive RiskTier = "destructive"
)

// Origin says where a test came from. Only catalog tests may run; drafts
// (e.g. AI-proposed tests) are never executable (§6.4 invariant 8).
type Origin string

const (
	OriginCatalog Origin = "catalog"
	OriginDraft   Origin = "draft"
)

type Input struct {
	Description string `json:"description"`
	Type        string `json:"type"`
	Default     string `json:"default"`
}

// Test is one executable catalog entry (an Atomic Red Team test, pinned).
type Test struct {
	GUID              string           `json:"guid"`
	TechniqueID       string           `json:"technique_id"`
	TechniqueName     string           `json:"technique_name"`
	Name              string           `json:"name"`
	Description       string           `json:"description"`
	Executor          string           `json:"executor"` // powershell | command_prompt
	ElevationRequired bool             `json:"elevation_required"`
	Command           string           `json:"command"`
	Cleanup           string           `json:"cleanup,omitempty"`
	Inputs            map[string]Input `json:"inputs,omitempty"`
	RiskTier          RiskTier         `json:"risk_tier"`
	Origin            Origin           `json:"origin"`
	SourcePath        string           `json:"source_path"`
	CurationNote      string           `json:"curation_note,omitempty"`
}

type Scenario struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	TestGUIDs   []string `json:"test_guids"`
}

type RunStatus string

const (
	RunPreflightFailed RunStatus = "preflight_failed"
	RunRunning         RunStatus = "running"
	RunCompleted       RunStatus = "completed"
	RunAborted         RunStatus = "aborted"
	RunFailed          RunStatus = "failed"
)

// Outcome is what happened when a test ran (§4.4 outcome taxonomy).
// NotExecuted is what a provider that cannot really execute anything (the
// fake provider) must report: it never invents a blocked/detected/logged/
// missed outcome (docs/MASTER_PLAN.md §0.4.3, docs/adr/0014).
type Outcome string

const (
	OutcomeBlocked     Outcome = "blocked"
	OutcomeDetected    Outcome = "detected"
	OutcomeLogged      Outcome = "logged"
	OutcomeMissed      Outcome = "missed"
	OutcomeNotExecuted Outcome = "not_executed"
	OutcomeError       Outcome = "error"
	OutcomeSkipped     Outcome = "skipped"
)

type Execution struct {
	TestGUID    string
	TechniqueID string
	TestName    string
	RiskTier    RiskTier
	Outcome     Outcome
	Detail      string
	// Evidence is the JSON-encoded Evidence for a real execution (nil when
	// nothing executed, e.g. the fake provider).
	Evidence   json.RawMessage
	StartedAt  time.Time
	FinishedAt time.Time
	// Phase is "before" (the twin as replicated) or "after" (the same test
	// once the fixes were applied), for runs that verify fixes.
	Phase Phase
}

type Phase string

const (
	PhaseBefore Phase = "before"
	PhaseAfter  Phase = "after"
)

// AuthorisationStatement is what the approver acknowledges for every run
// (§6.4 invariant 4). It is stored verbatim with the run.
const AuthorisationStatement = "I am authorised to run these attack tests against this lab twin, and I understand they execute real attacker techniques inside the isolated lab."

type Run struct {
	ID                     uuid.UUID
	WorkspaceID            uuid.UUID
	TwinID                 uuid.UUID
	ScenarioID             string
	TestGUIDs              []string
	Status                 RunStatus
	Detail                 string
	Preflight              []Check
	CatalogSource          string
	CatalogCommit          string
	Provider               string
	AuthorisedBy           uuid.UUID
	AuthorisationStatement string
	// VerifyFixes asks the run to apply the fixes for the twin's failed
	// controls and run the same tests again; Verification is the result.
	VerifyFixes  bool
	Verification *Verification
	Executions   []Execution
	// Chain is the computed attack-path for a campaign run (nil for an
	// ordinary scenario run). It is derived from the campaign definition and
	// the executions on read, never stored (docs/adr/0027).
	Chain      *ChainReport
	CreatedAt  time.Time
	FinishedAt *time.Time
}

// VerificationStatus is how far proving the fixes got.
type VerificationStatus string

const (
	VerifyRunning     VerificationStatus = "running"
	VerifyCompleted   VerificationStatus = "completed"
	VerifyFailed      VerificationStatus = "failed"
	VerifyUnsupported VerificationStatus = "not_supported"
)

// Verification is the before/after evidence that the fixes work: the
// twin's failed controls, which fixes were applied to it, how each control
// and each attack came out afterwards. Nothing is inferred: every "after"
// comes from a fresh collection and a fresh execution.
type Verification struct {
	Status VerificationStatus `json:"status"`
	Detail string             `json:"detail,omitempty"`
	// ScoreBefore/After are the twin's posture scores from the collections
	// taken before the fixes and after them.
	ScoreBefore *float64 `json:"score_before"`
	ScoreAfter  *float64 `json:"score_after"`
	// FixesApplied counts agent settings Windows accepted; FixErrors
	// samples what it refused.
	FixesApplied int             `json:"fixes_applied"`
	FixesFailed  int             `json:"fixes_failed"`
	FixErrors    []string        `json:"fix_errors,omitempty"`
	Controls     []ControlChange `json:"controls"`
	Tests        []TestChange    `json:"tests"`
}

// ControlChange is one control the twin failed before the fixes.
type ControlChange struct {
	ControlID string `json:"control_id"`
	Title     string `json:"title"`
	Severity  string `json:"severity"`
	// Automated is whether a reviewed fix was applied; manual-only
	// controls are listed so the comparison never hides them.
	Automated bool   `json:"automated"`
	Before    string `json:"before"`
	After     string `json:"after"`
}

// TestChange pairs one test's outcome before and after the fixes.
type TestChange struct {
	TestGUID    string  `json:"test_guid"`
	TechniqueID string  `json:"technique_id"`
	TestName    string  `json:"test_name"`
	Before      Outcome `json:"before"`
	After       Outcome `json:"after"`
	// Improved: the attack got through before (missed or only logged) and
	// is blocked or detected after.
	Improved bool `json:"improved"`
	// Regressed: the opposite, which would mean a fix made things worse.
	Regressed bool `json:"regressed"`
	// NowLogged: missed before, and the twin's own logs recorded it after.
	// It still worked, but it no longer goes unseen.
	NowLogged bool `json:"now_logged"`
	// LoggedBy names the logs that recorded it after the fixes
	// ("process_creation", "script_block"), when NowLogged.
	LoggedBy []string `json:"logged_by,omitempty"`
	// Fixes are the automated fixes applied in this run that target the
	// test's technique (and passed their check afterwards): the changes
	// that could explain a different outcome.
	Fixes []string `json:"fixes"`
}

// outcomeRank orders outcomes from worst (the attack went unnoticed) to
// best (it was stopped). Error, skipped and not executed have no rank.
var outcomeRank = map[Outcome]int{OutcomeMissed: 0, OutcomeLogged: 1, OutcomeDetected: 2, OutcomeBlocked: 3}

// CompareTests pairs before/after executions by test.
func CompareTests(execs []Execution) []TestChange {
	after := map[string]Execution{}
	for _, e := range execs {
		if e.Phase == PhaseAfter {
			after[e.TestGUID] = e
		}
	}
	var out []TestChange
	for _, b := range execs {
		if b.Phase == PhaseAfter {
			continue
		}
		a, ok := after[b.TestGUID]
		if !ok {
			continue
		}
		tc := TestChange{TestGUID: b.TestGUID, TechniqueID: b.TechniqueID, TestName: b.TestName, Before: b.Outcome, After: a.Outcome}
		rb, okb := outcomeRank[b.Outcome]
		ra, oka := outcomeRank[a.Outcome]
		if okb && oka {
			tc.Improved = rb <= 1 && ra >= 2
			tc.Regressed = ra < rb
			tc.NowLogged = b.Outcome == OutcomeMissed && a.Outcome == OutcomeLogged
			if tc.NowLogged {
				tc.LoggedBy = loggedBy(a.Evidence)
			}
		}
		out = append(out, tc)
	}
	return out
}

// RelatedTechnique reports whether two ATT&CK IDs name the same technique,
// or one is the other's parent (T1003 and T1003.002).
func RelatedTechnique(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	return strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

func loggedBy(raw json.RawMessage) []string {
	var ev Evidence
	if len(raw) == 0 || json.Unmarshal(raw, &ev) != nil {
		return nil
	}
	var out []string
	if len(ev.ProcessEvents) > 0 {
		out = append(out, LogProcessCreation)
	}
	if len(ev.ScriptBlockEvents) > 0 {
		out = append(out, LogScriptBlock)
	}
	return out
}

// The logs that can turn a missed attack into a logged one, and the
// controls whose fixes produce each: process-creation auditing (4688), and
// the command line recorded in those events once that policy is on too
// (its fix only applies alongside CD-AUD-001, and only counts here when it
// passed after the fixes); script block logging (4104).
const (
	LogProcessCreation = "process_creation"
	LogScriptBlock     = "script_block"
)

var logControls = map[string][]string{
	LogProcessCreation: {"CD-AUD-001", "CD-AUD-002"},
	LogScriptBlock:     {"CD-LOG-001"},
}

// LinkFixes fills each test's Fixes: the automated fixes that passed their
// check after being applied and whose control targets the test's
// technique. techniques maps a control ID to its ATT&CK techniques.
func LinkFixes(tests []TestChange, controls []ControlChange, techniques map[string][]string) {
	for i := range tests {
		tests[i].Fixes = []string{}
		// A missed attack that is now logged was made visible by the
		// fix that turned that log on, whatever its technique.
		visible := map[string]bool{}
		for _, l := range tests[i].LoggedBy {
			for _, id := range logControls[l] {
				visible[id] = true
			}
		}
		for _, c := range controls {
			if !c.Automated || c.After != "pass" {
				continue
			}
			linked := visible[c.ControlID]
			for _, t := range techniques[c.ControlID] {
				if RelatedTechnique(t, tests[i].TechniqueID) {
					linked = true
					break
				}
			}
			if linked {
				tests[i].Fixes = append(tests[i].Fixes, c.ControlID)
			}
		}
	}
}
