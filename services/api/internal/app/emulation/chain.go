package emulation

import (
	"context"
	"fmt"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// runPhase runs one pass of a run's tests. For a campaign (a run whose
// scenario id names a kill-chain) it runs the ordered chain with fact
// passing; otherwise it runs the flat scenario tests.
func (s *Service) runPhase(ctx context.Context, run emulation.Run, tests []emulation.Test, phase emulation.Phase) []emulation.Execution {
	if cp, ok := s.catalog.Campaign(run.ScenarioID); ok {
		return s.runChain(ctx, run, cp, phase)
	}
	return s.runTests(ctx, run, tests, phase)
}

// runChain executes a campaign's steps in order. Each step is a curated
// test; a fact a step produces is extracted from its own output and
// evidence, type-validated, and passed as a named input of a later step
// (never spliced into a command — docs/adr/0024). A step runs only if the
// facts it needs exist and no earlier step was blocked; when a step is
// blocked, fails, or does not produce a fact the next step needs, the chain
// stops and the remaining steps are recorded as skipped. The per-step
// timeout and the kill switch (ctx) apply to every step. The closing twin
// revert is the caller's, as for any run.
func (s *Service) runChain(ctx context.Context, run emulation.Run, cp emulation.Campaign, phase emulation.Phase) []emulation.Execution {
	bg := context.WithoutCancel(ctx)
	facts := map[string]emulation.Fact{}
	var out []emulation.Execution
	broken := false
	brokenDetail := ""
	anyReal := false

	record := func(e emulation.Execution) {
		e.Phase = phase
		_ = s.runs.AddExecution(bg, run.WorkspaceID, run.ID, e)
		out = append(out, e)
	}

	for _, step := range cp.Steps {
		base, known := s.catalog.Test(step.TestGUID)
		now := s.now()
		stepName := base.Name
		mk := func(o emulation.Outcome, detail string) emulation.Execution {
			return emulation.Execution{
				TestGUID: step.TestGUID, TechniqueID: base.TechniqueID, TestName: stepName,
				RiskTier: base.RiskTier, Outcome: o, Detail: detail, StartedAt: now, FinishedAt: now,
			}
		}
		if ctx.Err() != nil {
			record(mk(emulation.OutcomeSkipped, "run stopped before this step started"))
			continue
		}
		if !known {
			record(mk(emulation.OutcomeError, "this step's test is not in the catalog"))
			broken = true
			continue
		}
		if broken {
			record(mk(emulation.OutcomeSkipped, "the chain stopped at an earlier step"+brokenDetail))
			continue
		}

		// Which needed facts are missing right now.
		missing := ""
		for _, b := range step.Needs {
			if _, ok := facts[b.Fact]; !ok {
				missing = b.Fact
				break
			}
		}
		needs := step.Needs
		if missing != "" {
			if anyReal {
				// An earlier step ran but did not yield the fact this step
				// needs: the chain cannot continue honestly.
				broken = true
				brokenDetail = fmt.Sprintf(" (needed the fact %q, which was not produced)", missing)
				record(mk(emulation.OutcomeSkipped, fmt.Sprintf("needs the fact %q, which an earlier step did not produce; the chain stops here", missing)))
				continue
			}
			// No step has really executed (the fake provider has no VM), so
			// run the step with the test's own catalog defaults.
			needs = nil
		}

		derived, err := emulation.BuildStepTest(base, needs, facts)
		if err != nil {
			broken = true
			record(mk(emulation.OutcomeError, "could not prepare the step: "+err.Error()))
			continue
		}

		tctx, tcancel := context.WithTimeout(ctx, emulation.MaxTestDuration)
		e := s.provider.Execute(tctx, run.TwinID, derived)
		tcancel()
		record(e)

		if e.Outcome == emulation.OutcomeDetected || e.Outcome == emulation.OutcomeLogged || e.Outcome == emulation.OutcomeMissed {
			anyReal = true
			text := emulation.StepText(e)
			for _, p := range step.Produces {
				if f, ok := emulation.ExtractFact(p, text); ok {
					facts[f.Name] = f
				}
			}
		}
		if e.Outcome == emulation.OutcomeBlocked || e.Outcome == emulation.OutcomeError {
			broken = true
			if e.Outcome == emulation.OutcomeBlocked {
				brokenDetail = " (a control blocked it)"
			}
		}
	}
	return out
}

// attachChain computes and attaches the attack-path report for a campaign
// run (nil for an ordinary run), from the campaign definition, the stored
// executions and the fix verification. It is read-only, like backfillFixes.
func (s *Service) attachChain(run *emulation.Run) {
	cp, ok := s.catalog.Campaign(run.ScenarioID)
	if !ok {
		return
	}
	techControls := map[string][]string{}
	for _, c := range compliance.Catalog() {
		for _, t := range c.Techniques {
			techControls[t] = append(techControls[t], c.ID)
		}
	}
	rep := emulation.BuildChainReport(cp, run.Executions, run.Verification, techControls)
	run.Chain = &rep
}
