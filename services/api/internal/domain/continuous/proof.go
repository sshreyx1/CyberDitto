package continuous

import (
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// ProvingTest is a catalog test that showed a fix working: after the fix
// the attack was stopped, raised an alert or got recorded.
type ProvingTest struct {
	GUID        string            `json:"guid"`
	Name        string            `json:"name"`
	TechniqueID string            `json:"technique_id"`
	After       emulation.Outcome `json:"after"`
}

// FixCheck is the newest completed verification that re-ran any of a
// fix's proving tests, and whether the fix held up in it.
type FixCheck struct {
	RunID uuid.UUID `json:"run_id"`
	At    time.Time `json:"at"`
	Held  bool      `json:"held"`
}

// ProvenFix is what a machine's twins proved about the fix for one
// setting, the same rule the console's drift panel uses (lib/drift.ts).
type ProvenFix struct {
	ControlID string `json:"control_id"`
	Title     string `json:"title"`
	// Proof is "attack" when an attack was stopped, caught or recorded
	// after the fix, "twin" when only the twin's own check passed.
	Proof string        `json:"proof"`
	Tests []ProvingTest `json:"tests"`
	// FirstProvedAt and LastValidatedAt bracket the runs that proved it.
	FirstProvedAt    time.Time `json:"first_proved_at"`
	LastValidatedAt  time.Time `json:"last_validated_at"`
	LastValidatedRun uuid.UUID `json:"last_validated_run"`
	LastCheck        *FixCheck `json:"last_check"`
}

// Retestable reports whether the fix has tests that can re-prove it.
func (p ProvenFix) Retestable() bool { return len(p.Tests) > 0 }

// TestGUIDs are the fix's proving tests.
func (p ProvenFix) TestGUIDs() []string {
	out := make([]string, 0, len(p.Tests))
	for _, t := range p.Tests {
		out = append(out, t.GUID)
	}
	return out
}

var stopped = []emulation.Outcome{emulation.OutcomeBlocked, emulation.OutcomeDetected, emulation.OutcomeLogged}

func runTime(r emulation.Run) time.Time {
	if r.FinishedAt != nil {
		return *r.FinishedAt
	}
	return r.CreatedAt
}

// provedIn returns what one run proved: control -> proving tests (empty
// for a twin-only proof), and each control's title.
func provedIn(r emulation.Run) (map[string][]ProvingTest, map[string]string) {
	v := r.Verification
	if v == nil || v.Status != emulation.VerifyCompleted {
		return nil, nil
	}
	proved := map[string][]ProvingTest{}
	titles := map[string]string{}
	for _, c := range v.Controls {
		titles[c.ControlID] = c.Title
	}
	for _, t := range v.Tests {
		if !(t.Improved || t.NowLogged) || !slices.Contains(stopped, t.After) {
			continue
		}
		for _, c := range t.Fixes {
			proved[c] = append(proved[c], ProvingTest{GUID: t.TestGUID, Name: t.TestName, TechniqueID: t.TechniqueID, After: t.After})
		}
	}
	for _, c := range v.Controls {
		if c.Automated && c.Before == string(compliance.StatusFail) && c.After == string(compliance.StatusPass) {
			if _, ok := proved[c.ControlID]; !ok {
				proved[c.ControlID] = nil
			}
		}
	}
	return proved, titles
}

// ProvenFixes is every fix proved by the given runs (the caller passes
// only runs on the machine's own twins), sorted by control ID.
func ProvenFixes(runs []emulation.Run) []ProvenFix {
	ordered := slices.Clone(runs)
	sort.SliceStable(ordered, func(i, j int) bool { return runTime(ordered[i]).After(runTime(ordered[j])) })

	byControl := map[string]*ProvenFix{}
	for _, r := range ordered { // newest first
		proved, titles := provedIn(r)
		at := runTime(r)
		for control, tests := range proved {
			p := byControl[control]
			if p == nil {
				p = &ProvenFix{ControlID: control, Title: titles[control], Proof: "twin", LastValidatedAt: at, LastValidatedRun: r.ID}
				byControl[control] = p
			}
			p.FirstProvedAt = at
			if p.Title == "" {
				p.Title = titles[control]
			}
			for _, t := range tests {
				p.Proof = "attack"
				if !slices.ContainsFunc(p.Tests, func(x ProvingTest) bool { return x.GUID == t.GUID }) {
					p.Tests = append(p.Tests, t)
				}
			}
		}
	}

	// The newest completed verification that re-ran any proving test.
	for _, p := range byControl {
		if !p.Retestable() {
			continue
		}
		guids := p.TestGUIDs()
		for _, r := range ordered {
			if r.Verification == nil || r.Verification.Status != emulation.VerifyCompleted {
				continue
			}
			if !slices.ContainsFunc(r.Verification.Tests, func(t emulation.TestChange) bool { return slices.Contains(guids, t.TestGUID) }) {
				continue
			}
			proved, _ := provedIn(r)
			_, held := proved[p.ControlID]
			p.LastCheck = &FixCheck{RunID: r.ID, At: runTime(r), Held: held}
			break
		}
	}

	out := make([]ProvenFix, 0, len(byControl))
	for _, p := range byControl {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ControlID < out[j].ControlID })
	return out
}

// Undone returns the proven fixes among the controls that went from pass
// to fail between two scans, in the order of `changes`.
func Undone(changes []compliance.Change, proven []ProvenFix) []ProvenFix {
	var out []ProvenFix
	for _, c := range changes {
		if c.Direction() != "regressed" {
			continue
		}
		for _, p := range proven {
			if p.ControlID == c.ControlID {
				out = append(out, p)
			}
		}
	}
	return out
}

// Regressed counts the controls that went from pass to fail.
func Regressed(changes []compliance.Change) int {
	n := 0
	for _, c := range changes {
		if c.Direction() == "regressed" {
			n++
		}
	}
	return n
}

// ProvingTestsFor is the union of the proving tests of the named fixes, in
// a stable order.
func ProvingTestsFor(proven []ProvenFix, controls []string) []string {
	var out []string
	for _, p := range proven {
		if !slices.Contains(controls, p.ControlID) {
			continue
		}
		for _, g := range p.TestGUIDs() {
			if !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
	}
	return out
}
