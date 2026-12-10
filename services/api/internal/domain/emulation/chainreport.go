package emulation

import (
	"encoding/json"
	"strings"
)

// FactValue is a fact as shown on the attack-path view: a produced fact, or a
// fact consumed into a named input of a step.
type FactValue struct {
	Name  string   `json:"name"`
	Type  FactType `json:"type"`
	Value string   `json:"value"`
	Input string   `json:"input,omitempty"` // set when the fact was consumed into this input
}

// ChainStepReport is one step on the attack-path view.
type ChainStepReport struct {
	Index        int     `json:"index"`
	TestGUID     string  `json:"test_guid"`
	TestName     string  `json:"test_name"`
	TechniqueID  string  `json:"technique_id"`
	Tactic       string  `json:"tactic"`
	Outcome      Outcome `json:"outcome"`
	AfterOutcome Outcome `json:"after_outcome,omitempty"` // in a verify run, the same step after the fixes
	// Reached is false for a step the chain never got to (an earlier step
	// broke it), shown as skipped.
	Reached  bool        `json:"reached"`
	Consumed []FactValue `json:"consumed"`
	Produced []FactValue `json:"produced"`
	// BrokeHere marks the step where the chain stopped.
	BrokeHere bool `json:"broke_here"`
	// CreditedControls are the controls whose technique this (broken) step
	// uses: the ones that could break the chain here. In a verify run, those
	// that passed afterwards are credited with having broken it.
	CreditedControls []string `json:"credited_controls,omitempty"`
}

// ChainReport is the computed attack-path for a campaign run: the steps in
// order, the facts passed between them, and where the chain broke.
type ChainReport struct {
	CampaignID  string            `json:"campaign_id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Steps       []ChainStepReport `json:"steps"`
	// BrokeAtStep is the 1-based step where the chain stopped, or 0 if it ran
	// to the end.
	BrokeAtStep int    `json:"broke_at_step"`
	BrokeReason string `json:"broke_reason,omitempty"`
	Completed   bool   `json:"completed"`
}

// stepText concatenates a step's output and evidence into the text that fact
// patterns are matched against: stdout, stderr, and the command lines of the
// process-creation events captured for the step.
func StepText(e Execution) string {
	var b strings.Builder
	b.WriteString(e.Detail)
	b.WriteByte('\n')
	if len(e.Evidence) > 0 {
		var ev Evidence
		if json.Unmarshal(e.Evidence, &ev) == nil {
			b.WriteString(ev.Stdout)
			b.WriteByte('\n')
			b.WriteString(ev.Stderr)
			b.WriteByte('\n')
			for _, pe := range ev.ProcessEvents {
				b.WriteString(pe.Summary)
				b.WriteByte('\n')
			}
		}
	}
	return b.String()
}

// ranOutcome reports whether an outcome means the step's command actually
// ran (so it can produce facts and the chain may continue). Blocked, error,
// skipped and not-executed do not continue a real chain.
func ranOutcome(o Outcome) bool {
	return o == OutcomeDetected || o == OutcomeLogged || o == OutcomeMissed
}

// BuildChainReport recomputes the attack-path from the campaign definition
// and the run's before-phase executions. Facts are re-extracted from each
// step's stored output and evidence, so the report always matches what the
// chain did. techControls maps an ATT&CK technique to the control IDs that
// make it harder; verification (when present) says which of those passed
// after the fixes, to credit the control that would break the chain.
func BuildChainReport(c Campaign, execs []Execution, v *Verification, techControls map[string][]string) ChainReport {
	before := map[string]Execution{}
	after := map[string]Execution{}
	for _, e := range execs {
		if e.Phase == PhaseAfter {
			after[e.TestGUID] = e
		} else {
			if _, seen := before[e.TestGUID]; !seen {
				before[e.TestGUID] = e
			}
		}
	}
	passed := map[string]bool{}
	if v != nil {
		for _, cc := range v.Controls {
			if cc.After == "pass" {
				passed[cc.ControlID] = true
			}
		}
	}

	rep := ChainReport{CampaignID: c.ID, Name: c.Name, Description: c.Description}
	facts := map[string]Fact{}
	broken := false
	anyReal := false

	for i, step := range c.Steps {
		e, hasExec := before[step.TestGUID]
		sr := ChainStepReport{
			Index: i + 1, TestGUID: step.TestGUID, TestName: e.TestName,
			TechniqueID: e.TechniqueID, Tactic: step.Tactic,
			Outcome: e.Outcome, Consumed: []FactValue{}, Produced: []FactValue{},
		}
		if a, ok := after[step.TestGUID]; ok {
			sr.AfterOutcome = a.Outcome
		}

		// Which facts this step consumed (what was available when it ran).
		missing := false
		for _, b := range step.Needs {
			if f, ok := facts[b.Fact]; ok {
				sr.Consumed = append(sr.Consumed, FactValue{Name: f.Name, Type: f.Type, Value: f.Value, Input: b.Input})
			} else {
				missing = true
			}
		}

		sr.Reached = hasExec && e.Outcome != OutcomeSkipped
		if broken || !sr.Reached {
			sr.Reached = false
			rep.Steps = append(rep.Steps, sr)
			continue
		}

		if ranOutcome(e.Outcome) || e.Outcome == OutcomeNotExecuted {
			anyReal = anyReal || e.Outcome != OutcomeNotExecuted
			text := StepText(e)
			for _, p := range step.Produces {
				if f, ok := ExtractFact(p, text); ok {
					facts[f.Name] = f
					sr.Produced = append(sr.Produced, FactValue{Name: f.Name, Type: f.Type, Value: f.Value})
				}
			}
		}

		// Decide whether the chain continues past this step.
		switch {
		case e.Outcome == OutcomeBlocked || e.Outcome == OutcomeError:
			broken = true
			sr.BrokeHere = true
			rep.BrokeAtStep = i + 1
			if e.Outcome == OutcomeBlocked {
				rep.BrokeReason = "a control on the twin blocked this step"
			} else {
				rep.BrokeReason = "this step failed to run, so the chain could not continue"
			}
			sr.CreditedControls = creditControls(step.TechniqueOf(e), techControls, passed)
		default:
			// The step ran. If the next step needs a fact this one did not
			// produce, the chain stops here for lack of a prerequisite.
			if next := nextNeeds(c.Steps, i+1); len(next) > 0 && anyReal {
				for _, fn := range next {
					if _, ok := facts[fn]; !ok {
						broken = true
						sr.BrokeHere = true
						rep.BrokeAtStep = i + 1
						rep.BrokeReason = "this step did not produce the fact the next step needs, so the chain could not continue"
						break
					}
				}
			}
			_ = missing
		}
		rep.Steps = append(rep.Steps, sr)
	}

	rep.Completed = !broken && anyReal
	return rep
}

// TechniqueOf returns the technique of the step as recorded on its execution.
func (s CampaignStep) TechniqueOf(e Execution) string { return e.TechniqueID }

// nextNeeds returns the fact names the step at index i needs (if any).
func nextNeeds(steps []CampaignStep, i int) []string {
	if i >= len(steps) {
		return nil
	}
	var out []string
	for _, b := range steps[i].Needs {
		out = append(out, b.Fact)
	}
	return out
}

func creditControls(technique string, techControls map[string][]string, passed map[string]bool) []string {
	var out []string
	for _, id := range techControls[technique] {
		out = append(out, id)
	}
	// Parent/child technique matches too (T1003 covers T1003.001).
	for tech, ids := range techControls {
		if tech == technique {
			continue
		}
		if RelatedTechnique(tech, technique) {
			out = append(out, ids...)
		}
	}
	return dedupeStrings(out)
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
