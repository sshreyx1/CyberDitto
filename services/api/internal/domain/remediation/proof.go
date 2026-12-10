package remediation

import (
	"fmt"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// Proof is what a twin showed about one fix before anyone runs it on the
// real machine. A check failing is a reason to fix something; an attack
// that stops working once it is fixed is the evidence that the fix matters.
type Proof string

const (
	// ProofAttack: applied in the twin, its check passed, and an attack it
	// targets was stopped, caught, or no longer went unseen.
	ProofAttack Proof = "attack"
	// ProofTwin: applied in the twin and its check passed, but no attack in
	// the run tests what it protects against (or the attack still worked).
	ProofTwin Proof = "twin"
	// ProofNotEffective: applied in the twin, but its check still failed.
	ProofNotEffective Proof = "not_effective"
	// ProofUntested: no fix-verifying run on a twin of this machine yet.
	ProofUntested Proof = "untested"
)

// proofRank orders the bundle: proven fixes first.
var proofRank = map[Proof]int{ProofAttack: 0, ProofTwin: 1, ProofUntested: 2, ProofNotEffective: 3}

// Evidence is one fix's proof and the attack results behind it.
type Evidence struct {
	Proof   Proof
	Attacks []AttackEffect
}

// AttackEffect is one attack test's outcome before and after the fixes.
type AttackEffect struct {
	TechniqueID string
	TestName    string
	Before      emulation.Outcome
	After       emulation.Outcome
}

func (a AttackEffect) String() string {
	return fmt.Sprintf("%s %s: %s before, %s after", a.TechniqueID, a.TestName, a.Before, a.After)
}

// Verified is the fix-verifying run a bundle's proof comes from.
type Verified struct {
	RunID       string
	TwinID      string
	At          time.Time
	ScoreBefore *float64
	ScoreAfter  *float64
	// Controls maps a control ID to its fix's evidence.
	Controls map[string]Evidence
}

// Options change what Render includes.
type Options struct {
	// Verified is the latest completed fix-verifying run on a twin built
	// from the assessed snapshot, if any.
	Verified *Verified
	// OnlyProven leaves out every automated fix the twin did not confirm
	// (untested or not effective); they are listed as skipped instead.
	OnlyProven bool
}

// EvidenceFrom turns a completed verification into per-fix evidence.
// techniques maps a control ID to its ATT&CK techniques, used to tie the
// attack results to the fixes (runs recorded before fixes were linked).
func EvidenceFrom(v emulation.Verification, techniques map[string][]string) map[string]Evidence {
	out := map[string]Evidence{}
	for _, c := range v.Controls {
		if !c.Automated {
			continue
		}
		if c.After == "pass" {
			out[c.ControlID] = Evidence{Proof: ProofTwin}
		} else {
			out[c.ControlID] = Evidence{Proof: ProofNotEffective}
		}
	}
	tests := append([]emulation.TestChange(nil), v.Tests...)
	emulation.LinkFixes(tests, v.Controls, techniques)
	for _, t := range tests {
		if !t.Improved && !t.NowLogged && !(t.Before == emulation.OutcomeMissed && t.After == emulation.OutcomeLogged) {
			continue
		}
		for _, id := range t.Fixes {
			e := out[id]
			e.Proof = ProofAttack
			e.Attacks = append(e.Attacks, AttackEffect{TechniqueID: t.TechniqueID, TestName: t.TestName, Before: t.Before, After: t.After})
			out[id] = e
		}
	}
	return out
}

// proofOf is a fix's evidence under opts (untested without a run).
func proofOf(opts Options, controlID string) Evidence {
	if opts.Verified == nil {
		return Evidence{Proof: ProofUntested}
	}
	if e, ok := opts.Verified.Controls[controlID]; ok {
		return e
	}
	// The run happened but this fix wasn't tried: the control may have
	// passed on the twin, or been added to the catalog since.
	return Evidence{Proof: ProofUntested}
}

// ProofLabel is the short wording used in the script and the console.
func ProofLabel(p Proof) string {
	switch p {
	case ProofAttack:
		return "proven against an attack in the twin"
	case ProofTwin:
		return "confirmed in the twin (no attack in the run tests it)"
	case ProofNotEffective:
		return "applied in the twin, but its check still failed"
	default:
		return "not tried in a twin yet"
	}
}
