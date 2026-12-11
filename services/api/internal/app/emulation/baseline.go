package emulation

// Validating a proposed baseline in a twin (docs/adr/0028): the run is a
// fix-verifying run whose fix set is the baseline instead of the reviewed
// fixes for the twin's failed controls, and whose tests are the
// regression pack (the attacks that proved earlier fixes) plus any chosen
// scenarios. Everything else (preflight, approver acknowledgement, kill
// switch, time limit, revert) is the run machinery's own.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

var (
	// ErrBaselinesUnavailable: this server was started without a baseline
	// store.
	ErrBaselinesUnavailable = errors.New("emulation: baseline validation is not available")
	// ErrBaselineNotRunnable: an uploaded baseline nobody has approved.
	ErrBaselineNotRunnable = errors.New("emulation: an approver must approve this baseline before it is applied to a twin")
	// ErrNothingToTest: no scenario was chosen and no earlier run proved a
	// fix, so there would be no attacks to compare.
	ErrNothingToTest = errors.New("emulation: choose at least one scenario: no earlier run proved a fix on this twin's machine, so there is no regression pack yet")
	// ErrNotApprover: approving needs the approver capability.
	ErrNotApprover = errors.New("emulation: only an approver can approve a baseline")
	// ErrBadBaselineName: the name is empty, too long or has control
	// characters.
	ErrBadBaselineName = errors.New("emulation: give the baseline a name of up to 120 characters")
)

// EmptyPlanError: the upload parsed, but none of its entries can be
// applied. The plan says why for each.
type EmptyPlanError struct{ Plan baseline.Plan }

func (e *EmptyPlanError) Error() string {
	return "emulation: nothing in this baseline can be applied to a twin"
}

// WithBaselines enables baseline validation.
func (s *Service) WithBaselines(r ports.BaselineRepository) *Service {
	s.baselines = r
	return s
}

// CreateBaselineRequest is either a template selection (ControlIDs) or an
// upload (Filename and Content).
type CreateBaselineRequest struct {
	Name       string
	ControlIDs []string
	Upload     bool
	Filename   string
	Content    []byte
}

// CreateBaseline parses and checks a proposed baseline and stores it. A
// template selection is ready to test; an upload waits for an approver.
func (s *Service) CreateBaseline(ctx context.Context, actorID, workspaceID uuid.UUID, req CreateBaselineRequest) (baseline.Baseline, error) {
	if s.baselines == nil {
		return baseline.Baseline{}, ErrBaselinesUnavailable
	}
	b := baseline.Baseline{WorkspaceID: workspaceID, CreatedBy: actorID}
	name := strings.TrimSpace(req.Name)
	if req.Upload {
		parsed, err := baseline.Parse(req.Filename, req.Content)
		if err != nil {
			return baseline.Baseline{}, err
		}
		if len(parsed.Plan.Items) == 0 {
			return baseline.Baseline{}, &EmptyPlanError{Plan: parsed.Plan}
		}
		sum := sha256.Sum256(req.Content)
		b.Source, b.Plan, b.SHA256, b.Status = baseline.SourceUpload, parsed.Plan, hex.EncodeToString(sum[:]), baseline.StatusPendingApproval
		b.Filename = safeFilename(req.Filename)
		if name == "" {
			name = parsed.Name
		}
		if name == "" {
			name = b.Filename
		}
	} else {
		plan, sum, err := baseline.FromTemplates(req.ControlIDs)
		if err != nil {
			return baseline.Baseline{}, err
		}
		b.Source, b.Plan, b.SHA256, b.Status = baseline.SourceTemplates, plan, sum, baseline.StatusReady
		if name == "" {
			name = fmt.Sprintf("%d CyberDitto fixes", len(req.ControlIDs))
		}
	}
	if !validName(name) {
		return baseline.Baseline{}, ErrBadBaselineName
	}
	b.Name = name
	stored, err := s.baselines.Create(ctx, b)
	if err != nil {
		return baseline.Baseline{}, fmt.Errorf("emulation: store baseline: %w", err)
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "baseline.create", "baseline", stored.ID.String(), map[string]any{
		"source": string(stored.Source), "format": string(stored.Plan.Format), "sha256": stored.SHA256,
		"settings": len(stored.Plan.Items), "not_applied": len(stored.Plan.NotApplied), "status": string(stored.Status),
	}); err != nil {
		return baseline.Baseline{}, err
	}
	return stored, nil
}

// ApproveBaseline records an approver's go-ahead to apply an uploaded
// baseline to twins. sha256 must name the stored file, so the approval
// covers exactly what the approver reviewed.
func (s *Service) ApproveBaseline(ctx context.Context, actorID, workspaceID uuid.UUID, approver bool, id uuid.UUID, sha string) (baseline.Baseline, error) {
	if s.baselines == nil {
		return baseline.Baseline{}, ErrBaselinesUnavailable
	}
	if !approver {
		return baseline.Baseline{}, ErrNotApprover
	}
	b, err := s.baselines.Approve(ctx, workspaceID, id, actorID, strings.ToLower(strings.TrimSpace(sha)), s.now())
	if err != nil {
		return baseline.Baseline{}, err
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "baseline.approve", "baseline", id.String(), map[string]any{"sha256": b.SHA256}); err != nil {
		return baseline.Baseline{}, err
	}
	return b, nil
}

func (s *Service) GetBaseline(ctx context.Context, workspaceID, id uuid.UUID) (baseline.Baseline, error) {
	if s.baselines == nil {
		return baseline.Baseline{}, ErrBaselinesUnavailable
	}
	return s.baselines.Get(ctx, workspaceID, id)
}

func (s *Service) ListBaselines(ctx context.Context, workspaceID uuid.UUID) ([]baseline.Baseline, error) {
	if s.baselines == nil {
		return nil, ErrBaselinesUnavailable
	}
	return s.baselines.List(ctx, workspaceID, 100)
}

// BaselineRunRequest starts a validation.
type BaselineRunRequest struct {
	TwinID       uuid.UUID
	BaselineID   uuid.UUID
	ScenarioIDs  []string
	Acknowledged bool
}

// pendingBaseline rides on a Request so Start records the validation in
// the same step as the run, before anything executes it.
type pendingBaseline struct {
	id     uuid.UUID
	report baseline.Report
}

// StartBaseline applies a baseline to a twin through a normal run: the
// same preflight, approver acknowledgement, limits and kill switch.
func (s *Service) StartBaseline(ctx context.Context, actorID, workspaceID uuid.UUID, approver bool, req BaselineRunRequest) (emulation.Run, error) {
	if s.baselines == nil {
		return emulation.Run{}, ErrBaselinesUnavailable
	}
	b, err := s.baselines.Get(ctx, workspaceID, req.BaselineID)
	if err != nil {
		return emulation.Run{}, err
	}
	if !b.Status.Runnable() {
		return emulation.Run{}, ErrBaselineNotRunnable
	}
	tw, err := s.twins.Get(ctx, workspaceID, req.TwinID)
	if err != nil {
		return emulation.Run{}, err
	}
	proven, pack, err := s.regressionPack(ctx, workspaceID, tw.SnapshotID)
	if err != nil {
		return emulation.Run{}, err
	}
	var nonEmpty []string
	for _, id := range dedupe(req.ScenarioIDs) {
		if id != "" {
			nonEmpty = append(nonEmpty, id)
		}
	}
	// The newest proofs come first; preflight still holds the whole run
	// to the per-run test limit.
	if len(pack) > emulation.MaxTestsPerRun {
		pack = pack[:emulation.MaxTestsPerRun]
	}
	if len(pack) == 0 && len(nonEmpty) == 0 {
		return emulation.Run{}, ErrNothingToTest
	}
	return s.Start(ctx, actorID, workspaceID, approver, Request{
		TwinID: tw.ID, ScenarioIDs: nonEmpty, TestGUIDs: pack, Acknowledged: req.Acknowledged, VerifyFixes: true,
		baseline: &pendingBaseline{id: b.ID, report: baseline.Pending(b.Plan, proven, pack, nonEmpty)},
	})
}

// RegressionPack is what a baseline test on this twin always re-runs:
// the attack tests that proved earlier fixes on its machine (capped at the
// per-run limit, newest proof first) and the fixes they proved. The
// console uses it to say how many attacks will run before anything starts.
func (s *Service) RegressionPack(ctx context.Context, workspaceID, twinID uuid.UUID) ([]baseline.ProvenFix, []string, error) {
	if s.baselines == nil {
		return nil, nil, ErrBaselinesUnavailable
	}
	tw, err := s.twins.Get(ctx, workspaceID, twinID)
	if err != nil {
		return nil, nil, err
	}
	proven, pack, err := s.regressionPack(ctx, workspaceID, tw.SnapshotID)
	if err != nil {
		return nil, nil, err
	}
	if len(pack) > emulation.MaxTestsPerRun {
		pack = pack[:emulation.MaxTestsPerRun]
	}
	return proven, pack, nil
}

// regressionPack is every attack test that proved a fix in an earlier
// fix-verifying run on a twin of the same snapshot (newest run first),
// and the fixes it proved. Baseline validations are not proof of a fix.
func (s *Service) regressionPack(ctx context.Context, workspaceID, snapshotID uuid.UUID) ([]baseline.ProvenFix, []string, error) {
	runs, err := s.runs.List(ctx, workspaceID, 100)
	if err != nil {
		return nil, nil, err
	}
	validations, err := s.baselines.ListValidations(ctx, workspaceID, 1000)
	if err != nil {
		return nil, nil, err
	}
	isValidation := map[uuid.UUID]bool{}
	for _, v := range validations {
		isValidation[v.RunID] = true
	}
	techniques := map[string][]string{}
	for _, c := range compliance.Catalog() {
		techniques[c.ID] = c.Techniques
	}
	sameMachine := map[uuid.UUID]bool{}
	var proven []baseline.ProvenFix
	var pack []string
	seen := map[string]bool{}
	inPack := map[string]bool{}
	for _, run := range runs {
		v := run.Verification
		if !run.VerifyFixes || v == nil || v.Status != emulation.VerifyCompleted || isValidation[run.ID] {
			continue
		}
		same, known := sameMachine[run.TwinID]
		if !known {
			tw, err := s.twins.Get(ctx, workspaceID, run.TwinID)
			same = err == nil && tw.SnapshotID == snapshotID
			sameMachine[run.TwinID] = same
		}
		if !same {
			continue
		}
		tests := append([]emulation.TestChange(nil), v.Tests...)
		emulation.LinkFixes(tests, v.Controls, techniques)
		for _, t := range tests {
			if !t.Improved && !t.NowLogged {
				continue
			}
			if _, ok := s.catalog.Test(t.TestGUID); !ok {
				continue
			}
			for _, id := range t.Fixes {
				key := id + "|" + t.TestGUID
				if seen[key] {
					continue
				}
				seen[key] = true
				proven = append(proven, baseline.ProvenFix{ControlID: id, TestGUID: t.TestGUID, TestName: t.TestName, TechniqueID: t.TechniqueID, Outcome: t.After, RunID: run.ID.String()})
				if !inPack[t.TestGUID] {
					inPack[t.TestGUID] = true
					pack = append(pack, t.TestGUID)
				}
			}
		}
	}
	return proven, pack, nil
}

// GetValidation returns a validation with its run and baseline.
func (s *Service) GetValidation(ctx context.Context, workspaceID, runID uuid.UUID) (ports.BaselineValidation, emulation.Run, baseline.Baseline, error) {
	if s.baselines == nil {
		return ports.BaselineValidation{}, emulation.Run{}, baseline.Baseline{}, ErrBaselinesUnavailable
	}
	v, err := s.baselines.GetValidation(ctx, workspaceID, runID)
	if err != nil {
		return ports.BaselineValidation{}, emulation.Run{}, baseline.Baseline{}, err
	}
	run, err := s.Get(ctx, workspaceID, runID)
	if err != nil {
		return ports.BaselineValidation{}, emulation.Run{}, baseline.Baseline{}, err
	}
	b, err := s.baselines.Get(ctx, workspaceID, v.BaselineID)
	if err != nil {
		return ports.BaselineValidation{}, emulation.Run{}, baseline.Baseline{}, err
	}
	return v, run, b, nil
}

func (s *Service) ListValidations(ctx context.Context, workspaceID uuid.UUID) ([]ports.BaselineValidation, error) {
	if s.baselines == nil {
		return nil, ErrBaselinesUnavailable
	}
	return s.baselines.ListValidations(ctx, workspaceID, 100)
}

// baselineRun is a validation being executed.
type baselineRun struct {
	plan   baseline.Plan
	report baseline.Report
	after  []compliance.Finding
}

// baselineFor returns the validation behind run, or nil for any other
// run.
func (s *Service) baselineFor(ctx context.Context, run emulation.Run) *baselineRun {
	if s.baselines == nil || !run.VerifyFixes {
		return nil
	}
	v, err := s.baselines.GetValidation(ctx, run.WorkspaceID, run.ID)
	if err != nil {
		return nil
	}
	b, err := s.baselines.Get(ctx, run.WorkspaceID, v.BaselineID)
	if err != nil {
		// The run was recorded as a baseline validation; never fall back
		// to applying the twin's own fixes instead.
		return &baselineRun{report: v.Report}
	}
	return &baselineRun{plan: b.Plan, report: v.Report}
}

// verifyBaseline reverts the twin, applies the baseline, re-assesses it
// and runs the same tests again. It fills v and returns the "after"
// executions.
func (s *Service) verifyBaseline(ctx context.Context, run emulation.Run, tests []emulation.Test, before []compliance.Finding, v *emulation.Verification, bl *baselineRun) []emulation.Execution {
	bg := context.WithoutCancel(ctx)
	settings := bl.plan.Settings()
	if len(settings) == 0 {
		v.Status, v.Detail = emulation.VerifyFailed, "the baseline could not be loaded, so nothing was applied"
		return nil
	}
	v.Detail = "restoring the twin to its clean state"
	s.saveVerification(bg, run, v)
	rctx, rcancel := context.WithTimeout(ctx, 3*time.Minute)
	err := s.provider.Revert(rctx, run.TwinID)
	rcancel()
	if err != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "restoring the twin before applying the baseline failed: "+err.Error()
		return nil
	}

	v.Detail = fmt.Sprintf("applying the baseline's %d settings to the twin", len(settings))
	s.saveVerification(bg, run, v)
	failed, errs, err := s.provider.ApplyFixes(ctx, run.TwinID, settings)
	if err != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "applying the baseline failed: "+err.Error()
		return nil
	}
	v.FixesApplied, v.FixesFailed, v.FixErrors = len(settings)-failed, failed, errs

	v.Detail = "re-reading the twin's configuration with the baseline applied"
	s.saveVerification(bg, run, v)
	after := s.assessTwin(ctx, run, v, false)
	if after == nil {
		return nil
	}
	bl.after = after
	targeted := map[string]bool{}
	for _, it := range bl.plan.Items {
		for _, id := range it.Controls {
			targeted[id] = true
		}
	}
	status := map[string]compliance.Status{}
	for _, f := range after {
		status[f.ControlID] = f.Status
	}
	improved, weakened := 0, 0
	for _, f := range before {
		a := status[f.ControlID]
		if !targeted[f.ControlID] && a == f.Status {
			continue
		}
		v.Controls = append(v.Controls, emulation.ControlChange{
			ControlID: f.ControlID, Title: f.Title, Severity: string(f.Severity),
			Automated: targeted[f.ControlID], Before: string(f.Status), After: string(a),
		})
		switch {
		case f.Status != compliance.StatusPass && a == compliance.StatusPass:
			improved++
		case f.Status == compliance.StatusPass && a == compliance.StatusFail:
			weakened++
		}
	}

	// The baseline changed the twin's configuration, never its network:
	// isolation is still checked again before attacking it a second time.
	iso, err := s.provider.VerifyIsolation(ctx, run.TwinID)
	if err != nil || !iso.Verified {
		v.Status, v.Detail = emulation.VerifyFailed, "isolation could not be re-verified with the baseline applied; the second pass of tests was not run"
		return nil
	}
	v.Detail = "running the same tests against the twin with the baseline applied"
	s.saveVerification(bg, run, v)
	execs := s.runTests(ctx, run, tests, emulation.PhaseAfter)
	if ctx.Err() != nil {
		v.Status, v.Detail = emulation.VerifyFailed, "the run stopped during the second pass of tests"
		return execs
	}
	v.Status = emulation.VerifyCompleted
	v.Detail = fmt.Sprintf("%d settings applied; %d checks improved and %d weakened", v.FixesApplied, improved, weakened)
	return execs
}

// finishBaseline records the validation's report from the run's outcome.
func (s *Service) finishBaseline(ctx context.Context, run emulation.Run, v *emulation.Verification, before []compliance.Finding, bl *baselineRun) {
	in := baseline.Input{
		Plan: bl.plan, Before: before, After: bl.after,
		Proven: bl.report.Proven, Regression: bl.report.RegressionTests, Scenarios: bl.report.ScenarioIDs,
	}
	if v != nil {
		in.Verification = *v
	}
	if in.Verification.Status == emulation.VerifyRunning || in.Verification.Status == "" {
		in.Verification.Status, in.Verification.Detail = emulation.VerifyFailed, "the run ended before the baseline was tested"
	}
	_ = s.baselines.SetValidationReport(ctx, run.WorkspaceID, run.ID, baseline.Evaluate(in))
}

func validName(s string) bool {
	if s == "" || len(s) > baseline.MaxNameLen {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// safeFilename keeps only the base name, without control characters.
func safeFilename(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	if len(name) > baseline.MaxNameLen {
		name = name[:baseline.MaxNameLen]
	}
	return name
}
