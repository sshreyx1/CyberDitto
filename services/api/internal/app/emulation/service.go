// Package emulation runs catalog attack tests against twins, gated by the
// preflight policy engine (docs/MASTER_PLAN.md §5.12, §6.4).
package emulation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/app/jobs"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

var (
	// ErrPreflightFailed: the run was recorded but did not start; the
	// returned run carries every check and its result.
	ErrPreflightFailed = errors.New("emulation: preflight failed")
	ErrUnknownScenario = errors.New("emulation: unknown scenario")
	ErrNotRunning      = errors.New("emulation: run is not running")
)

type Request struct {
	TwinID     uuid.UUID
	ScenarioID string
	// ScenarioIDs runs several scenarios as one run: their tests are
	// joined (duplicates dropped) and the per-run test limit still holds.
	ScenarioIDs []string
	// CampaignID runs an ordered kill-chain (docs/adr/0027) instead of a
	// flat scenario: the step tests run in order, facts passing between
	// them. A campaign cannot be combined with scenarios.
	CampaignID   string
	TestGUIDs    []string
	Acknowledged bool
	// VerifyFixes: after the tests, apply the reviewed fixes for the
	// twin's failed controls and run the same tests again.
	VerifyFixes bool

	// baseline makes the run a baseline validation (StartBaseline): the
	// fix set is the baseline instead of the twin's own fixes.
	baseline *pendingBaseline
}

type activeRun struct {
	cancel  context.CancelFunc
	aborted bool
	// reason replaces the kill-switch wording when a run is stopped for
	// another reason (its worker shutting down).
	reason string
	done   chan struct{} // closed once the run has finished and been recorded
}

// abortSettleTimeout is how long Abort waits for a cancelled run to finish
// reverting before responding; a slow real revert just means the response
// still says "running" and the final status lands shortly after.
const abortSettleTimeout = 10 * time.Second

type Service struct {
	catalog      ports.AttackCatalog
	runs         ports.RunRepository
	twins        ports.TwinRepository
	provider     ports.LabProvider
	providerName string
	audit        ports.AuditRepository
	now          func() time.Time

	// jobs, when set, makes runs durable queue jobs that any worker can
	// pick up (docs/adr/0019); without it a run executes in this process.
	jobs ports.JobQueue

	// baselines, when set, enables baseline validation (docs/adr/0028).
	baselines ports.BaselineRepository

	mu     sync.Mutex
	active map[uuid.UUID]*activeRun
	wg     sync.WaitGroup
}

// WithJobs sends runs through q instead of executing them in-process.
func (s *Service) WithJobs(q ports.JobQueue) *Service {
	s.jobs = q
	return s
}

func NewService(catalog ports.AttackCatalog, runs ports.RunRepository, twins ports.TwinRepository, provider ports.LabProvider, providerName string, audit ports.AuditRepository) *Service {
	return &Service{
		catalog: catalog, runs: runs, twins: twins, provider: provider, providerName: providerName,
		audit: audit, now: time.Now, active: map[uuid.UUID]*activeRun{},
	}
}

func (s *Service) Catalog() ports.AttackCatalog { return s.catalog }

// Start resolves the request, runs preflight, records the run either way,
// and — only if every check passed — starts executing in the background.
// approver is whether the caller holds the approver capability; RBAC
// already blocks non-approvers at the HTTP layer, and preflight checks it
// again so the policy engine never relies on a caller having done so.
func (s *Service) Start(ctx context.Context, actorID, workspaceID uuid.UUID, approver bool, req Request) (emulation.Run, error) {
	// §6.4 invariant 1: the target is resolved as a twin in this
	// workspace. There is no other kind of target to resolve.
	tw, err := s.twins.Get(ctx, workspaceID, req.TwinID)
	if err != nil {
		return emulation.Run{}, err
	}

	var guids []string
	var scenarioID string
	if req.CampaignID != "" {
		// A kill-chain: the step tests, in order, duplicates kept (a step
		// is a step). It cannot be mixed with scenarios or ad-hoc tests.
		cp, ok := s.catalog.Campaign(req.CampaignID)
		if !ok {
			return emulation.Run{}, ErrUnknownScenario
		}
		guids = cp.TestGUIDs()
		scenarioID = cp.ID
	} else {
		scenarioIDs := dedupe(append(append([]string(nil), req.ScenarioIDs...), req.ScenarioID))
		for _, id := range scenarioIDs {
			if id == "" {
				continue
			}
			sc, ok := s.catalog.Scenario(id)
			if !ok {
				return emulation.Run{}, ErrUnknownScenario
			}
			// Copy: appending to sc.TestGUIDs directly could write into the
			// shared catalog's backing array.
			guids = append(guids, sc.TestGUIDs...)
		}
		guids = dedupe(append(guids, req.TestGUIDs...))
		scenarioID = strings.Join(slices.DeleteFunc(slices.Clone(scenarioIDs), func(id string) bool { return id == "" }), "+")
	}
	if req.baseline != nil {
		scenarioID = strings.TrimSuffix("baseline+"+scenarioID, "+")
	}

	var tests []emulation.Test
	var unknown []string
	for _, g := range guids {
		if t, ok := s.catalog.Test(g); ok {
			tests = append(tests, t)
		} else {
			unknown = append(unknown, g)
		}
	}

	// Isolation is not checked here: proving it boots the twin and waits
	// for its agent, which can take minutes, and the caller should not sit
	// on a spinner for that. The run is recorded with the check pending and
	// settles it as its first step; no test executes unless it passes
	// (execute, settleIsolation). Every other check is decided now.
	catalogOK, catalogDetail := s.catalog.Verified()

	checks, ok := emulation.Preflight(emulation.PreflightInput{
		TwinState: tw.State, IsolationDeferred: true,
		CatalogVerified: catalogOK, CatalogDetail: catalogDetail,
		Tests: tests, UnknownTests: unknown,
		Approver: approver, Acknowledged: req.Acknowledged,
	})

	run := emulation.Run{
		WorkspaceID: workspaceID, TwinID: tw.ID, ScenarioID: scenarioID, TestGUIDs: guids,
		Status: emulation.RunRunning, Preflight: checks,
		CatalogSource: s.catalog.Source(), CatalogCommit: s.catalog.Commit(),
		Provider: s.providerName, AuthorisedBy: actorID, VerifyFixes: req.VerifyFixes,
	}
	if req.Acknowledged {
		run.AuthorisationStatement = emulation.AuthorisationStatement
	}
	if !ok {
		run.Status = emulation.RunPreflightFailed
		run.Detail = "preflight failed; nothing was executed"
	}

	stored, err := s.runs.Create(ctx, run)
	if errors.Is(err, ports.ErrTwinBusy) {
		return emulation.Run{}, err
	}
	if err != nil {
		return emulation.Run{}, fmt.Errorf("emulation: record run: %w", err)
	}
	if !ok {
		now := s.now()
		stored.FinishedAt = &now
		_ = s.runs.Finish(ctx, workspaceID, stored.ID, emulation.RunPreflightFailed, run.Detail, now)
	}
	if req.baseline != nil {
		rep := req.baseline.report
		if !ok {
			rep = baseline.Evaluate(baseline.Input{
				Verification: emulation.Verification{Status: emulation.VerifyFailed, Detail: run.Detail},
				Proven:       rep.Proven, Regression: rep.RegressionTests, Scenarios: rep.ScenarioIDs,
			})
		}
		if err := s.baselines.CreateValidation(ctx, ports.BaselineValidation{RunID: stored.ID, WorkspaceID: workspaceID, BaselineID: req.baseline.id, Report: rep}); err != nil {
			if ok {
				_ = s.runs.Finish(ctx, workspaceID, stored.ID, emulation.RunFailed, "the baseline validation could not be recorded; nothing was executed", s.now())
			}
			return emulation.Run{}, fmt.Errorf("emulation: record baseline validation: %w", err)
		}
	}

	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "emulation.run.create", "emulation_run", stored.ID.String(), map[string]any{
		"twin_id": tw.ID.String(), "scenario_id": scenarioID, "tests": len(guids),
		"status": string(stored.Status), "acknowledged": req.Acknowledged, "catalog_commit": s.catalog.Commit(),
		"baseline_id": baselineID(req),
	}); err != nil {
		return emulation.Run{}, err
	}

	if !ok {
		return stored, ErrPreflightFailed
	}

	if s.jobs != nil {
		if err := s.jobs.Enqueue(ctx, workspaceID, ports.JobEmulationRun, stored.ID, &actorID); err != nil {
			now := s.now()
			_ = s.runs.Finish(ctx, workspaceID, stored.ID, emulation.RunFailed, "the run could not be queued; nothing was executed", now)
			return emulation.Run{}, fmt.Errorf("emulation: queue run: %w", err)
		}
		return stored, nil
	}

	ar, runCtx := s.begin(context.WithoutCancel(ctx), stored)
	s.wg.Add(1)
	go s.execute(runCtx, ar, actorID, stored, tests)
	return stored, nil
}

// begin registers run as active in this process under its time limit.
func (s *Service) begin(parent context.Context, run emulation.Run) (*activeRun, context.Context) {
	limit := emulation.MaxRunDuration
	if run.VerifyFixes {
		limit = emulation.MaxVerifyRunDuration
	}
	runCtx, cancel := context.WithTimeout(parent, limit)
	ar := &activeRun{cancel: cancel, done: make(chan struct{})}
	s.mu.Lock()
	s.active[run.ID] = ar
	s.mu.Unlock()
	return ar, runCtx
}

// RunJob is the jobs.Handler for ports.JobEmulationRun.
type RunJob struct{ S *Service }

// Run executes a queued run. A run no longer "running" (aborted while it
// waited in the queue) is left alone.
func (r RunJob) Run(ctx context.Context, j ports.Job) error {
	s := r.S
	run, err := s.runs.Get(ctx, j.WorkspaceID, j.SubjectID)
	if err != nil {
		return fmt.Errorf("emulation: load run: %w", err)
	}
	if run.Status != emulation.RunRunning {
		return nil
	}
	tests := make([]emulation.Test, 0, len(run.TestGUIDs))
	for _, g := range run.TestGUIDs {
		if t, ok := s.catalog.Test(g); ok {
			tests = append(tests, t)
		}
	}
	actorID := run.AuthorisedBy
	if j.ActorID != nil {
		actorID = *j.ActorID
	}

	// The run keeps its own limit; the job context only carries stop
	// requests (kill switch from any replica, or shutdown).
	ar, runCtx := s.begin(context.WithoutCancel(ctx), run)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
		case <-stop:
			return
		}
		s.mu.Lock()
		ar.aborted = true
		switch context.Cause(ctx) {
		case jobs.ErrCancelRequested:
		case jobs.ErrShuttingDown:
			ar.reason = "aborted: the worker running it shut down; twin reverted"
		default:
			ar.reason = "aborted: the worker lost its claim on the run; twin reverted"
		}
		ar.cancel()
		s.mu.Unlock()
	}()
	s.wg.Add(1)
	s.execute(runCtx, ar, actorID, run, tests)
	return nil
}

// Recover finishes a run whose worker stopped mid-way: the twin is
// reverted and the run marked aborted. Tests are never re-run on their
// own (docs/MASTER_PLAN.md §6.4).
func (r RunJob) Recover(ctx context.Context, j ports.Job) error {
	s := r.S
	run, err := s.runs.Get(ctx, j.WorkspaceID, j.SubjectID)
	if err != nil {
		return fmt.Errorf("emulation: load run: %w", err)
	}
	if run.Status != emulation.RunRunning {
		return nil
	}
	return s.finishOrphan(ctx, run, "aborted: the worker running it stopped; no test was re-run; twin reverted")
}

// finishOrphan reverts the twin of a run no process is executing and
// records it as aborted (or failed, if the revert failed).
func (s *Service) finishOrphan(ctx context.Context, run emulation.Run, detail string) error {
	revertErr := s.provider.Revert(ctx, run.TwinID)
	status := emulation.RunAborted
	if revertErr != nil {
		status, detail = emulation.RunFailed, "aborted, but the revert failed: "+revertErr.Error()
	}
	if err := s.runs.Finish(ctx, run.WorkspaceID, run.ID, status, detail, s.now()); err != nil {
		return err
	}
	_, _ = s.audit.Record(ctx, run.WorkspaceID, nil, "emulation.run.finish", "emulation_run", run.ID.String(), map[string]any{"status": string(status), "detail": detail})
	return nil
}

func (s *Service) execute(ctx context.Context, ar *activeRun, actorID uuid.UUID, run emulation.Run, tests []emulation.Test) {
	defer s.wg.Done()
	defer close(ar.done)
	defer ar.cancel()
	bg := context.WithoutCancel(ctx)

	var v *emulation.Verification
	var before []compliance.Finding
	bl := s.baselineFor(bg, run)

	// Isolation first, before anything touches the twin's tests (§6.4
	// invariant 2). A run that fails it ends as preflight_failed with
	// nothing executed, exactly as if Start had refused it.
	if emulation.IsolationPending(run.Preflight) {
		if !s.settleIsolation(ctx, ar, actorID, run, bl) {
			return
		}
	}

	if run.VerifyFixes {
		v = &emulation.Verification{Status: emulation.VerifyRunning, Detail: "reading the twin's configuration before any change"}
		before = s.assessTwin(ctx, run, v, true)
		s.saveVerification(bg, run, v)
	}

	execs := s.runPhase(ctx, run, tests, emulation.PhaseBefore)

	if v != nil && v.Status == emulation.VerifyRunning {
		if ctx.Err() != nil {
			v.Status, v.Detail = emulation.VerifyFailed, "the run stopped before the fixes could be tried"
		} else {
			if bl != nil {
				execs = append(execs, s.verifyBaseline(ctx, run, tests, before, v, bl)...)
			} else {
				execs = append(execs, s.verifyFixes(ctx, run, tests, before, v)...)
			}
			v.Tests = emulation.CompareTests(execs)
			techniques := map[string][]string{}
			for _, f := range before {
				techniques[f.ControlID] = f.Techniques
			}
			emulation.LinkFixes(v.Tests, v.Controls, techniques)
		}
		s.saveVerification(bg, run, v)
	}
	if bl != nil {
		s.finishBaseline(bg, run, v, before, bl)
	}

	// Every run ends with a revert to the clean snapshot, whatever happened.
	revertCtx, rcancel := context.WithTimeout(bg, 2*time.Minute)
	revertErr := s.provider.Revert(revertCtx, run.TwinID)
	rcancel()

	s.mu.Lock()
	aborted, reason := ar.aborted, ar.reason
	delete(s.active, run.ID)
	s.mu.Unlock()

	status, detail := emulation.RunCompleted, "all tests attempted; twin reverted"
	switch {
	case aborted && reason != "":
		status, detail = emulation.RunAborted, reason
	case aborted:
		status, detail = emulation.RunAborted, "aborted by the kill switch; twin reverted"
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		status, detail = emulation.RunFailed, fmt.Sprintf("exceeded the %s run limit; twin reverted", emulation.MaxRunDuration)
	}
	if revertErr != nil {
		status, detail = emulation.RunFailed, "revert after the run failed: "+revertErr.Error()
	}
	_ = s.runs.Finish(bg, run.WorkspaceID, run.ID, status, detail, s.now())
	_, _ = s.audit.Record(bg, run.WorkspaceID, &actorID, "emulation.run.finish", "emulation_run", run.ID.String(), map[string]any{"status": string(status)})
}

// settleIsolation boots the twin if needed and proves its isolation,
// recording the result on the run's preflight. It returns false, having
// finished the run, when the run must not go on.
func (s *Service) settleIsolation(ctx context.Context, ar *activeRun, actorID uuid.UUID, run emulation.Run, bl *baselineRun) bool {
	bg := context.WithoutCancel(ctx)
	iso, err := s.provider.VerifyIsolation(ctx, run.TwinID)
	if err != nil {
		iso = emulation.IsolationReport{Verified: false, Detail: "isolation check failed: " + err.Error()}
	}
	checks, ok := emulation.SettleIsolation(run.Preflight, iso)
	_ = s.runs.SetPreflight(bg, run.WorkspaceID, run.ID, checks)
	if ok && ctx.Err() == nil {
		return true
	}

	s.mu.Lock()
	aborted, reason := ar.aborted, ar.reason
	delete(s.active, run.ID)
	s.mu.Unlock()

	status, detail := emulation.RunPreflightFailed, "preflight failed: the twin's isolation could not be confirmed; nothing was executed"
	switch {
	case aborted && reason != "":
		status, detail = emulation.RunAborted, reason
	case aborted:
		status, detail = emulation.RunAborted, "aborted by the kill switch before any test ran"
	case ctx.Err() != nil:
		status, detail = emulation.RunFailed, "the run stopped while the twin was starting; nothing was executed"
	}
	if run.VerifyFixes {
		s.saveVerification(bg, run, &emulation.Verification{Status: emulation.VerifyFailed, Detail: detail})
	}
	if bl != nil {
		s.finishBaseline(bg, run, &emulation.Verification{Status: emulation.VerifyFailed, Detail: detail}, nil, bl)
	}
	_ = s.runs.Finish(bg, run.WorkspaceID, run.ID, status, detail, s.now())
	_, _ = s.audit.Record(bg, run.WorkspaceID, &actorID, "emulation.run.finish", "emulation_run", run.ID.String(), map[string]any{"status": string(status), "isolation": iso.Detail})
	return false
}

// runTests executes tests in order, recording each one; tests left when
// the run is stopped are recorded as skipped.
func (s *Service) runTests(ctx context.Context, run emulation.Run, tests []emulation.Test, phase emulation.Phase) []emulation.Execution {
	bg := context.WithoutCancel(ctx)
	var out []emulation.Execution
	for i, t := range tests {
		if ctx.Err() != nil {
			for _, rest := range tests[i:] {
				now := s.now()
				e := emulation.Execution{
					TestGUID: rest.GUID, TechniqueID: rest.TechniqueID, TestName: rest.Name, RiskTier: rest.RiskTier,
					Outcome: emulation.OutcomeSkipped, Detail: "run stopped before this test started",
					StartedAt: now, FinishedAt: now, Phase: phase,
				}
				_ = s.runs.AddExecution(bg, run.WorkspaceID, run.ID, e)
				out = append(out, e)
			}
			break
		}
		tctx, tcancel := context.WithTimeout(ctx, emulation.MaxTestDuration)
		e := s.provider.Execute(tctx, run.TwinID, t)
		tcancel()
		e.Phase = phase
		_ = s.runs.AddExecution(bg, run.WorkspaceID, run.ID, e)
		out = append(out, e)
	}
	return out
}

// assessTwin collects a snapshot inside the twin and evaluates it. It
// records the score on v (before or after) and returns the findings; on
// failure it marks v failed (or unsupported) and returns nil.
func (s *Service) assessTwin(ctx context.Context, run emulation.Run, v *emulation.Verification, isBefore bool) []compliance.Finding {
	doc, err := s.provider.Collect(ctx, run.TwinID)
	switch {
	case errors.Is(err, ports.ErrLabUnsupported):
		v.Status, v.Detail = emulation.VerifyUnsupported, "this lab provider has no real machine, so fixes can't be applied or re-tested; use the QEMU lab"
		return nil
	case err != nil && strings.Contains(err.Error(), "did not answer in time"):
		v.Status, v.Detail = emulation.VerifyFailed, "the twin did not finish reading its own settings in time, so no fix was applied. Windows is often still busy just after the twin starts: run it again and it usually finishes"
		return nil
	case err != nil:
		v.Status, v.Detail = emulation.VerifyFailed, "collecting the twin's configuration failed: "+err.Error()
		return nil
	}
	findings := compliance.Evaluate(compliance.Catalog(), compliance.NewFacts(doc, s.now()))
	score, _ := compliance.Score(findings)
	if isBefore {
		v.ScoreBefore = score
	} else {
		v.ScoreAfter = score
	}
	return findings
}

// verifyFixes reverts the twin to its clean state, applies the reviewed
// fixes for every control it failed, re-assesses it and runs the same
// tests again. It fills v and returns the "after" executions.
func (s *Service) verifyFixes(ctx context.Context, run emulation.Run, tests []emulation.Test, before []compliance.Finding, v *emulation.Verification) []emulation.Execution {
	bg := context.WithoutCancel(ctx)
	templates := remediation.Templates()
	var settings []protocol.Setting
	for _, f := range before {
		if f.Status != compliance.StatusFail {
			continue
		}
		tpl, ok := templates[f.ControlID]
		fix := tpl.TwinSettings()
		cc := emulation.ControlChange{ControlID: f.ControlID, Title: f.Title, Severity: string(f.Severity), Automated: ok && len(fix) > 0, Before: string(f.Status)}
		settings = append(settings, fix...)
		v.Controls = append(v.Controls, cc)
	}
	if len(v.Controls) == 0 {
		v.Status, v.Detail = emulation.VerifyCompleted, "the twin passed every measurable control: there was nothing to fix"
		return nil
	}
	if len(settings) == 0 {
		v.Status, v.Detail = emulation.VerifyCompleted, "none of the failed controls has an automated fix; they are manual steps in the remediation bundle"
		for i := range v.Controls {
			v.Controls[i].After = v.Controls[i].Before
		}
		return nil
	}

	v.Detail = "restoring the twin to its clean state"
	s.saveVerification(bg, run, v)
	rctx, rcancel := context.WithTimeout(ctx, 3*time.Minute)
	err := s.provider.Revert(rctx, run.TwinID)
	rcancel()
	if err != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "restoring the twin before applying the fixes failed: "+err.Error()
		return nil
	}

	v.Detail = fmt.Sprintf("applying %d fix settings to the twin", len(settings))
	s.saveVerification(bg, run, v)
	failed, errs, err := s.provider.ApplyFixes(ctx, run.TwinID, settings)
	if err != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "applying the fixes failed: "+err.Error()
		return nil
	}
	v.FixesApplied, v.FixesFailed, v.FixErrors = len(settings)-failed, failed, errs

	v.Detail = "re-reading the twin's configuration after the fixes"
	s.saveVerification(bg, run, v)
	after := s.assessTwin(ctx, run, v, false)
	if after == nil {
		return nil
	}
	status := map[string]compliance.Status{}
	for _, f := range after {
		status[f.ControlID] = f.Status
	}
	for i := range v.Controls {
		v.Controls[i].After = string(status[v.Controls[i].ControlID])
	}

	// The fixes changed the twin's own configuration, never its network:
	// isolation is still checked again before attacking it a second time.
	iso, err := s.provider.VerifyIsolation(ctx, run.TwinID)
	if err != nil || !iso.Verified {
		v.Status, v.Detail = emulation.VerifyFailed, "isolation could not be re-verified after the fixes; the second pass of tests was not run"
		return nil
	}
	v.Detail = "running the same tests against the fixed twin"
	s.saveVerification(bg, run, v)
	execs := s.runPhase(ctx, run, tests, emulation.PhaseAfter)
	if ctx.Err() != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "the run stopped during the second pass of tests"
		return execs
	}
	fixed := 0
	for _, c := range v.Controls {
		if c.After == string(compliance.StatusPass) {
			fixed++
		}
	}
	v.Status = emulation.VerifyCompleted
	v.Detail = fmt.Sprintf("%d of %d failed controls pass after the fixes", fixed, len(v.Controls))
	return execs
}

func (s *Service) saveVerification(ctx context.Context, run emulation.Run, v *emulation.Verification) {
	_ = s.runs.SetVerification(ctx, run.WorkspaceID, run.ID, *v)
}

// Abort is the kill switch (§6.4 invariant 5): stop the run now and revert
// the twin. A run left "running" by a process that no longer exists (e.g.
// after a restart) is marked aborted and its twin reverted directly.
func (s *Service) Abort(ctx context.Context, actorID, workspaceID, runID uuid.UUID) (emulation.Run, error) {
	run, err := s.runs.Get(ctx, workspaceID, runID)
	if err != nil {
		return emulation.Run{}, err
	}
	if run.Status != emulation.RunRunning {
		return run, ErrNotRunning
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "emulation.run.abort", "emulation_run", runID.String(), nil); err != nil {
		return emulation.Run{}, err
	}

	s.mu.Lock()
	ar, live := s.active[runID]
	if live {
		ar.aborted = true
		ar.cancel()
	}
	s.mu.Unlock()

	switch {
	case live:
		select {
		case <-ar.done:
		case <-time.After(abortSettleTimeout):
		case <-ctx.Done():
		}
	case s.jobs != nil:
		// Another worker may be running it: ask it to stop through the
		// queue and wait for it to finish its revert.
		elsewhere, err := s.jobs.RequestCancel(ctx, workspaceID, ports.JobEmulationRun, runID)
		if err != nil {
			return emulation.Run{}, err
		}
		if elsewhere {
			s.waitStopped(ctx, workspaceID, runID)
			break
		}
		if err := s.finishOrphan(ctx, run, "aborted (no worker was running it); twin reverted"); err != nil {
			return emulation.Run{}, err
		}
	default:
		if err := s.finishOrphan(ctx, run, "aborted (run was orphaned by a restart); twin reverted"); err != nil {
			return emulation.Run{}, err
		}
	}
	return s.runs.Get(ctx, workspaceID, runID)
}

// waitStopped polls until a run another worker is stopping has finished,
// for up to abortSettleTimeout (plus a renewal interval for the worker to
// see the request).
func (s *Service) waitStopped(ctx context.Context, workspaceID, runID uuid.UUID) {
	deadline := time.After(abortSettleTimeout + 30*time.Second)
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-deadline:
			return
		case <-ctx.Done():
			return
		case <-t.C:
			if r, err := s.runs.Get(ctx, workspaceID, runID); err == nil && r.Status != emulation.RunRunning {
				return
			}
		}
	}
}

// Wait blocks until every background run has finished (tests, shutdown).
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) Get(ctx context.Context, workspaceID, id uuid.UUID) (emulation.Run, error) {
	run, err := s.runs.Get(ctx, workspaceID, id)
	backfillFixes(&run)
	s.attachChain(&run)
	return run, err
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID) ([]emulation.Run, error) {
	runs, err := s.runs.List(ctx, workspaceID, 100)
	for i := range runs {
		backfillFixes(&runs[i])
		s.attachChain(&runs[i])
	}
	return runs, err
}

// backfillFixes links each compared attack to the fixes that target it on
// runs recorded before that link was stored, from the control catalog's
// ATT&CK mappings, so every verification reads the same way.
func backfillFixes(run *emulation.Run) {
	v := run.Verification
	if v == nil || len(v.Tests) == 0 {
		return
	}
	for _, t := range v.Tests {
		if t.Fixes != nil {
			return
		}
	}
	techniques := map[string][]string{}
	for _, c := range compliance.Catalog() {
		techniques[c.ID] = c.Techniques
	}
	emulation.LinkFixes(v.Tests, v.Controls, techniques)
}

func baselineID(req Request) string {
	if req.baseline == nil {
		return ""
	}
	return req.baseline.id.String()
}

func dedupe(in []string) []string {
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
