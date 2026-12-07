package copilot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot/intent"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Evidence list caps per kind, so one answer stays readable and a prompt
// stays small.
const (
	maxFindings = 3
	maxGaps     = 5
	maxChanges  = 8
	maxItems    = 6
)

// toolResult is what the tools produced for one turn.
type toolResult struct {
	evidence copilot.EvidenceSet
	// empty is the answer when the tools found nothing to cite.
	empty    string
	proposal *copilot.RunProposal
}

// toolbox runs read-only tools for one turn, enforcing the per-turn call
// limit and recording a trace the user can inspect.
type toolbox struct {
	s         *Service
	a         Actor
	emit      func(Event)
	res       toolResult
	trace     []copilot.ToolCall
	truncated bool
	snapshots []uuid.UUID
}

func newToolbox(s *Service, a Actor, emit func(Event)) *toolbox {
	return &toolbox{s: s, a: a, emit: emit}
}

// call runs fn as tool name. fn returns the evidence IDs it added.
func (tb *toolbox) call(name string, args map[string]string, fn func() ([]string, error)) error {
	if len(tb.trace) >= tb.s.cfg.MaxToolCalls {
		tb.truncated = true
		return errToolBudgetReached
	}
	start := time.Now()
	ids, err := fn()
	tc := copilot.ToolCall{Name: name, Args: args, OK: err == nil, Evidence: ids, DurationMS: time.Since(start).Milliseconds()}
	if err != nil {
		tc.Error = publicError(err)
	}
	tb.trace = append(tb.trace, tc)
	tb.emit(Event{Type: "tool", Data: tc})
	return err
}

// publicError keeps internal details (SQL, paths) out of the trace.
func publicError(err error) string {
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return "not found in this workspace"
	case errors.Is(err, appassessments.ErrEngineMismatch):
		return "assessments use different engine versions"
	case errors.Is(err, errToolBudgetReached):
		return err.Error()
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	default:
		return "lookup failed"
	}
}

func (tb *toolbox) add(e copilot.Evidence) string { return tb.res.evidence.Add(e) }

func (tb *toolbox) noteSnapshot(id uuid.UUID) {
	for _, s := range tb.snapshots {
		if s == id {
			return
		}
	}
	tb.snapshots = append(tb.snapshots, id)
}

func short(id uuid.UUID) string { return id.String()[:8] }

// run dispatches on intent. Only read-only tools are reachable from here.
func (tb *toolbox) run(ctx context.Context, in intent.Intent, ent copilot.Entities, text string) toolResult {
	switch in {
	case intent.PostureSummary:
		tb.postureSummary(ctx, ent)
	case intent.TopGaps:
		tb.topGaps(ctx, ent)
	case intent.ExplainFinding:
		tb.explainFinding(ctx, ent)
	case intent.ExplainScore:
		tb.explainScore(ctx, ent)
	case intent.CompareAssessments:
		tb.compare(ctx, ent)
	case intent.RemediationHelp:
		tb.remediation(ctx, ent)
	case intent.RunStatus:
		tb.runStatus(ctx, ent)
	case intent.TechniqueInfo:
		tb.techniqueInfo(ctx, ent, text)
	case intent.TwinStatus:
		tb.twinStatus(ctx, ent)
	case intent.CatalogSearch:
		tb.catalogSearch(ent, text)
	case intent.ProposeRun:
		tb.proposeRun(ctx, ent, text)
	}
	return tb.res
}

const noAssessments = "There are no assessments in this workspace yet. Upload a collector snapshot on the Assets page and run an assessment first."

// --- assessments -----------------------------------------------------------

func (tb *toolbox) getAssessment(ctx context.Context, id uuid.UUID) (compliance.Assessment, bool) {
	var a compliance.Assessment
	err := tb.call("get_assessment", map[string]string{"assessment_id": id.String()}, func() ([]string, error) {
		var err error
		if a, err = tb.s.d.Assessments.Get(ctx, tb.a.WorkspaceID, id); err != nil {
			return nil, err
		}
		tb.noteSnapshot(a.SnapshotID)
		return []string{tb.add(assessmentEvidence(a))}, nil
	})
	return a, err == nil
}

// resolveAssessment: the page's assessment, else a UUID in the message,
// else the newest assessment in the workspace.
func (tb *toolbox) resolveAssessment(ctx context.Context, ent copilot.Entities) (compliance.Assessment, bool) {
	if id, ok := ent.ContextID("assessment"); ok {
		return tb.getAssessment(ctx, id)
	}
	if id, ok := ent.ContextID("finding"); ok {
		return tb.getAssessment(ctx, id)
	}
	for _, id := range ent.UUIDs {
		if a, ok := tb.getAssessment(ctx, id); ok {
			return a, true
		}
	}
	var latest *compliance.Assessment
	_ = tb.call("list_assessments", map[string]string{"limit": "1"}, func() ([]string, error) {
		list, err := tb.s.d.Assessments.List(ctx, tb.a.WorkspaceID)
		if err != nil {
			return nil, err
		}
		if len(list) > 0 {
			latest = &list[0]
		}
		return nil, nil
	})
	if latest == nil {
		return compliance.Assessment{}, false
	}
	return tb.getAssessment(ctx, latest.ID)
}

func assessmentEvidence(a compliance.Assessment) copilot.Evidence {
	score := "no score (nothing measurable)"
	if a.Score != nil {
		score = fmt.Sprintf("score %.2f/100", *a.Score)
	}
	target := "snapshot " + short(a.SnapshotID)
	if a.TwinID != nil {
		target = "twin " + short(*a.TwinID) + " (built from snapshot " + short(a.SnapshotID) + ")"
	}
	return copilot.Evidence{
		Kind: copilot.KindAssessment, RefID: a.ID.String(),
		Title: "Assessment " + short(a.ID),
		Detail: fmt.Sprintf("%s; %d passed, %d failed, %d unknown, %d not applicable; %s engine %s; assessed %s on %s",
			score, a.Counts.Passed, a.Counts.Failed, a.Counts.Unknown, a.Counts.NotApplicable,
			a.Engine, a.EngineVersion, target, a.CreatedAt.UTC().Format("2006-01-02 15:04 UTC")),
		Link: "/assessments/" + a.ID.String(),
	}
}

func findingEvidence(a compliance.Assessment, f compliance.Finding) copilot.Evidence {
	parts := []string{}
	if f.Observed != nil {
		if b, err := json.Marshal(f.Observed); err == nil {
			parts = append(parts, "observed "+string(b))
		}
	}
	if f.Expected != "" {
		parts = append(parts, "expected "+f.Expected)
	}
	if f.Reason != "" {
		parts = append(parts, "reason: "+f.Reason)
	}
	if len(f.Techniques) > 0 {
		parts = append(parts, "ATT&CK "+strings.Join(f.Techniques, ", "))
	}
	return copilot.Evidence{
		Kind: copilot.KindFinding, RefID: a.ID.String() + "/" + f.ControlID,
		Title:  fmt.Sprintf("%s %s: %s (%s severity)", f.ControlID, f.Title, f.Status, f.Severity),
		Detail: strings.Join(parts, "; "),
		Link:   "/assessments/" + a.ID.String() + "?control=" + f.ControlID,
	}
}

func failedBySeverity(a compliance.Assessment) []compliance.Finding {
	var failed []compliance.Finding
	for _, f := range a.Findings {
		if f.Status == compliance.StatusFail {
			failed = append(failed, f)
		}
	}
	sort.SliceStable(failed, func(i, j int) bool { return failed[i].Severity.Weight() > failed[j].Severity.Weight() })
	return failed
}

func (tb *toolbox) postureSummary(ctx context.Context, ent copilot.Entities) {
	a, ok := tb.resolveAssessment(ctx, ent)
	if !ok {
		tb.res.empty = noAssessments
		return
	}
	_ = tb.call("list_findings", map[string]string{"assessment_id": a.ID.String(), "status": "fail", "limit": fmt.Sprint(maxFindings)}, func() ([]string, error) {
		var ids []string
		for i, f := range failedBySeverity(a) {
			if i == maxFindings {
				break
			}
			ids = append(ids, tb.add(findingEvidence(a, f)))
		}
		return ids, nil
	})
}

func (tb *toolbox) topGaps(ctx context.Context, ent copilot.Entities) {
	a, ok := tb.resolveAssessment(ctx, ent)
	if !ok {
		tb.res.empty = noAssessments
		return
	}
	_ = tb.call("list_gaps", map[string]string{"assessment_id": a.ID.String(), "limit": fmt.Sprint(maxGaps)}, func() ([]string, error) {
		res, err := tb.s.d.Gaps.ForAssessment(ctx, tb.a.WorkspaceID, a.ID)
		if err != nil {
			return nil, err
		}
		if len(res.Gaps) == 0 {
			return []string{tb.add(copilot.Evidence{Kind: copilot.KindGap, RefID: a.ID.String() + "/gaps",
				Title: "No gaps", Detail: "this assessment has no failed controls", Link: "/assessments/" + a.ID.String()})}, nil
		}
		var ids []string
		for i, g := range res.Gaps {
			if i == maxGaps {
				break
			}
			var techs []string
			for _, te := range g.Techniques {
				techs = append(techs, fmt.Sprintf("%s (%s)", te.TechniqueID, te.State))
			}
			detail := fmt.Sprintf("priority %.2f; %s", g.Priority, g.Reason)
			if len(techs) > 0 {
				detail += "; techniques " + strings.Join(techs, ", ")
			}
			detail += fmt.Sprintf("; evidence base: %d run(s) on %d twin(s) built from this snapshot", res.RunsUsed, len(res.TwinsUsed))
			ids = append(ids, tb.add(copilot.Evidence{
				Kind: copilot.KindGap, RefID: a.ID.String() + "/" + g.ControlID,
				Title: fmt.Sprintf("%s %s (%s severity)", g.ControlID, g.Title, g.Severity), Detail: detail,
				Link: "/assessments/" + a.ID.String() + "?control=" + g.ControlID,
			}))
		}
		return ids, nil
	})
}

func controlByID(controls []compliance.Control, id string) (compliance.Control, bool) {
	for _, c := range controls {
		if c.ID == id {
			return c, true
		}
	}
	return compliance.Control{}, false
}

func controlEvidence(c compliance.Control) copilot.Evidence {
	detail := fmt.Sprintf("%s, %s severity. Why it matters: %s Fix: %s", c.Category, c.Severity, c.Rationale, c.Remediation)
	if len(c.Techniques) > 0 {
		detail += " Related ATT&CK techniques: " + strings.Join(c.Techniques, ", ") + "."
	}
	return copilot.Evidence{Kind: copilot.KindControl, RefID: c.ID, Title: "Control " + c.ID + ": " + c.Title, Detail: detail}
}

func (tb *toolbox) explainFinding(ctx context.Context, ent copilot.Entities) {
	if len(ent.Controls) == 0 {
		tb.res.empty = "Which control should I explain? Name one such as CD-LSA-001, or ask from a finding on an assessment page."
		return
	}
	id := ent.Controls[0]
	var ctl compliance.Control
	known := false
	_ = tb.call("get_control", map[string]string{"control_id": id}, func() ([]string, error) {
		c, ok := controlByID(tb.s.d.Assessments.Catalog(), id)
		if !ok {
			return nil, ports.ErrNotFound
		}
		ctl, known = c, true
		return []string{tb.add(controlEvidence(c))}, nil
	})
	if !known {
		tb.res.empty = fmt.Sprintf("%s isn't a control in CyberDitto's catalog. Control IDs look like CD-LSA-001; the Assessments page lists them all.", id)
		return
	}
	a, ok := tb.resolveAssessment(ctx, ent)
	if !ok {
		return // the control's definition alone still answers "what does it check"
	}
	_ = tb.call("get_finding", map[string]string{"assessment_id": a.ID.String(), "control_id": ctl.ID}, func() ([]string, error) {
		for _, f := range a.Findings {
			if f.ControlID == ctl.ID {
				return []string{tb.add(findingEvidence(a, f))}, nil
			}
		}
		return nil, ports.ErrNotFound
	})
}

func (tb *toolbox) explainScore(ctx context.Context, ent copilot.Entities) {
	a, ok := tb.resolveAssessment(ctx, ent)
	if !ok {
		tb.res.empty = noAssessments
		return
	}
	_ = tb.call("explain_score", map[string]string{"assessment_id": a.ID.String()}, func() ([]string, error) {
		var measured, failed float64
		var failedList []string
		for _, f := range failedBySeverity(a) {
			failedList = append(failedList, fmt.Sprintf("%s (%s, weight %g)", f.ControlID, f.Severity, f.Severity.Weight()))
		}
		for _, f := range a.Findings {
			switch f.Status {
			case compliance.StatusPass:
				measured += f.Severity.Weight()
			case compliance.StatusFail:
				measured += f.Severity.Weight()
				failed += f.Severity.Weight()
			}
		}
		detail := "score = 100 × (1 − failed weight ÷ measured weight); weights: high 5, medium 3, low 1; only pass and fail count, unknown and not-applicable controls are left out"
		if a.Score != nil {
			detail += fmt.Sprintf(". Here: 100 × (1 − %g ÷ %g) = %.2f", failed, measured, *a.Score)
		} else {
			detail += ". Here nothing was measurable, so there is no score"
		}
		detail += fmt.Sprintf("; %d unknown and %d not applicable excluded", a.Counts.Unknown, a.Counts.NotApplicable)
		if n := len(failedList); n > maxChanges {
			failedList = append(failedList[:maxChanges], fmt.Sprintf("and %d more", n-maxChanges))
		}
		if len(failedList) > 0 {
			detail += "; heaviest failures: " + strings.Join(failedList, ", ")
		}
		return []string{tb.add(copilot.Evidence{
			Kind: copilot.KindAssessment, RefID: a.ID.String() + "/score",
			Title: "Score breakdown for assessment " + short(a.ID), Detail: detail, Link: "/assessments/" + a.ID.String(),
		})}, nil
	})
}

func (tb *toolbox) compare(ctx context.Context, ent copilot.Entities) {
	var ids []uuid.UUID
	if id, ok := ent.ContextID("assessment"); ok {
		ids = append(ids, id)
	}
	for _, id := range ent.UUIDs {
		if len(ids) < 2 && (len(ids) == 0 || ids[0] != id) {
			ids = append(ids, id)
		}
	}
	var before, after uuid.UUID
	switch len(ids) {
	case 2:
		before, after = ids[0], ids[1]
	default:
		var target compliance.Assessment
		var ok bool
		if len(ids) == 1 {
			target, ok = tb.getAssessment(ctx, ids[0])
		} else {
			target, ok = tb.resolveAssessment(ctx, ent)
		}
		if !ok {
			tb.res.empty = noAssessments
			return
		}
		prev, found := tb.previousAssessment(ctx, target)
		if !found {
			tb.res.empty = "There's only one assessment for this asset, so there's nothing to compare it with yet. Upload a newer snapshot and assess it."
			return
		}
		before, after = prev, target.ID
	}
	err := tb.call("diff_assessments", map[string]string{"before": before.String(), "after": after.String()}, func() ([]string, error) {
		b, a, changes, err := tb.s.d.Assessments.Diff(ctx, tb.a.WorkspaceID, before, after)
		if err != nil {
			return nil, err
		}
		if b.CreatedAt.After(a.CreatedAt) { // keep "before" the earlier one
			b, a = a, b
			changes = compliance.Diff(b, a)
		}
		tb.noteSnapshot(b.SnapshotID)
		tb.noteSnapshot(a.SnapshotID)
		counts := map[string]int{}
		for _, c := range changes {
			counts[c.Direction()]++
		}
		fmtScore := func(s *float64) string {
			if s == nil {
				return "none"
			}
			return fmt.Sprintf("%.2f", *s)
		}
		out := []string{tb.add(copilot.Evidence{
			Kind: copilot.KindChange, RefID: b.ID.String() + ".." + a.ID.String(),
			Title: fmt.Sprintf("Assessment %s → %s", short(b.ID), short(a.ID)),
			Detail: fmt.Sprintf("score %s → %s; %d regressed, %d improved, %d other changes",
				fmtScore(b.Score), fmtScore(a.Score), counts["regressed"], counts["improved"], counts["changed"]),
			Link: "/assessments/" + a.ID.String() + "/diff?against=" + b.ID.String(),
		})}
		for i, c := range changes {
			if i == maxChanges {
				break
			}
			from, to := string(c.Before), string(c.After)
			if from == "" {
				from = "absent"
			}
			if to == "" {
				to = "absent"
			}
			out = append(out, tb.add(copilot.Evidence{
				Kind: copilot.KindChange, RefID: a.ID.String() + "/" + c.ControlID,
				Title:  fmt.Sprintf("%s %s: %s → %s (%s)", c.ControlID, c.Title, from, to, c.Direction()),
				Detail: fmt.Sprintf("%s severity", c.Severity),
				Link:   "/assessments/" + a.ID.String() + "/diff?against=" + b.ID.String(),
			}))
		}
		return out, nil
	})
	if errors.Is(err, appassessments.ErrEngineMismatch) {
		tb.res.empty = "Those two assessments were produced by different engine versions, so their results can't be compared control by control."
	}
}

// previousAssessment finds the assessment before target in its asset's
// history.
func (tb *toolbox) previousAssessment(ctx context.Context, target compliance.Assessment) (uuid.UUID, bool) {
	var prev uuid.UUID
	found := false
	_ = tb.call("list_asset_assessments", map[string]string{"snapshot_id": target.SnapshotID.String()}, func() ([]string, error) {
		snap, err := tb.s.d.Assets.GetSnapshot(ctx, tb.a.WorkspaceID, target.SnapshotID)
		if err != nil {
			return nil, err
		}
		history, err := tb.s.d.Assessments.ListForAsset(ctx, tb.a.WorkspaceID, snap.AssetID)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(history, func(i, j int) bool { return history[i].CreatedAt.After(history[j].CreatedAt) })
		for i, h := range history {
			if h.ID == target.ID && i+1 < len(history) {
				prev, found = history[i+1].ID, true
			}
		}
		return nil, nil
	})
	return prev, found
}

func (tb *toolbox) remediation(ctx context.Context, ent copilot.Entities) {
	control := ""
	if len(ent.Controls) > 0 {
		control = ent.Controls[0]
	}
	a, ok := tb.resolveAssessment(ctx, ent)
	if !ok {
		if control != "" {
			_ = tb.call("get_control", map[string]string{"control_id": control}, func() ([]string, error) {
				c, ok := controlByID(tb.s.d.Assessments.Catalog(), control)
				if !ok {
					return nil, ports.ErrNotFound
				}
				return []string{tb.add(controlEvidence(c))}, nil
			})
			return
		}
		tb.res.empty = noAssessments
		return
	}
	_ = tb.call("get_remediation_plan", map[string]string{"assessment_id": a.ID.String(), "control_id": control}, func() ([]string, error) {
		plan, err := tb.s.d.Remediation.Plan(ctx, tb.a.WorkspaceID, a.ID)
		if err != nil {
			return nil, err
		}
		link := "/assessments/" + a.ID.String() + "?tab=remediation"
		var ids []string
		for _, t := range plan.Automated {
			if (control != "" && t.ControlID != control) || len(ids) >= maxItems {
				continue
			}
			var regs []string
			for _, r := range t.Registry {
				regs = append(regs, fmt.Sprintf(`%s\%s = %d`, r.Path, r.Name, r.Value))
			}
			detail := "automated, reversible fix in the bundle"
			if len(regs) > 0 {
				detail += "; registry: " + strings.Join(regs, "; ")
			}
			if t.Script != nil {
				detail += "; scripted change with a recorded rollback"
			}
			if t.RebootRequired {
				detail += "; needs a reboot"
			}
			if t.Risk != "" {
				detail += "; risk: " + t.Risk
			}
			ids = append(ids, tb.add(copilot.Evidence{Kind: copilot.KindRemediation, RefID: a.ID.String() + "/" + t.ControlID,
				Title: "Fix for " + t.ControlID + ": " + t.Summary, Detail: detail, Link: link}))
		}
		for _, m := range plan.Manual {
			if (control != "" && m.ControlID != control) || len(ids) >= maxItems {
				continue
			}
			ids = append(ids, tb.add(copilot.Evidence{Kind: copilot.KindRemediation, RefID: a.ID.String() + "/" + m.ControlID,
				Title: "Manual fix for " + m.ControlID + ": " + m.Title, Detail: m.Remediation, Link: link}))
		}
		if len(ids) == 0 {
			what := "no failed controls"
			if control != "" {
				what = control + " is not failing"
			}
			ids = append(ids, tb.add(copilot.Evidence{Kind: copilot.KindRemediation, RefID: a.ID.String() + "/none",
				Title: "Nothing to remediate", Detail: what + " in assessment " + short(a.ID), Link: link}))
		}
		return ids, nil
	})
}

// --- runs, twins, catalog ----------------------------------------------------

func (tb *toolbox) runStatus(ctx context.Context, ent copilot.Entities) {
	var id uuid.UUID
	if cid, ok := ent.ContextID("run"); ok {
		id = cid
	} else if len(ent.UUIDs) > 0 {
		id = ent.UUIDs[0]
	} else {
		_ = tb.call("list_runs", map[string]string{"limit": "1"}, func() ([]string, error) {
			runs, err := tb.s.d.Runs.List(ctx, tb.a.WorkspaceID)
			if err != nil {
				return nil, err
			}
			if len(runs) > 0 {
				id = runs[0].ID
			}
			return nil, nil
		})
		if id == uuid.Nil {
			tb.res.empty = "There are no emulation runs yet. Start one from the Emulation page, or ask me to propose one on a built twin."
			return
		}
	}
	_ = tb.call("get_run", map[string]string{"run_id": id.String()}, func() ([]string, error) {
		run, err := tb.s.d.Runs.Get(ctx, tb.a.WorkspaceID, id)
		if err != nil {
			return nil, err
		}
		outcomes := map[emulation.Outcome]int{}
		for _, e := range run.Executions {
			outcomes[e.Outcome]++
		}
		var oc []string
		for _, o := range []emulation.Outcome{emulation.OutcomeBlocked, emulation.OutcomeDetected, emulation.OutcomeLogged,
			emulation.OutcomeMissed, emulation.OutcomeNotExecuted, emulation.OutcomeError, emulation.OutcomeSkipped} {
			if outcomes[o] > 0 {
				oc = append(oc, fmt.Sprintf("%s %d", o, outcomes[o]))
			}
		}
		var failedChecks []string
		for _, c := range run.Preflight {
			if !c.Passed {
				failedChecks = append(failedChecks, c.Name+" ("+c.Detail+")")
			}
		}
		scenario := run.ScenarioID
		if scenario == "" {
			scenario = "custom test list"
		}
		detail := fmt.Sprintf("status %s; %s on twin %s; %d test(s); provider %s; catalog commit %.12s",
			run.Status, scenario, short(run.TwinID), len(run.TestGUIDs), run.Provider, run.CatalogCommit)
		if len(oc) > 0 {
			detail += "; outcomes: " + strings.Join(oc, ", ")
		}
		if len(failedChecks) > 0 {
			detail += "; failed preflight checks: " + strings.Join(failedChecks, "; ")
		}
		if run.Detail != "" {
			detail += "; " + run.Detail
		}
		link := "/emulation/runs/" + run.ID.String()
		ids := []string{tb.add(copilot.Evidence{Kind: copilot.KindRun, RefID: run.ID.String(),
			Title: "Run " + short(run.ID), Detail: detail, Link: link})}
		for i, e := range run.Executions {
			if i == maxItems {
				break
			}
			// Classifier details already lead with the outcome ("missed: ...").
			d := string(e.Outcome)
			if e.Detail != "" {
				if strings.HasPrefix(e.Detail, d+":") {
					d = e.Detail
				} else {
					d += ": " + e.Detail
				}
			}
			ids = append(ids, tb.add(copilot.Evidence{Kind: copilot.KindRun, RefID: run.ID.String() + "/" + e.TestGUID,
				Title: fmt.Sprintf("%s (%s)", e.TestName, e.TechniqueID), Detail: d, Link: link}))
		}
		return ids, nil
	})
}

func twinEvidence(t twin.Twin) copilot.Evidence {
	return copilot.Evidence{
		Kind: copilot.KindTwin, RefID: t.ID.String(),
		Title: fmt.Sprintf("Twin %s: %s", short(t.ID), t.State),
		Detail: fmt.Sprintf("provider %s; built from snapshot %s; created %s; last changed %s", t.Provider, short(t.SnapshotID),
			t.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"), t.UpdatedAt.UTC().Format("2006-01-02 15:04 UTC")),
		Link: "/twins?twin=" + t.ID.String(),
	}
}

func built(s twin.State) bool {
	return s == twin.StateReady || s == twin.StateRunning || s == twin.StateStopped
}

func (tb *toolbox) getTwin(ctx context.Context, id uuid.UUID) (twin.Twin, bool) {
	var t twin.Twin
	err := tb.call("get_twin", map[string]string{"twin_id": id.String()}, func() ([]string, error) {
		var err error
		if t, err = tb.s.d.Twins.Get(ctx, tb.a.WorkspaceID, id); err != nil {
			return nil, err
		}
		tb.noteSnapshot(t.SnapshotID)
		return []string{tb.add(twinEvidence(t))}, nil
	})
	return t, err == nil
}

func (tb *toolbox) listTwins(ctx context.Context, onlyBuilt bool) []twin.Twin {
	var out []twin.Twin
	_ = tb.call("list_twins", map[string]string{"built_only": fmt.Sprint(onlyBuilt)}, func() ([]string, error) {
		list, err := tb.s.d.Twins.List(ctx, tb.a.WorkspaceID)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].UpdatedAt.After(list[j].UpdatedAt) })
		var ids []string
		for _, t := range list {
			if t.State == twin.StateDestroyed || (onlyBuilt && !built(t.State)) {
				continue
			}
			out = append(out, t)
			if !onlyBuilt && len(ids) < maxItems {
				tb.noteSnapshot(t.SnapshotID)
				ids = append(ids, tb.add(twinEvidence(t)))
			}
		}
		return ids, nil
	})
	return out
}

func (tb *toolbox) twinStatus(ctx context.Context, ent copilot.Entities) {
	if id, ok := ent.ContextID("twin"); ok {
		tb.getTwin(ctx, id)
		return
	}
	for _, id := range ent.UUIDs {
		if _, ok := tb.getTwin(ctx, id); ok {
			return
		}
	}
	if len(tb.listTwins(ctx, false)) == 0 {
		tb.res.empty = "There are no twins yet. Build one from a snapshot on the Twins page."
	}
}

func testEvidence(t emulation.Test) copilot.Evidence {
	elev := ""
	if t.ElevationRequired {
		elev = "; needs elevation"
	}
	return copilot.Evidence{
		Kind: copilot.KindTest, RefID: t.GUID,
		Title:  fmt.Sprintf("%s (%s, %s)", t.Name, t.TechniqueID, t.RiskTier),
		Detail: fmt.Sprintf("%s; %s executor%s", t.TechniqueName, t.Executor, elev),
		Link:   "/emulation?test=" + t.GUID,
	}
}

func scenarioEvidence(sc emulation.Scenario) copilot.Evidence {
	return copilot.Evidence{
		Kind: copilot.KindScenario, RefID: sc.ID,
		Title:  fmt.Sprintf("Scenario %s: %s (%d tests)", sc.ID, sc.Name, len(sc.TestGUIDs)),
		Detail: sc.Description, Link: "/emulation?scenario=" + sc.ID,
	}
}

func techniqueMatches(testTechnique, want string) bool {
	return testTechnique == want || strings.HasPrefix(testTechnique, want+".")
}

func (tb *toolbox) techniqueInfo(ctx context.Context, ent copilot.Entities, text string) {
	techs := ent.Techniques
	if len(techs) == 0 {
		// Find the technique by name ("what is a UAC bypass").
		_ = tb.call("search_catalog", map[string]string{"query": strings.Join(copilot.Keywords(text), " ")}, func() ([]string, error) {
			for _, t := range searchTests(tb.s.d.Catalog.Tests(), nil, copilot.Keywords(text)) {
				if len(techs) == 2 {
					break
				}
				if !contains(techs, t.TechniqueID) {
					techs = append(techs, t.TechniqueID)
				}
			}
			return nil, nil
		})
	}
	if len(techs) == 0 {
		tb.res.empty = "I couldn't tell which technique you mean. Give an ATT&CK ID such as T1003.001; I can describe techniques that appear in the pinned catalog or in CyberDitto's controls."
		return
	}
	for _, tech := range techs {
		_ = tb.call("lookup_technique", map[string]string{"technique_id": tech}, func() ([]string, error) {
			var ids []string
			for _, t := range tb.s.d.Catalog.Tests() {
				if techniqueMatches(t.TechniqueID, tech) && len(ids) < 4 {
					ids = append(ids, tb.add(testEvidence(t)))
				}
			}
			n := 0
			for _, c := range tb.s.d.Assessments.Catalog() {
				for _, ct := range c.Techniques {
					if techniqueMatches(ct, tech) && n < 4 {
						ids = append(ids, tb.add(controlEvidence(c)))
						n++
						break
					}
				}
			}
			if len(ids) == 0 {
				return nil, ports.ErrNotFound
			}
			return ids, nil
		})
	}
	if tb.res.evidence.Len() == 0 {
		tb.res.empty = fmt.Sprintf("%s isn't in the pinned attack catalog or mapped to any of CyberDitto's controls. CyberDitto doesn't bundle the full ATT&CK knowledge base yet.", strings.Join(techs, ", "))
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// searchTests ranks catalog tests by technique match, then keyword hits.
func searchTests(tests []emulation.Test, techniques, keywords []string) []emulation.Test {
	type scored struct {
		t emulation.Test
		n int
	}
	var hits []scored
	for _, t := range tests {
		n := 0
		for _, tech := range techniques {
			if techniqueMatches(t.TechniqueID, tech) {
				n += 10
			}
		}
		hay := strings.ToLower(t.Name + " " + t.TechniqueName + " " + t.TechniqueID + " " + t.Description + " " + t.Executor)
		for _, k := range keywords {
			if strings.Contains(hay, k) {
				n++
			}
		}
		if n > 0 {
			hits = append(hits, scored{t, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	out := make([]emulation.Test, len(hits))
	for i, h := range hits {
		out[i] = h.t
	}
	return out
}

// scenarioAliases map words users say to catalog scenario IDs.
var scenarioAliases = map[string][]string{
	"credential-access": {"credential", "credentials", "lsass", "sam", "dumping", "dump"},
	"uac-bypass":        {"uac", "elevation", "fodhelper"},
	"persistence":       {"persistence", "autostart", "run key", "scheduled task"},
	"defense-evasion":   {"evasion", "defense", "defence", "rundll32"},
	"discovery":         {"discovery", "enumerate", "enumeration", "recon"},
}

// matchScenario picks the scenario the text names, if any.
func matchScenario(scenarios []emulation.Scenario, text string) (emulation.Scenario, bool) {
	lower := " " + strings.ToLower(text) + " "
	best, bestN := emulation.Scenario{}, 0
	for _, sc := range scenarios {
		n := 0
		if strings.Contains(lower, sc.ID) {
			n += 5
		}
		for _, w := range append(scenarioAliases[sc.ID], strings.ToLower(sc.Name)) {
			if strings.Contains(lower, w) {
				n++
			}
		}
		if n > bestN {
			best, bestN = sc, n
		}
	}
	return best, bestN > 0
}

func (tb *toolbox) catalogSearch(ent copilot.Entities, text string) {
	kw := copilot.Keywords(text)
	_ = tb.call("search_catalog", map[string]string{"query": strings.Join(append(append([]string{}, ent.Techniques...), kw...), " ")}, func() ([]string, error) {
		var ids []string
		if sc, ok := matchScenario(tb.s.d.Catalog.Scenarios(), text); ok {
			ids = append(ids, tb.add(scenarioEvidence(sc)))
			for _, g := range sc.TestGUIDs {
				if t, ok := tb.s.d.Catalog.Test(g); ok && len(ids) < maxItems+1 {
					ids = append(ids, tb.add(testEvidence(t)))
				}
			}
			return ids, nil
		}
		for _, t := range searchTests(tb.s.d.Catalog.Tests(), ent.Techniques, kw) {
			if len(ids) == maxItems {
				break
			}
			ids = append(ids, tb.add(testEvidence(t)))
		}
		if len(ids) == 0 && len(kw) == 0 && len(ent.Techniques) == 0 {
			for _, sc := range tb.s.d.Catalog.Scenarios() {
				ids = append(ids, tb.add(scenarioEvidence(sc)))
			}
		}
		return ids, nil
	})
	if tb.res.evidence.Len() == 0 {
		tb.res.empty = fmt.Sprintf("No catalog tests match that. The pinned catalog has %d tests in %d scenarios; ask me to list the scenarios.",
			len(tb.s.d.Catalog.Tests()), len(tb.s.d.Catalog.Scenarios()))
	}
}

// proposeRun builds a run proposal from catalog data — never from model
// output — for an approver to review. It does not, and cannot, start it:
// the toolbox holds no reference to the run starter.
func (tb *toolbox) proposeRun(ctx context.Context, ent copilot.Entities, text string) {
	var target twin.Twin
	found := false
	if id, ok := ent.ContextID("twin"); ok {
		target, found = tb.getTwin(ctx, id)
	}
	for _, id := range ent.UUIDs {
		if found {
			break
		}
		target, found = tb.getTwin(ctx, id)
	}
	if !found {
		if list := tb.listTwins(ctx, true); len(list) > 0 {
			target, found = list[0], true
			_ = tb.call("get_twin", map[string]string{"twin_id": target.ID.String()}, func() ([]string, error) {
				tb.noteSnapshot(target.SnapshotID)
				return []string{tb.add(twinEvidence(target))}, nil
			})
		}
	}
	if !found {
		tb.res.empty = "There's no built twin to propose a run on. Build a twin from a snapshot on the Twins page first; attacks only ever run inside twins."
		return
	}
	if !built(target.State) {
		tb.res.empty = fmt.Sprintf("Twin %s is %s; a run needs a built twin (ready, running or stopped).", short(target.ID), target.State)
		return
	}

	var proposal copilot.RunProposal
	_ = tb.call("select_tests", map[string]string{"query": strings.Join(append(append([]string{}, ent.Techniques...), copilot.Keywords(text)...), " ")}, func() ([]string, error) {
		var tests []emulation.Test
		var ids []string
		if sc, ok := matchScenario(tb.s.d.Catalog.Scenarios(), text); ok {
			proposal.ScenarioID, proposal.ScenarioName = sc.ID, sc.Name
			ids = append(ids, tb.add(scenarioEvidence(sc)))
			for _, g := range sc.TestGUIDs {
				if t, ok := tb.s.d.Catalog.Test(g); ok {
					tests = append(tests, t)
				}
			}
		} else if len(ent.Techniques) > 0 {
			for _, t := range searchTests(tb.s.d.Catalog.Tests(), ent.Techniques, nil) {
				tests = append(tests, t)
			}
		}
		if len(tests) > emulation.MaxTestsPerRun {
			tests = tests[:emulation.MaxTestsPerRun]
		}
		for _, t := range tests {
			proposal.Tests = append(proposal.Tests, copilot.ProposedTest{
				GUID: t.GUID, Name: t.Name, TechniqueID: t.TechniqueID, RiskTier: t.RiskTier, Executor: t.Executor, Command: t.Command,
			})
			if len(ids) < maxItems+1 {
				ids = append(ids, tb.add(testEvidence(t)))
			}
		}
		return ids, nil
	})
	if len(proposal.Tests) == 0 {
		var names []string
		for _, sc := range tb.s.d.Catalog.Scenarios() {
			names = append(names, fmt.Sprintf("%s (%s)", sc.Name, sc.ID))
		}
		tb.res.empty = "Which scenario or technique should the run cover? The pinned catalog has: " + strings.Join(names, ", ") + "."
		tb.res.evidence = copilot.EvidenceSet{}
		return
	}
	proposal.TwinID, proposal.TwinState = target.ID, string(target.State)
	what := proposal.ScenarioName
	if what == "" {
		what = "tests for " + strings.Join(ent.Techniques, ", ")
	}
	proposal.Rationale = fmt.Sprintf("Requested in chat: %s on twin %s (%d catalog tests).", what, short(target.ID), len(proposal.Tests))
	if copilot.ValidateProposal(proposal) != nil {
		tb.res.empty = "I couldn't build a valid proposal from the catalog for that."
		tb.res.evidence = copilot.EvidenceSet{}
		return
	}
	tb.res.proposal = &proposal
}
