package baseline

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// Verdict is the go/no-go answer for a baseline.
type Verdict string

const (
	// VerdictPending: the run is still going.
	VerdictPending Verdict = "pending"
	// VerdictGo: nothing the twin could measure got worse.
	VerdictGo Verdict = "go"
	// VerdictNoGo: the baseline broke or weakened something.
	VerdictNoGo Verdict = "no_go"
	// VerdictInconclusive: the twin couldn't measure enough to say.
	VerdictInconclusive Verdict = "inconclusive"
)

// ProblemKind is one way a baseline can break what was working.
type ProblemKind string

const (
	// ProblemProvenFixUndone: a fix an earlier run proved against an
	// attack fails its check once the baseline is applied.
	ProblemProvenFixUndone ProblemKind = "proven_fix_undone"
	// ProblemCheckNowFails: a check that passed on the twin fails after.
	ProblemCheckNowFails ProblemKind = "check_now_fails"
	// ProblemAttackWorse: an attack did better against the twin after.
	ProblemAttackWorse ProblemKind = "attack_worse"
	// ProblemProtectionMissing: an attack an earlier fix stopped still
	// works after the baseline, because the baseline doesn't include
	// that fix. Not a break, but rolling the baseline out alone leaves
	// the attack working.
	ProblemProtectionMissing ProblemKind = "protection_missing"
	// ProblemSettingsRefused: Windows refused some of the settings.
	ProblemSettingsRefused ProblemKind = "settings_refused"
)

// Severity of a problem for the verdict.
type ProblemSeverity string

const (
	SeverityBlocker ProblemSeverity = "blocker"
	SeverityWarning ProblemSeverity = "warning"
)

// Problem is one thing the baseline broke, weakened or left out.
type Problem struct {
	Kind      ProblemKind     `json:"kind"`
	Severity  ProblemSeverity `json:"severity"`
	Title     string          `json:"title"`
	Detail    string          `json:"detail"`
	ControlID string          `json:"control_id,omitempty"`
	TestGUID  string          `json:"test_guid,omitempty"`
}

// ControlDelta is one check before and after the baseline.
type ControlDelta struct {
	ControlID      string `json:"control_id"`
	Title          string `json:"title"`
	Severity       string `json:"severity"`
	Before         string `json:"before"`
	After          string `json:"after"`
	ObservedBefore string `json:"observed_before"`
	ObservedAfter  string `json:"observed_after"`
	Expected       string `json:"expected"`
	// Targeted: the baseline has a setting for this check.
	Targeted bool `json:"targeted"`
	// Effect: improved (fail -> pass), weakened (pass -> fail),
	// changed (the observed value moved, the status did not) or
	// unchanged.
	Effect string `json:"effect"`
	// Proven: an earlier run proved this check's fix against an attack.
	Proven bool `json:"proven"`
}

// AttackDelta is one attack before and after the baseline.
type AttackDelta struct {
	TestGUID    string            `json:"test_guid"`
	TechniqueID string            `json:"technique_id"`
	TestName    string            `json:"test_name"`
	Before      emulation.Outcome `json:"before"`
	After       emulation.Outcome `json:"after"`
	// Effect: improved, worse, same or unclear (an error, skip or
	// not-executed on either side).
	Effect string `json:"effect"`
	// Regression: this test is in the regression pack because it proved
	// an earlier fix; ProvenBy names those fixes and ProvenOutcome is the
	// best result they achieved.
	Regression    bool              `json:"regression"`
	ProvenBy      []string          `json:"proven_by,omitempty"`
	ProvenOutcome emulation.Outcome `json:"proven_outcome,omitempty"`
}

// ProvenFix is one fix an earlier fix-verifying run proved against one
// attack test: the regression pack is made of these tests.
type ProvenFix struct {
	ControlID   string            `json:"control_id"`
	TestGUID    string            `json:"test_guid"`
	TestName    string            `json:"test_name"`
	TechniqueID string            `json:"technique_id"`
	Outcome     emulation.Outcome `json:"outcome"`
	RunID       string            `json:"run_id"`
}

// Report is the result of validating a baseline on a twin.
type Report struct {
	Verdict Verdict  `json:"verdict"`
	Summary string   `json:"summary"`
	Reasons []string `json:"reasons"`
	// Status/Detail mirror how far the run's verification got.
	Status          emulation.VerificationStatus `json:"status"`
	Detail          string                       `json:"detail"`
	ScoreBefore     *float64                     `json:"score_before"`
	ScoreAfter      *float64                     `json:"score_after"`
	SettingsPlanned int                          `json:"settings_planned"`
	SettingsApplied int                          `json:"settings_applied"`
	SettingsRefused int                          `json:"settings_refused"`
	RefusedErrors   []string                     `json:"refused_errors"`
	NotApplied      int                          `json:"not_applied"`
	Controls        []ControlDelta               `json:"controls"`
	Attacks         []AttackDelta                `json:"attacks"`
	Problems        []Problem                    `json:"problems"`
	Proven          []ProvenFix                  `json:"proven"`
	RegressionTests []string                     `json:"regression_tests"`
	ScenarioIDs     []string                     `json:"scenario_ids"`
}

// Pending is the report recorded when a validation starts.
func Pending(plan Plan, proven []ProvenFix, regression, scenarios []string) Report {
	return Report{
		Verdict: VerdictPending, Summary: "The baseline is being applied and tested in the twin.",
		Reasons: []string{}, Status: emulation.VerifyRunning, SettingsPlanned: len(plan.Items),
		RefusedErrors: []string{}, NotApplied: len(plan.NotApplied), Controls: []ControlDelta{}, Attacks: []AttackDelta{},
		Problems: []Problem{}, Proven: nonNil(proven), RegressionTests: nonNilS(regression), ScenarioIDs: nonNilS(scenarios),
	}
}

// Input is what Evaluate compares.
type Input struct {
	Plan         Plan
	Verification emulation.Verification
	// Before/After are the twin's findings without and with the baseline
	// (After is nil if the run never got that far).
	Before, After []compliance.Finding
	Proven        []ProvenFix
	Regression    []string
	Scenarios     []string
}

// Evaluate builds the report. It never infers: a check's "after" comes
// from the collection taken after the baseline, an attack's from its
// second execution, and anything missing makes the verdict inconclusive.
func Evaluate(in Input) Report {
	v := in.Verification
	r := Pending(in.Plan, in.Proven, in.Regression, in.Scenarios)
	r.Status, r.Detail = v.Status, v.Detail
	r.ScoreBefore, r.ScoreAfter = v.ScoreBefore, v.ScoreAfter
	r.SettingsApplied, r.SettingsRefused = v.FixesApplied, v.FixesFailed
	r.RefusedErrors = nonNilS(v.FixErrors)

	targeted := map[string]bool{}
	for _, it := range in.Plan.Items {
		for _, id := range it.Controls {
			targeted[id] = true
		}
	}
	proven := map[string][]ProvenFix{}
	provenTest := map[string][]ProvenFix{}
	for _, p := range in.Proven {
		proven[p.ControlID] = append(proven[p.ControlID], p)
		provenTest[p.TestGUID] = append(provenTest[p.TestGUID], p)
	}
	inPack := map[string]bool{}
	for _, g := range in.Regression {
		inPack[g] = true
	}

	// Checks.
	undone := map[string]bool{}
	if in.After != nil {
		after := map[string]compliance.Finding{}
		for _, f := range in.After {
			after[f.ControlID] = f
		}
		for _, b := range in.Before {
			a, ok := after[b.ControlID]
			if !ok {
				continue
			}
			ob, oa := observed(b.Observed), observed(a.Observed)
			d := ControlDelta{
				ControlID: b.ControlID, Title: b.Title, Severity: string(b.Severity),
				Before: string(b.Status), After: string(a.Status), ObservedBefore: ob, ObservedAfter: oa,
				Expected: a.Expected, Targeted: targeted[b.ControlID], Proven: len(proven[b.ControlID]) > 0, Effect: "unchanged",
			}
			switch {
			case b.Status != compliance.StatusPass && a.Status == compliance.StatusPass:
				d.Effect = "improved"
			case b.Status == compliance.StatusPass && a.Status == compliance.StatusFail:
				d.Effect = "weakened"
			case b.Status != a.Status || ob != oa:
				d.Effect = "changed"
			}
			if d.Effect == "unchanged" && !d.Targeted {
				continue
			}
			r.Controls = append(r.Controls, d)

			switch {
			case d.Proven && a.Status == compliance.StatusFail && (b.Status == compliance.StatusPass || d.Targeted):
				undone[b.ControlID] = true
				p := proven[b.ControlID][0]
				title := fmt.Sprintf("Undoes a proven fix: %s", b.Title)
				if b.Status != compliance.StatusPass {
					title = fmt.Sprintf("Goes against a proven fix: %s", b.Title)
				}
				r.Problems = append(r.Problems, Problem{
					Kind: ProblemProvenFixUndone, Severity: SeverityBlocker, ControlID: b.ControlID,
					Title:  title,
					Detail: fmt.Sprintf("An earlier run proved this fix stops %s %s (%s). With the baseline applied the check fails (%s).", p.TechniqueID, p.TestName, p.Outcome, orNone(oa)),
				})
			case d.Effect == "weakened":
				r.Problems = append(r.Problems, Problem{
					Kind: ProblemCheckNowFails, Severity: SeverityBlocker, ControlID: b.ControlID,
					Title:  fmt.Sprintf("A passing check now fails: %s", b.Title),
					Detail: fmt.Sprintf("Before the baseline: %s. After: %s. Expected: %s.", orNone(ob), orNone(oa), a.Expected),
				})
			}
		}
	}
	sort.SliceStable(r.Controls, func(i, j int) bool { return effectRank[r.Controls[i].Effect] < effectRank[r.Controls[j].Effect] })

	// Attacks.
	conclusive := 0
	for _, t := range v.Tests {
		d := AttackDelta{TestGUID: t.TestGUID, TechniqueID: t.TechniqueID, TestName: t.TestName, Before: t.Before, After: t.After, Regression: inPack[t.TestGUID], Effect: "unclear"}
		rb, okb := rank(t.Before)
		ra, oka := rank(t.After)
		if okb && oka {
			conclusive++
			switch {
			case ra > rb:
				d.Effect = "improved"
			case ra < rb:
				d.Effect = "worse"
			default:
				d.Effect = "same"
			}
		}
		for _, p := range provenTest[t.TestGUID] {
			d.ProvenBy = append(d.ProvenBy, p.ControlID)
			if pr, ok := rank(p.Outcome); ok {
				if cur, ok2 := rank(d.ProvenOutcome); !ok2 || pr > cur {
					d.ProvenOutcome = p.Outcome
				}
			}
		}
		r.Attacks = append(r.Attacks, d)
		if d.Effect == "worse" {
			r.Problems = append(r.Problems, Problem{
				Kind: ProblemAttackWorse, Severity: SeverityBlocker, TestGUID: t.TestGUID,
				Title:  fmt.Sprintf("An attack does better with the baseline: %s %s", t.TechniqueID, t.TestName),
				Detail: fmt.Sprintf("It was %s before the baseline and %s after it.", t.Before, t.After),
			})
			continue
		}
		// A regression test whose proven protection the baseline doesn't
		// deliver (and didn't undo: that is already a blocker above).
		pr, okp := rank(d.ProvenOutcome)
		if d.Regression && okp && oka && ra < pr && !anyUndone(d.ProvenBy, undone) {
			r.Problems = append(r.Problems, Problem{
				Kind: ProblemProtectionMissing, Severity: SeverityWarning, TestGUID: t.TestGUID,
				Title:  fmt.Sprintf("Leaves a proven protection out: %s %s", t.TechniqueID, t.TestName),
				Detail: fmt.Sprintf("The fix %s made this attack %s in an earlier run; with this baseline alone it is %s. Roll the fix out alongside the baseline.", joinIDs(d.ProvenBy), d.ProvenOutcome, t.After),
			})
		}
	}

	if v.FixesFailed > 0 {
		r.Problems = append(r.Problems, Problem{
			Kind: ProblemSettingsRefused, Severity: SeverityWarning,
			Title:  fmt.Sprintf("Windows refused %d of the baseline's settings", v.FixesFailed),
			Detail: "The twin could not apply them, so the result doesn't cover them. They may fail the same way on real machines.",
		})
	}
	sort.SliceStable(r.Problems, func(i, j int) bool {
		return r.Problems[i].Severity == SeverityBlocker && r.Problems[j].Severity != SeverityBlocker
	})

	r.Verdict, r.Summary, r.Reasons = verdict(r, conclusive, len(v.Tests), len(in.Plan.NotApplied))
	return r
}

func verdict(r Report, conclusive, tests, notApplied int) (Verdict, string, []string) {
	reasons := []string{}
	if r.Status == emulation.VerifyRunning {
		return VerdictPending, "The baseline is being applied and tested in the twin.", reasons
	}
	blockers := 0
	for _, p := range r.Problems {
		if p.Severity == SeverityBlocker {
			blockers++
			reasons = append(reasons, p.Title)
		}
	}
	if r.Status != emulation.VerifyCompleted {
		reasons = append(reasons, orNone(r.Detail))
		return VerdictInconclusive, "The twin could not apply and re-test the baseline, so there is no answer yet.", reasons
	}
	if blockers > 0 {
		return VerdictNoGo, fmt.Sprintf("No-go: the baseline broke or weakened %d thing%s the twin could measure.", blockers, plural(blockers)), reasons
	}
	if tests > 0 && conclusive == 0 {
		reasons = append(reasons, "no attack gave a clear result in both passes")
		return VerdictInconclusive, "The checks held, but no attack gave a clear result, so its effect on attacks is unknown.", reasons
	}
	for _, p := range r.Problems {
		reasons = append(reasons, p.Title)
	}
	if notApplied > 0 {
		reasons = append(reasons, fmt.Sprintf("%d entr%s of the file were not applied, so the result doesn't cover them", notApplied, map[bool]string{true: "y", false: "ies"}[notApplied == 1]))
	}
	return VerdictGo, "Go: nothing the twin measured got worse with the baseline applied.", reasons
}

var effectRank = map[string]int{"weakened": 0, "improved": 1, "changed": 2, "unchanged": 3}

var outcomeRank = map[emulation.Outcome]int{emulation.OutcomeMissed: 0, emulation.OutcomeLogged: 1, emulation.OutcomeDetected: 2, emulation.OutcomeBlocked: 3}

func rank(o emulation.Outcome) (int, bool) {
	r, ok := outcomeRank[o]
	return r, ok
}

func anyUndone(ids []string, undone map[string]bool) bool {
	for _, id := range ids {
		if undone[id] {
			return true
		}
	}
	return false
}

// observed renders a finding's observed value compactly for the report.
func observed(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return clip(s, 200)
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return clip(string(raw), 200)
}

func orNone(s string) string {
	if s == "" {
		return "not reported"
	}
	return s
}

func joinIDs(ids []string) string {
	switch len(ids) {
	case 0:
		return "that fixed it"
	case 1:
		return ids[0]
	}
	out := ids[0]
	for _, id := range ids[1 : len(ids)-1] {
		out += ", " + id
	}
	return out + " and " + ids[len(ids)-1]
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func nonNil(p []ProvenFix) []ProvenFix {
	if p == nil {
		return []ProvenFix{}
	}
	return p
}

func nonNilS(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
