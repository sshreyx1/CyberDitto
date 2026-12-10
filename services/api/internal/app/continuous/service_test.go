package continuous

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// alwaysScanner stands in for the PC's scanner: available, never used
// (the tests finish scans themselves).
type alwaysScanner struct{}

func (alwaysScanner) Available() (bool, string)            { return true, "" }
func (alwaysScanner) Scan(context.Context) ([]byte, error) { return nil, errors.New("not used") }

type members struct {
	mu sync.Mutex
	m  map[uuid.UUID]iam.Membership
}

func (s *members) CurrentMembership(_ context.Context, ws, user uuid.UUID) (iam.Membership, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.m[user]
	if !ok || m.WorkspaceID != ws {
		return iam.Membership{}, ports.ErrNotFound
	}
	return m, nil
}

// recordingStarter wraps the real emulation service and records calls.
type recordingStarter struct {
	S     *appemulation.Service
	mu    sync.Mutex
	calls []appemulation.Request
}

func (r *recordingStarter) Start(ctx context.Context, actor, ws uuid.UUID, approver bool, req appemulation.Request) (emulation.Run, error) {
	r.mu.Lock()
	r.calls = append(r.calls, req)
	r.mu.Unlock()
	run, err := r.S.Start(ctx, actor, ws, approver, req)
	r.S.Wait()
	return run, err
}

type world struct {
	t        *testing.T
	ctx      context.Context
	svc      *Service
	repo     *fake.ContinuousRepo
	scans    *appscans.Service
	queue    *fake.ScanQueue
	assessR  *fake.AssessmentRepo
	assetR   *fake.AssetRepo
	runs     *fake.RunRepo
	audit    *fake.AuditRepo
	starter  *recordingStarter
	members  *members
	now      time.Time
	ws       uuid.UUID
	approver iam.Membership
	asset    uuid.UUID
	twin     twin.Twin
	snapOld  uuid.UUID
	guid     string
}

func (w *world) clock() time.Time { return w.now }

const control = "CD-LSA-001"

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	w := &world{t: t, ctx: ctx, now: time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC), ws: uuid.New()}
	w.assetR = fake.NewAssetRepo()
	w.assessR = fake.NewAssessmentRepo(w.assetR)
	w.audit = fake.NewAuditRepo()
	w.queue = fake.NewScanQueue()
	twins := fake.NewTwinRepo()
	w.runs = fake.NewRunRepo()
	assetsSvc := appassets.NewService(w.assetR, w.audit)
	w.scans = &appscans.Service{Queue: w.queue, Assets: assetsSvc, Local: alwaysScanner{}}
	catalog := atomic.Load()
	for _, tst := range catalog.Tests() {
		if tst.RiskTier != emulation.TierDestructive {
			w.guid = tst.GUID
			break
		}
	}
	emu := appemulation.NewService(catalog, w.runs, twins, &fake.LabProvider{}, "fake", w.audit)
	w.starter = &recordingStarter{S: emu}
	w.approver = iam.Membership{WorkspaceID: w.ws, UserID: uuid.New(), Role: iam.RoleAdmin, Approver: true}
	w.members = &members{m: map[uuid.UUID]iam.Membership{w.approver.UserID: w.approver}}
	w.repo = fake.NewContinuousRepo(w.queue)
	w.repo.Now = w.clock
	w.svc = &Service{
		Repo: w.repo, Scans: w.scans, Assets: w.assetR,
		Assessments: appassessments.NewService(w.assessR, w.assetR, twins, w.audit),
		Twins:       twins, Runs: w.runs, Starter: w.starter, Members: w.members, Audit: w.audit, Now: w.clock,
	}

	a, _ := w.assetR.CreateAsset(ctx, w.ws, "laptop")
	w.asset = a.ID
	old, _ := w.assetR.CreateSnapshot(ctx, w.ws, a.ID, []byte("{}"), "x")
	w.snapOld = old.ID
	w.assess(old.ID, compliance.StatusPass)
	tw, _ := twins.Create(ctx, w.ws, old.ID, "fake")
	w.twin, _ = twins.UpdateState(ctx, w.ws, tw.ID, twin.StateReady)

	// A completed fix-verifying run on the twin proved the control with
	// the catalog test.
	run, _ := w.runs.Create(ctx, emulation.Run{WorkspaceID: w.ws, TwinID: w.twin.ID, Status: emulation.RunRunning, VerifyFixes: true})
	_ = w.runs.SetVerification(ctx, w.ws, run.ID, emulation.Verification{
		Status:   emulation.VerifyCompleted,
		Tests:    []emulation.TestChange{{TestGUID: w.guid, TestName: "attack", Before: emulation.OutcomeMissed, After: emulation.OutcomeBlocked, Improved: true, Fixes: []string{control}}},
		Controls: []emulation.ControlChange{{ControlID: control, Title: "LSA protection", Automated: true, Before: "fail", After: "pass"}},
	})
	_ = w.runs.Finish(ctx, w.ws, run.ID, emulation.RunCompleted, "", w.now.Add(-time.Hour))

	// "Scan this PC" has scanned this machine before.
	w.finishNextScan(old.ID, nil)
	return w
}

func (w *world) assess(snapshotID uuid.UUID, status compliance.Status) compliance.Assessment {
	a, err := w.assessR.Create(w.ctx, compliance.Assessment{
		WorkspaceID: w.ws, SnapshotID: snapshotID, Engine: "native", EngineVersion: "1",
		Findings: []compliance.Finding{{ControlID: control, Title: "LSA protection", Severity: compliance.SeverityHigh, Status: status}},
	}, w.approver.UserID)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

// finishNextScan plays the scanner: it claims the oldest queued scan (or
// queues one) and finishes it with the snapshot and assessment given.
func (w *world) finishNextScan(snapshotID uuid.UUID, assessmentID *uuid.UUID) uuid.UUID {
	w.t.Helper()
	c, _ := w.queue.Claim(w.ctx, "scanner", time.Minute)
	if c == nil {
		if _, err := w.queue.Request(w.ctx, w.ws, w.asset, w.approver.UserID); err != nil {
			w.t.Fatal(err)
		}
		c, _ = w.queue.Claim(w.ctx, "scanner", time.Minute)
	}
	if ok, err := w.queue.Finish(w.ctx, c.ID, "scanner", ports.ScanResult{SnapshotID: &snapshotID, AssessmentID: assessmentID}); !ok || err != nil {
		w.t.Fatalf("finish scan: %v %v", ok, err)
	}
	return c.ID
}

// scheduledScanUndoingTheFix runs the schedule once: the scan it queues
// comes back with the control failing.
func (w *world) scheduledScanUndoingTheFix() ports.ScheduledScan {
	w.t.Helper()
	if _, err := w.svc.PutSchedule(w.ctx, w.approver.UserID, w.ws, w.asset, ScheduleInput{Cadence: continuous.Daily, Time: "09:00", Timezone: "UTC", Enabled: true}); err != nil {
		w.t.Fatal(err)
	}
	w.now = w.now.Add(2 * time.Hour) // past 09:00
	if err := w.svc.Tick(w.ctx); err != nil {
		w.t.Fatal(err)
	}
	reqs, _ := w.queue.List(w.ctx, w.ws, &w.asset, time.Time{}, 10)
	if !slices.ContainsFunc(reqs, func(r ports.ScanRequest) bool { return r.Status == ports.ScanQueued }) {
		w.t.Fatalf("the schedule queued no scan: %+v", reqs)
	}
	snap, _ := w.assetR.CreateSnapshot(w.ctx, w.ws, w.asset, []byte("{}"), "y")
	a := w.assess(snap.ID, compliance.StatusFail)
	id := w.finishNextScan(snap.ID, &a.ID)
	if err := w.svc.Tick(w.ctx); err != nil {
		w.t.Fatal(err)
	}
	ss, err := w.repo.GetScheduledScan(w.ctx, w.ws, id)
	if err != nil || ss.CheckedAt == nil {
		w.t.Fatalf("scheduled scan not checked: %+v %v", ss, err)
	}
	return ss
}

func (w *world) authorise(mut func(*AuthorisationInput)) continuous.Authorisation {
	w.t.Helper()
	in := AuthorisationInput{AssetID: w.asset, TwinID: w.twin.ID, ControlIDs: []string{control}, MaxRuns: 1, Period: continuous.PerDay, ExpiresInDays: 30, Acknowledged: true}
	if mut != nil {
		mut(&in)
	}
	a, err := w.svc.CreateAuthorisation(w.ctx, w.approver, in)
	if err != nil {
		w.t.Fatal(err)
	}
	return a
}

func (w *world) audited(action string) int {
	evs, _ := w.audit.List(w.ctx, w.ws, 1000, 0)
	n := 0
	for _, e := range evs {
		if e.Action == action {
			n++
		}
	}
	return n
}

func TestUploadOnlyMachineCannotBeScheduled(t *testing.T) {
	w := newWorld(t)
	other, _ := w.assetR.CreateAsset(w.ctx, w.ws, "uploaded")
	v, err := w.svc.GetSchedule(w.ctx, w.ws, other.ID)
	if err != nil || v.Schedulable || v.Reason == "" {
		t.Fatalf("view = %+v, %v", v, err)
	}
	_, err = w.svc.PutSchedule(w.ctx, w.approver.UserID, w.ws, other.ID, ScheduleInput{Cadence: continuous.Daily, Time: "09:00", Enabled: true})
	if !errors.Is(err, ErrNotSchedulable) {
		t.Fatalf("PutSchedule = %v", err)
	}
}

func TestRegressionWithoutAuthorisationOnlyAlerts(t *testing.T) {
	w := newWorld(t)
	ss := w.scheduledScanUndoingTheFix()
	if ss.Outcome != ports.CheckUndoneAlert || !slices.Equal(ss.UndoneControls, []string{control}) || ss.RunID != nil {
		t.Fatalf("check = %+v", ss)
	}
	if len(w.starter.calls) != 0 {
		t.Fatal("a run started without a standing authorisation")
	}
	if w.audited("scan_schedule.run") != 1 || w.audited("scheduled_scan.check") != 1 {
		t.Fatal("schedule run or check not audited")
	}
	v, _ := w.svc.GetSchedule(w.ctx, w.ws, w.asset)
	if v.Schedule == nil || v.Schedule.LastResult != "queued" || !v.Schedule.NextRunAt.After(w.now) {
		t.Fatalf("schedule not moved on: %+v", v.Schedule)
	}
}

func TestRegressionUnderAuthorisationRetestsExactlyTheProvingTests(t *testing.T) {
	w := newWorld(t)
	a := w.authorise(nil)
	if !slices.Equal(a.TestGUIDs, []string{w.guid}) {
		t.Fatalf("pinned tests = %v", a.TestGUIDs)
	}
	ss := w.scheduledScanUndoingTheFix()
	if ss.Outcome != ports.CheckRetestStarted || ss.RunID == nil {
		t.Fatalf("check = %+v", ss)
	}
	if len(w.starter.calls) != 1 {
		t.Fatalf("calls = %d", len(w.starter.calls))
	}
	req := w.starter.calls[0]
	if req.TwinID != w.twin.ID || !slices.Equal(req.TestGUIDs, []string{w.guid}) || req.ScenarioID != "" || len(req.ScenarioIDs) != 0 || !req.VerifyFixes || !req.Acknowledged {
		t.Fatalf("request = %+v", req)
	}
	run, _ := w.runs.Get(w.ctx, w.ws, *ss.RunID)
	if run.AuthorisedBy != w.approver.UserID || run.Status == emulation.RunPreflightFailed {
		t.Fatalf("run = %+v (preflight %+v)", run, run.Preflight)
	}
	if w.audited("standing_authorisation.run") != 1 || w.audited("emulation.run.create") != 1 {
		t.Fatal("the standing run is not in the audit log")
	}
}

func TestRetestRefusals(t *testing.T) {
	t.Run("limit", func(t *testing.T) {
		w := newWorld(t)
		a := w.authorise(nil) // one run a day
		if _, err := w.repo.ReserveRun(w.ctx, w.ws, a.ID, continuous.ReasonRegression, nil, w.now); err != nil {
			t.Fatal(err)
		}
		ss := w.scheduledScanUndoingTheFix()
		if ss.Outcome != ports.CheckRetestRefused || len(w.starter.calls) != 0 {
			t.Fatalf("check = %+v, calls %d", ss, len(w.starter.calls))
		}
	})
	t.Run("approver withdrawn", func(t *testing.T) {
		w := newWorld(t)
		w.authorise(nil)
		w.members.mu.Lock()
		m := w.approver
		m.Approver = false
		w.members.m[m.UserID] = m
		w.members.mu.Unlock()
		ss := w.scheduledScanUndoingTheFix()
		if ss.Outcome != ports.CheckRetestRefused || len(w.starter.calls) != 0 {
			t.Fatalf("check = %+v", ss)
		}
	})
	t.Run("revoked", func(t *testing.T) {
		w := newWorld(t)
		a := w.authorise(nil)
		if _, err := w.svc.RevokeAuthorisation(w.ctx, w.approver, a.ID); err != nil {
			t.Fatal(err)
		}
		ss := w.scheduledScanUndoingTheFix()
		if ss.Outcome != ports.CheckUndoneAlert || len(w.starter.calls) != 0 {
			t.Fatalf("check = %+v", ss)
		}
	})
}

func TestCreateAuthorisationRules(t *testing.T) {
	w := newWorld(t)
	base := AuthorisationInput{AssetID: w.asset, TwinID: w.twin.ID, ControlIDs: []string{control}, MaxRuns: 1, Period: continuous.PerDay, ExpiresInDays: 30, Acknowledged: true}
	analyst := iam.Membership{WorkspaceID: w.ws, UserID: uuid.New(), Role: iam.RoleAnalyst}
	if _, err := w.svc.CreateAuthorisation(w.ctx, analyst, base); !errors.Is(err, ErrNotApprover) {
		t.Fatalf("non-approver: %v", err)
	}
	cases := map[string]func(*AuthorisationInput){
		"unacknowledged": func(in *AuthorisationInput) { in.Acknowledged = false },
		"unproven fix":   func(in *AuthorisationInput) { in.ControlIDs = []string{"CD-NOPE"} },
		"foreign twin":   func(in *AuthorisationInput) { in.TwinID = uuid.New() },
		"91 days":        func(in *AuthorisationInput) { in.ExpiresInDays = 91 },
		"zero runs":      func(in *AuthorisationInput) { in.MaxRuns = 0 },
	}
	for name, mut := range cases {
		in := base
		mut(&in)
		if _, err := w.svc.CreateAuthorisation(w.ctx, w.approver, in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := w.svc.CreateAuthorisation(w.ctx, w.approver, base); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.CreateAuthorisation(w.ctx, w.approver, base); !errors.Is(err, ports.ErrActiveAuthorisationExists) {
		t.Fatalf("second active authorisation: %v", err)
	}
	if w.audited("standing_authorisation.create") != 1 {
		t.Fatal("creation not audited")
	}
}

func TestKeepValidating(t *testing.T) {
	w := newWorld(t)
	day := continuous.PerDay
	w.authorise(func(in *AuthorisationInput) { in.ValidateEvery = &day; in.MaxRuns = 2 })
	if err := w.svc.Tick(w.ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.starter.calls) != 0 {
		t.Fatal("validated before the interval")
	}
	w.now = w.now.Add(25 * time.Hour)
	if err := w.svc.Tick(w.ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.starter.calls) != 1 || !slices.Equal(w.starter.calls[0].TestGUIDs, []string{w.guid}) {
		t.Fatalf("calls = %+v", w.starter.calls)
	}
	// Not again until the next interval.
	if err := w.svc.Tick(w.ctx); err != nil {
		t.Fatal(err)
	}
	if len(w.starter.calls) != 1 {
		t.Fatal("validated twice in one interval")
	}
	// After it expires, never.
	w.now = w.now.Add(40 * 24 * time.Hour)
	_ = w.svc.Tick(w.ctx)
	if len(w.starter.calls) != 1 {
		t.Fatal("validated after expiry")
	}
}

func TestProvenFixesView(t *testing.T) {
	w := newWorld(t)
	fixes, twins, err := w.svc.ProvenFixes(w.ctx, w.ws, w.asset)
	if err != nil || len(fixes) != 1 || len(twins) != 1 || fixes[0].ControlID != control || !fixes[0].Retestable() {
		t.Fatalf("fixes = %+v, twins = %d, %v", fixes, len(twins), err)
	}
	if _, _, err := w.svc.ProvenFixes(w.ctx, uuid.New(), w.asset); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("another workspace read the machine: %v", err)
	}
}
