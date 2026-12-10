// Package continuous keeps proven fixes proven (docs/adr/0024):
//
//   - scan schedules queue ordinary read-only "Scan this PC" requests on a
//     machine's chosen day and time;
//   - each finished scheduled scan is compared with the one before it,
//     and a fix a twin proved that the scan shows undone is flagged;
//   - under an approver's standing authorisation, and only then, the
//     server re-runs exactly that fix's proving tests on the machine's twin
//     through the normal preflight, and can re-run every authorised
//     proving test on a fixed interval ("keep validating").
//
// The Copilot has no path into this package: it neither creates
// authorisations nor starts their runs.
package continuous

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

var (
	// ErrNotSchedulable: the machine's scans come from uploads, so the
	// server has nothing that could scan it on a schedule.
	ErrNotSchedulable = errors.New("continuous: this machine can't be scanned on a schedule")
	// ErrNotProven: a chosen fix has no proving tests on this machine's
	// twins.
	ErrNotProven = errors.New("continuous: only fixes a twin proved with an attack can be re-tested")
	// ErrTwinNotOfMachine: the twin was not built from this machine.
	ErrTwinNotOfMachine = errors.New("continuous: the twin was not built from this machine")
	// ErrNotApprover: only an approver can sign an authorisation.
	ErrNotApprover = errors.New("continuous: only an approver can sign a standing authorisation")
	// ErrNotAcknowledged: the statement was not confirmed.
	ErrNotAcknowledged = errors.New("continuous: confirm the authorisation statement")
	// ErrTooManyTests: the chosen fixes have more proving tests than one
	// run may hold.
	ErrTooManyTests = fmt.Errorf("continuous: the chosen fixes have more than %d proving tests; choose fewer", emulation.MaxTestsPerRun)
)

// RunStarter starts an emulation run through preflight
// (appemulation.Service).
type RunStarter interface {
	Start(ctx context.Context, actorID, workspaceID uuid.UUID, approver bool, req appemulation.Request) (emulation.Run, error)
}

// Members reads a user's membership as stored now (appiam.Service).
type Members interface {
	CurrentMembership(ctx context.Context, workspaceID, userID uuid.UUID) (iam.Membership, error)
}

type Service struct {
	Repo        ports.ContinuousRepository
	Scans       *appscans.Service // nil: no scanner, so nothing is schedulable
	Assets      ports.AssetRepository
	Assessments *appassessments.Service
	Twins       ports.TwinRepository
	Runs        ports.RunRepository
	Starter     RunStarter
	Members     Members
	Audit       ports.AuditRepository
	Logger      *slog.Logger
	Now         func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// ---- Scan schedules -------------------------------------------------------

// ScheduleView is what the machine page shows about scheduling.
type ScheduleView struct {
	Schedule    *continuous.ScanSchedule
	Schedulable bool
	// Reason explains why the machine can't be scheduled.
	Reason string
	Recent []ports.ScheduledScan
}

const notSchedulableReason = "This machine's scans were uploaded from a collector run on it, not taken by \"Scan this PC\". CyberDitto can only re-scan the PC it runs on (or the PC running its helper) by itself, so this machine can't be scanned on a schedule: upload a new scan to update it."

// Schedulable reports whether the server could scan the machine itself:
// it has been scanned with "Scan this PC" before.
func (s *Service) Schedulable(ctx context.Context, workspaceID, assetID uuid.UUID) (bool, string, error) {
	if s.Scans == nil {
		return false, "Scanning a PC from the console isn't set up on this server, so nothing can scan on a schedule. Upload a new scan to update this machine.", nil
	}
	reqs, err := s.Scans.Queue.List(ctx, workspaceID, &assetID, time.Time{}, 100)
	if err != nil {
		return false, "", err
	}
	for _, r := range reqs {
		if r.Status == ports.ScanSucceeded {
			return true, "", nil
		}
	}
	return false, notSchedulableReason, nil
}

func (s *Service) GetSchedule(ctx context.Context, workspaceID, assetID uuid.UUID) (ScheduleView, error) {
	if _, err := s.Assets.GetAsset(ctx, workspaceID, assetID); err != nil {
		return ScheduleView{}, err
	}
	var v ScheduleView
	ok, reason, err := s.Schedulable(ctx, workspaceID, assetID)
	if err != nil {
		return ScheduleView{}, err
	}
	v.Schedulable, v.Reason = ok, reason
	sched, err := s.Repo.GetSchedule(ctx, workspaceID, assetID)
	switch {
	case err == nil:
		v.Schedule = &sched
	case !errors.Is(err, ports.ErrNotFound):
		return ScheduleView{}, err
	}
	if v.Recent, err = s.Repo.ListScheduledScans(ctx, workspaceID, assetID, 10); err != nil {
		return ScheduleView{}, err
	}
	return v, nil
}

// ScheduleInput is a schedule as the console sends it.
type ScheduleInput struct {
	Cadence  continuous.Cadence
	Weekday  *int
	Time     string // "HH:MM", local to Timezone
	Timezone string
	Enabled  bool
}

// PutSchedule sets (or replaces) the machine's schedule.
func (s *Service) PutSchedule(ctx context.Context, actorID, workspaceID, assetID uuid.UUID, in ScheduleInput) (continuous.ScanSchedule, error) {
	if _, err := s.Assets.GetAsset(ctx, workspaceID, assetID); err != nil {
		return continuous.ScanSchedule{}, err
	}
	ok, _, err := s.Schedulable(ctx, workspaceID, assetID)
	if err != nil {
		return continuous.ScanSchedule{}, err
	}
	if !ok {
		return continuous.ScanSchedule{}, ErrNotSchedulable
	}
	minute, err := continuous.ParseTimeOfDay(in.Time)
	if err != nil {
		return continuous.ScanSchedule{}, err
	}
	sched := continuous.ScanSchedule{
		WorkspaceID: workspaceID, AssetID: assetID, Cadence: in.Cadence, MinuteOfDay: minute,
		Timezone: strings.TrimSpace(in.Timezone), Enabled: in.Enabled, CreatedBy: actorID, UpdatedBy: actorID,
	}
	if sched.Timezone == "" {
		sched.Timezone = "UTC"
	}
	if in.Weekday != nil {
		if *in.Weekday < 0 || *in.Weekday > 6 {
			return continuous.ScanSchedule{}, fmt.Errorf("%w: weekday must be 0 (Sunday) to 6", continuous.ErrInvalidSchedule)
		}
		wd := time.Weekday(*in.Weekday)
		sched.Weekday = &wd
	}
	if sched.NextRunAt, err = sched.Next(s.now()); err != nil {
		return continuous.ScanSchedule{}, err
	}
	stored, err := s.Repo.PutSchedule(ctx, sched)
	if err != nil {
		return continuous.ScanSchedule{}, err
	}
	meta := map[string]any{"asset_id": assetID.String(), "cadence": string(sched.Cadence), "time": in.Time, "timezone": sched.Timezone, "enabled": sched.Enabled}
	if sched.Weekday != nil {
		meta["weekday"] = int(*sched.Weekday)
	}
	if _, err := s.Audit.Record(ctx, workspaceID, &actorID, "scan_schedule.set", "asset", assetID.String(), meta); err != nil {
		return continuous.ScanSchedule{}, err
	}
	return stored, nil
}

func (s *Service) DeleteSchedule(ctx context.Context, actorID, workspaceID, assetID uuid.UUID) error {
	if err := s.Repo.DeleteSchedule(ctx, workspaceID, assetID); err != nil {
		return err
	}
	_, err := s.Audit.Record(ctx, workspaceID, &actorID, "scan_schedule.delete", "asset", assetID.String(), nil)
	return err
}

// ---- Proven fixes ---------------------------------------------------------

// machineTwins are the twins built from the machine's snapshots.
func (s *Service) machineTwins(ctx context.Context, workspaceID, assetID uuid.UUID) ([]twin.Twin, error) {
	snaps, err := s.Assets.ListSnapshots(ctx, workspaceID, assetID)
	if err != nil {
		return nil, err
	}
	ids := map[uuid.UUID]bool{}
	for _, sn := range snaps {
		ids[sn.ID] = true
	}
	all, err := s.Twins.List(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var out []twin.Twin
	for _, t := range all {
		if ids[t.SnapshotID] {
			out = append(out, t)
		}
	}
	return out, nil
}

// ProvenFixes is what the machine's twins proved, from every fix-verifying
// run on them.
func (s *Service) ProvenFixes(ctx context.Context, workspaceID, assetID uuid.UUID) ([]continuous.ProvenFix, []twin.Twin, error) {
	if _, err := s.Assets.GetAsset(ctx, workspaceID, assetID); err != nil {
		return nil, nil, err
	}
	twins, err := s.machineTwins(ctx, workspaceID, assetID)
	if err != nil {
		return nil, nil, err
	}
	ids := map[uuid.UUID]bool{}
	for _, t := range twins {
		ids[t.ID] = true
	}
	runs, err := s.Runs.List(ctx, workspaceID, 100)
	if err != nil {
		return nil, nil, err
	}
	runs = slices.DeleteFunc(runs, func(r emulation.Run) bool { return !ids[r.TwinID] })
	return continuous.ProvenFixes(runs), twins, nil
}

// ---- Standing authorisations ---------------------------------------------

// AuthorisationInput is what an approver signs.
type AuthorisationInput struct {
	AssetID       uuid.UUID
	TwinID        uuid.UUID
	ControlIDs    []string
	MaxRuns       int
	Period        continuous.Period
	ValidateEvery *continuous.Period
	ExpiresInDays int
	Note          string
	Acknowledged  bool
}

// CreateAuthorisation records an approver's standing authorisation. The
// proving tests are worked out here, from the machine's own runs, and
// pinned: the caller names fixes, never tests.
func (s *Service) CreateAuthorisation(ctx context.Context, actor iam.Membership, in AuthorisationInput) (continuous.Authorisation, error) {
	if !iam.Can(actor, iam.CapRunEmulation) {
		return continuous.Authorisation{}, ErrNotApprover
	}
	if !in.Acknowledged {
		return continuous.Authorisation{}, ErrNotAcknowledged
	}
	ws := actor.WorkspaceID
	proven, twins, err := s.ProvenFixes(ctx, ws, in.AssetID)
	if err != nil {
		return continuous.Authorisation{}, err
	}
	var tw *twin.Twin
	for i := range twins {
		if twins[i].ID == in.TwinID && twins[i].State != twin.StateDestroyed {
			tw = &twins[i]
		}
	}
	if tw == nil {
		return continuous.Authorisation{}, ErrTwinNotOfMachine
	}
	controls := dedupe(in.ControlIDs)
	for _, c := range controls {
		if !slices.ContainsFunc(proven, func(p continuous.ProvenFix) bool { return p.ControlID == c && p.Retestable() }) {
			return continuous.Authorisation{}, fmt.Errorf("%w (%s)", ErrNotProven, c)
		}
	}
	tests := continuous.ProvingTestsFor(proven, controls)
	if len(tests) > emulation.MaxTestsPerRun {
		return continuous.Authorisation{}, ErrTooManyTests
	}
	now := s.now()
	if in.ExpiresInDays < 1 || in.ExpiresInDays > continuous.MaxAuthorisationDays {
		return continuous.Authorisation{}, fmt.Errorf("%w: it can last 1 to %d days", continuous.ErrInvalidAuthorisation, continuous.MaxAuthorisationDays)
	}
	a := continuous.Authorisation{
		WorkspaceID: ws, AssetID: in.AssetID, TwinID: tw.ID, ControlIDs: controls, TestGUIDs: tests,
		MaxRuns: in.MaxRuns, Period: in.Period, ValidateEvery: in.ValidateEvery,
		Statement: continuous.StandingStatement, Note: strings.TrimSpace(in.Note),
		CreatedBy: actor.UserID, ExpiresAt: now.Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour),
	}
	if a.ValidateEvery != nil {
		first := now.Add(a.ValidateEvery.Duration())
		a.NextValidationAt = &first
	}
	if err := a.Validate(now); err != nil {
		return continuous.Authorisation{}, err
	}
	stored, err := s.Repo.CreateAuthorisation(ctx, a, now)
	if err != nil {
		return continuous.Authorisation{}, err
	}
	meta := map[string]any{
		"asset_id": in.AssetID.String(), "twin_id": tw.ID.String(), "controls": controls, "tests": tests,
		"max_runs": a.MaxRuns, "period": string(a.Period), "expires_at": a.ExpiresAt.UTC().Format(time.RFC3339),
		"statement": continuous.StandingStatement,
	}
	if a.ValidateEvery != nil {
		meta["validate_every"] = string(*a.ValidateEvery)
	}
	if _, err := s.Audit.Record(ctx, ws, &actor.UserID, "standing_authorisation.create", "standing_authorisation", stored.ID.String(), meta); err != nil {
		return continuous.Authorisation{}, err
	}
	return stored, nil
}

// AuthorisationView is an authorisation with the runs started under it.
type AuthorisationView struct {
	continuous.Authorisation
	Runs []continuous.StandingRun
}

func (s *Service) ListAuthorisations(ctx context.Context, workspaceID uuid.UUID, assetID *uuid.UUID) ([]AuthorisationView, error) {
	list, err := s.Repo.ListAuthorisations(ctx, workspaceID, assetID)
	if err != nil {
		return nil, err
	}
	out := make([]AuthorisationView, 0, len(list))
	for _, a := range list {
		runs, err := s.Repo.ListStandingRuns(ctx, workspaceID, a.ID, 20)
		if err != nil {
			return nil, err
		}
		out = append(out, AuthorisationView{Authorisation: a, Runs: runs})
	}
	return out, nil
}

// RevokeAuthorisation ends an authorisation now. Revoking is always
// allowed to an approver, and never starts or stops anything itself (a
// run already going is stopped with its kill switch).
func (s *Service) RevokeAuthorisation(ctx context.Context, actor iam.Membership, id uuid.UUID) (continuous.Authorisation, error) {
	if !iam.Can(actor, iam.CapRunEmulation) {
		return continuous.Authorisation{}, ErrNotApprover
	}
	a, err := s.Repo.RevokeAuthorisation(ctx, actor.WorkspaceID, id, actor.UserID, s.now())
	if err != nil {
		return continuous.Authorisation{}, err
	}
	if _, err := s.Audit.Record(ctx, actor.WorkspaceID, &actor.UserID, "standing_authorisation.revoke", "standing_authorisation", id.String(), map[string]any{"asset_id": a.AssetID.String()}); err != nil {
		return continuous.Authorisation{}, err
	}
	return a, nil
}

// startUnder starts a run of tests under a, if a still allows it. It
// never returns an error for a refusal: the reason is the detail, and a
// refusal is audited like a start.
func (s *Service) startUnder(ctx context.Context, a continuous.Authorisation, reason continuous.RunReason, controls, tests []string) (runID *uuid.UUID, started bool, detail string) {
	ws := a.WorkspaceID
	defer func() {
		meta := map[string]any{
			"reason": string(reason), "approver_id": a.CreatedBy.String(), "controls": controls, "tests": tests,
			"started": started, "detail": detail,
		}
		if runID != nil {
			meta["run_id"] = runID.String()
		}
		// The server is the actor: nobody clicked. The approver whose
		// standing authorisation allowed it is in the metadata and is the
		// run's own "authorised by".
		_, _ = s.Audit.Record(context.WithoutCancel(ctx), ws, nil, "standing_authorisation.run", "standing_authorisation", a.ID.String(), meta)
	}()

	now := s.now()
	if !a.Active(now) {
		return nil, false, "the authorisation has expired or been revoked"
	}
	tests = a.Restrict(tests)
	if len(tests) == 0 {
		return nil, false, "none of the tests is covered by the authorisation"
	}
	m, err := s.Members.CurrentMembership(ctx, ws, a.CreatedBy)
	if err != nil || !iam.Can(m, iam.CapRunEmulation) {
		return nil, false, "the approver who signed it is no longer an approver in this workspace"
	}
	sr, err := s.Repo.ReserveRun(ctx, ws, a.ID, reason, controls, now)
	switch {
	case errors.Is(err, ports.ErrRunLimitReached):
		return nil, false, fmt.Sprintf("the limit of %d runs per %s is used up", a.MaxRuns, a.Period)
	case errors.Is(err, ports.ErrAuthorisationInactive):
		return nil, false, "the authorisation has expired or been revoked"
	case err != nil:
		return nil, false, "the run could not be reserved: " + err.Error()
	}

	run, err := s.Starter.Start(ctx, a.CreatedBy, ws, true, appemulation.Request{
		TwinID: a.TwinID, TestGUIDs: tests, Acknowledged: true, VerifyFixes: true,
	})
	switch {
	case err == nil:
		id := run.ID
		runID, started, detail = &id, true, fmt.Sprintf("re-running %d proving tests with fix verification", len(tests))
	case errors.Is(err, appemulation.ErrPreflightFailed):
		id := run.ID
		runID, detail = &id, "preflight refused the run; nothing was executed"
	case errors.Is(err, ports.ErrTwinBusy):
		detail = "the twin was busy with another run; nothing was executed"
	default:
		detail = "the run could not start: " + err.Error()
	}
	if aerr := s.Repo.AttachRun(context.WithoutCancel(ctx), ws, sr.ID, runID, detail); aerr != nil {
		s.log().Warn("recording a standing run failed", "authorisation", a.ID, "error", aerr)
	}
	return runID, started, detail
}

// activeFor is the machine's active authorisation, if any.
func (s *Service) activeFor(ctx context.Context, workspaceID, assetID uuid.UUID) (*continuous.Authorisation, error) {
	list, err := s.Repo.ListAuthorisations(ctx, workspaceID, &assetID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range list {
		if list[i].Active(now) {
			return &list[i], nil
		}
	}
	return nil, nil
}

// ---- The scheduler --------------------------------------------------------

const (
	claimLease = 5 * time.Minute
	batch      = 20
)

// Tick does whatever is due: queue scheduled scans, check the finished
// ones, and start "keep validating" runs. It is safe to call from every
// API replica at once; each row is claimed by one.
func (s *Service) Tick(ctx context.Context) error {
	return errors.Join(s.queueDueScans(ctx), s.checkFinishedScans(ctx), s.runDueValidations(ctx))
}

func (s *Service) queueDueScans(ctx context.Context) error {
	due, err := s.Repo.ClaimDueSchedules(ctx, claimLease, batch)
	if err != nil {
		return fmt.Errorf("claim due schedules: %w", err)
	}
	var errs []error
	for _, d := range due {
		errs = append(errs, s.queueOne(ctx, d))
	}
	return errors.Join(errs...)
}

func (s *Service) queueOne(ctx context.Context, d ports.Due) error {
	sched, err := s.Repo.GetScheduleByID(ctx, d.WorkspaceID, d.ID)
	if err != nil {
		return err
	}
	now := s.now()
	next, err := sched.Next(now)
	if err != nil {
		// A schedule that can no longer be computed (a time zone removed
		// from the database) is pushed a day on rather than retried hot.
		next = now.Add(24 * time.Hour)
	}
	result := "queued"
	var req ports.ScanRequest
	ok, reason, err := s.Schedulable(ctx, d.WorkspaceID, sched.AssetID)
	switch {
	case err != nil:
		result = "not queued: " + err.Error()
	case !ok:
		result = "not queued: " + reason
	default:
		req, err = s.Scans.Request(ctx, sched.UpdatedBy, d.WorkspaceID, sched.AssetID)
		switch {
		case errors.Is(err, appscans.ErrUnavailable):
			_, why := s.Scans.Status(ctx)
			result = "not queued: nothing could scan the PC at that time (" + why + ")"
		case err != nil:
			result = "not queued: " + err.Error()
		default:
			err = s.Repo.RecordScheduledScan(ctx, ports.ScheduledScan{
				ScanRequestID: req.ID, WorkspaceID: d.WorkspaceID, ScheduleID: &sched.ID, AssetID: sched.AssetID,
			})
			if err != nil {
				result = "queued, but not recorded: " + err.Error()
			}
		}
	}
	meta := map[string]any{"asset_id": sched.AssetID.String(), "result": result}
	if req.ID != uuid.Nil {
		meta["scan_id"] = req.ID.String()
	}
	_, _ = s.Audit.Record(ctx, d.WorkspaceID, nil, "scan_schedule.run", "asset", sched.AssetID.String(), meta)
	return s.Repo.ScheduleRan(ctx, d.WorkspaceID, sched.ID, now, next, truncate(result, 500))
}

func (s *Service) checkFinishedScans(ctx context.Context) error {
	due, err := s.Repo.ClaimFinishedScheduledScans(ctx, claimLease, batch)
	if err != nil {
		return fmt.Errorf("claim finished scans: %w", err)
	}
	var errs []error
	for _, d := range due {
		errs = append(errs, s.CheckScan(ctx, d.WorkspaceID, d.ID))
	}
	return errors.Join(errs...)
}

// CheckScan compares a finished scheduled scan with the machine's scan
// before it and acts on any proven fix it undid: a re-test under the
// machine's standing authorisation, or otherwise an alert only.
func (s *Service) CheckScan(ctx context.Context, workspaceID, scanRequestID uuid.UUID) error {
	ss, err := s.Repo.GetScheduledScan(ctx, workspaceID, scanRequestID)
	if err != nil {
		return err
	}
	res := s.conclude(ctx, ss)
	res.ScanRequestID, res.WorkspaceID = ss.ScanRequestID, ss.WorkspaceID
	meta := map[string]any{"asset_id": ss.AssetID.String(), "scan_id": scanRequestID.String(), "outcome": res.Outcome, "detail": res.Detail, "undone": res.UndoneControls}
	if res.RunID != nil {
		meta["run_id"] = res.RunID.String()
	}
	_, _ = s.Audit.Record(ctx, workspaceID, nil, "scheduled_scan.check", "asset", ss.AssetID.String(), meta)
	return s.Repo.CheckScheduledScan(ctx, res)
}

func (s *Service) conclude(ctx context.Context, ss ports.ScheduledScan) ports.ScheduledScan {
	out := func(outcome, detail string) ports.ScheduledScan {
		return ports.ScheduledScan{Outcome: outcome, Detail: truncate(detail, 2000), UndoneControls: []string{}}
	}
	ws := ss.WorkspaceID
	req, err := s.Scans.Queue.Get(ctx, ws, ss.ScanRequestID)
	if err != nil {
		return out(ports.CheckScanFailed, "the scan request could not be read: "+err.Error())
	}
	if req.Status == ports.ScanFailed {
		return out(ports.CheckScanFailed, "the scan did not complete: "+req.Detail)
	}
	if req.AssessmentID == nil {
		return out(ports.CheckNotComparable, "the scan was stored but not checked, so there is nothing to compare")
	}
	latest, err := s.Assessments.Get(ctx, ws, *req.AssessmentID)
	if err != nil {
		return out(ports.CheckNotComparable, "the scan's checks could not be read: "+err.Error())
	}
	previous, ok, err := s.previousScan(ctx, ws, ss.AssetID, latest)
	if err != nil {
		return out(ports.CheckNotComparable, "the earlier scans could not be read: "+err.Error())
	}
	if !ok {
		return out(ports.CheckNotComparable, "this is the machine's first checked scan; the next one is compared with it")
	}
	_, _, changes, err := s.Assessments.Diff(ctx, ws, previous.ID, latest.ID)
	if errors.Is(err, appassessments.ErrEngineMismatch) {
		return out(ports.CheckNotComparable, "the two scans were checked by different rule versions, so they aren't compared")
	}
	if err != nil {
		return out(ports.CheckNotComparable, "comparing the scans failed: "+err.Error())
	}

	proven, _, err := s.ProvenFixes(ctx, ws, ss.AssetID)
	if err != nil {
		return out(ports.CheckNotComparable, "the machine's proven fixes could not be read: "+err.Error())
	}
	undone := continuous.Undone(changes, proven)
	if len(undone) == 0 {
		if n := continuous.Regressed(changes); n > 0 {
			return out(ports.CheckRegressed, fmt.Sprintf("%d settings got worse since the last scan; none was a fix a twin had proved", n))
		}
		return out(ports.CheckNoChange, "no setting got worse since the last scan")
	}
	ids := make([]string, 0, len(undone))
	var retestable []string
	for _, p := range undone {
		ids = append(ids, p.ControlID)
		if p.Retestable() {
			retestable = append(retestable, p.ControlID)
		}
	}
	res := out(ports.CheckUndoneAlert, "")
	res.UndoneControls = ids
	what := fmt.Sprintf("%d proven fix(es) undone: %s", len(ids), strings.Join(ids, ", "))

	auth, err := s.activeFor(ctx, ws, ss.AssetID)
	if err != nil {
		res.Detail = what + ". The machine's standing authorisation could not be read, so nothing was re-tested."
		return res
	}
	covered := []string{}
	if auth != nil {
		covered = auth.Covers(retestable)
	}
	if len(covered) == 0 {
		switch {
		case len(retestable) == 0:
			res.Detail = what + ". Their proof came from the twin's own check, not an attack, so there is no test to re-run."
		case auth == nil:
			res.Detail = what + ". No standing authorisation covers this machine, so nothing was re-tested: an approver can re-test now."
		default:
			res.Detail = what + ". The machine's standing authorisation doesn't name these fixes, so nothing was re-tested: an approver can re-test now."
		}
		return res
	}
	runID, started, detail := s.startUnder(ctx, *auth, continuous.ReasonRegression, covered, continuous.ProvingTestsFor(proven, covered))
	res.RunID = runID
	if started {
		res.Outcome, res.Detail = ports.CheckRetestStarted, what+". Under the standing authorisation: "+detail+"."
	} else {
		res.Outcome, res.Detail = ports.CheckRetestRefused, what+". The standing authorisation applied but the re-test did not run: "+detail+"."
	}
	return res
}

// previousScan is the machine's newest checked scan of a different
// snapshot taken before latest (twin checks left out).
func (s *Service) previousScan(ctx context.Context, workspaceID, assetID uuid.UUID, latest compliance.Assessment) (compliance.Assessment, bool, error) {
	hist, err := s.Assessments.ListForAsset(ctx, workspaceID, assetID)
	if err != nil {
		return compliance.Assessment{}, false, err
	}
	for _, a := range hist { // newest first
		if a.TwinID != nil || a.SnapshotID == latest.SnapshotID || !a.CreatedAt.Before(latest.CreatedAt) {
			continue
		}
		return a, true, nil
	}
	return compliance.Assessment{}, false, nil
}

func (s *Service) runDueValidations(ctx context.Context) error {
	due, err := s.Repo.ClaimDueValidations(ctx, batch)
	if err != nil {
		return fmt.Errorf("claim due validations: %w", err)
	}
	for _, d := range due {
		a, err := s.Repo.GetAuthorisation(ctx, d.WorkspaceID, d.ID)
		if err != nil {
			s.log().Warn("reading a due authorisation failed", "authorisation", d.ID, "error", err)
			continue
		}
		s.startUnder(ctx, a, continuous.ReasonKeepValidating, a.ControlIDs, a.TestGUIDs)
	}
	return nil
}

func dedupe(in []string) []string {
	var out []string
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return out
}

// truncate cuts s to at most n bytes without splitting a character.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := 0
	for i := range s {
		if i > n {
			break
		}
		cut = i
	}
	return s[:cut]
}
