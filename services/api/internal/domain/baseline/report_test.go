package baseline

import (
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

func finding(id string, st compliance.Status, observed any) compliance.Finding {
	return compliance.Finding{ControlID: id, Title: id + " title", Severity: compliance.SeverityHigh, Status: st, Observed: observed, Expected: "x"}
}

func planFor(controls ...string) Plan {
	p := Plan{}
	for _, c := range controls {
		p.Items = append(p.Items, Item{Origin: c, Controls: []string{c}})
	}
	return p
}

func kinds(r Report) map[ProblemKind]int {
	out := map[ProblemKind]int{}
	for _, p := range r.Problems {
		out[p.Kind]++
	}
	return out
}

func completed(tests ...emulation.TestChange) emulation.Verification {
	return emulation.Verification{Status: emulation.VerifyCompleted, Tests: tests}
}

func TestEvaluate_Go(t *testing.T) {
	r := Evaluate(Input{
		Plan:         planFor("CD-A"),
		Verification: completed(emulation.TestChange{TestGUID: "t1", Before: emulation.OutcomeMissed, After: emulation.OutcomeBlocked}),
		Before:       []compliance.Finding{finding("CD-A", compliance.StatusFail, 0), finding("CD-B", compliance.StatusPass, 1)},
		After:        []compliance.Finding{finding("CD-A", compliance.StatusPass, 1), finding("CD-B", compliance.StatusPass, 1)},
	})
	if r.Verdict != VerdictGo || len(r.Problems) != 0 {
		t.Fatalf("verdict %s, problems %+v", r.Verdict, r.Problems)
	}
	if len(r.Controls) != 1 || r.Controls[0].Effect != "improved" || r.Controls[0].ObservedBefore != "0" || r.Controls[0].ObservedAfter != "1" {
		t.Fatalf("controls = %+v (an unchanged, untargeted check must be left out)", r.Controls)
	}
	if r.Attacks[0].Effect != "improved" {
		t.Fatalf("attacks = %+v", r.Attacks)
	}
}

func TestEvaluate_NoGo(t *testing.T) {
	proven := []ProvenFix{
		{ControlID: "CD-P", TestGUID: "t1", TestName: "dump", TechniqueID: "T1003", Outcome: emulation.OutcomeBlocked},
		{ControlID: "CD-Q", TestGUID: "t3", TestName: "script", TechniqueID: "T1059.001", Outcome: emulation.OutcomeLogged},
	}
	r := Evaluate(Input{
		Plan: planFor("CD-P"),
		Verification: completed(
			emulation.TestChange{TestGUID: "t1", Before: emulation.OutcomeMissed, After: emulation.OutcomeMissed},
			emulation.TestChange{TestGUID: "t2", Before: emulation.OutcomeDetected, After: emulation.OutcomeMissed, Regressed: true},
			emulation.TestChange{TestGUID: "t3", Before: emulation.OutcomeMissed, After: emulation.OutcomeMissed},
		),
		Before: []compliance.Finding{
			finding("CD-P", compliance.StatusFail, 0), finding("CD-W", compliance.StatusPass, 1), finding("CD-Q", compliance.StatusFail, 0),
		},
		After: []compliance.Finding{
			finding("CD-P", compliance.StatusFail, 0), finding("CD-W", compliance.StatusFail, 0), finding("CD-Q", compliance.StatusFail, 0),
		},
		Proven:     proven,
		Regression: []string{"t1", "t3"},
	})
	k := kinds(r)
	if r.Verdict != VerdictNoGo || k[ProblemProvenFixUndone] != 1 || k[ProblemCheckNowFails] != 1 || k[ProblemAttackWorse] != 1 || k[ProblemProtectionMissing] != 1 {
		t.Fatalf("verdict %s, problems %+v", r.Verdict, r.Problems)
	}
	// t1's proven fix was undone by the baseline itself: that is the
	// blocker, not also a "missing" warning.
	for _, p := range r.Problems {
		if p.Kind == ProblemProtectionMissing && p.TestGUID != "t3" {
			t.Errorf("missing-protection warning on %s", p.TestGUID)
		}
	}
	if r.Problems[len(r.Problems)-1].Severity != SeverityWarning {
		t.Error("blockers must be listed first")
	}
	var t1 AttackDelta
	for _, a := range r.Attacks {
		if a.TestGUID == "t1" {
			t1 = a
		}
	}
	if !t1.Regression || t1.ProvenOutcome != emulation.OutcomeBlocked || len(t1.ProvenBy) != 1 {
		t.Fatalf("t1 = %+v", t1)
	}
}

func TestEvaluate_PassingProvenFixUndone(t *testing.T) {
	r := Evaluate(Input{
		Plan:         planFor(),
		Verification: completed(),
		Before:       []compliance.Finding{finding("CD-P", compliance.StatusPass, 1)},
		After:        []compliance.Finding{finding("CD-P", compliance.StatusFail, 0)},
		Proven:       []ProvenFix{{ControlID: "CD-P", TestGUID: "t1", Outcome: emulation.OutcomeBlocked}},
	})
	k := kinds(r)
	if r.Verdict != VerdictNoGo || k[ProblemProvenFixUndone] != 1 || k[ProblemCheckNowFails] != 0 {
		t.Fatalf("problems %+v", r.Problems)
	}
}

func TestEvaluate_Inconclusive(t *testing.T) {
	r := Evaluate(Input{Plan: planFor("CD-A"), Verification: emulation.Verification{Status: emulation.VerifyUnsupported, Detail: "fake lab"}})
	if r.Verdict != VerdictInconclusive || len(r.Controls) != 0 {
		t.Fatalf("unsupported: %+v", r)
	}
	r = Evaluate(Input{
		Plan:         planFor("CD-A"),
		Verification: completed(emulation.TestChange{TestGUID: "t", Before: emulation.OutcomeError, After: emulation.OutcomeNotExecuted}),
		Before:       []compliance.Finding{finding("CD-A", compliance.StatusFail, 0)},
		After:        []compliance.Finding{finding("CD-A", compliance.StatusPass, 1)},
	})
	if r.Verdict != VerdictInconclusive || r.Attacks[0].Effect != "unclear" {
		t.Fatalf("no clear attack result: %+v", r)
	}
	if r := Evaluate(Input{Verification: emulation.Verification{Status: emulation.VerifyRunning}}); r.Verdict != VerdictPending {
		t.Fatalf("running: %s", r.Verdict)
	}
}

func TestEvaluate_RefusedSettingsAreAWarning(t *testing.T) {
	v := completed()
	v.FixesApplied, v.FixesFailed, v.FixErrors = 3, 1, []string{"access denied"}
	r := Evaluate(Input{Plan: Plan{NotApplied: []Skipped{{}}}, Verification: v, Before: []compliance.Finding{}, After: []compliance.Finding{}})
	if r.Verdict != VerdictGo || kinds(r)[ProblemSettingsRefused] != 1 || len(r.Reasons) != 2 || r.NotApplied != 1 {
		t.Fatalf("%+v", r)
	}
}
