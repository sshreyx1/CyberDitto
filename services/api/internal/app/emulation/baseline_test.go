package emulation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// breakingLab is a twin that is hardened as copied, and that a baseline
// weakens: applying settings makes it report the weak snapshot, and
// attacks it blocked go unnoticed afterwards.
type breakingLab struct {
	fake.LabProvider
	weak, hardened asset.Document

	mu      sync.Mutex
	applied []protocol.Setting
}

func (l *breakingLab) Collect(context.Context, uuid.UUID) (asset.Document, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.applied != nil {
		return l.weak, nil
	}
	return l.hardened, nil
}

func (l *breakingLab) ApplyFixes(_ context.Context, _ uuid.UUID, s []protocol.Setting) (int, []string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.applied = s
	return 1, []string{"Windows refused one"}, nil
}

func (l *breakingLab) Revert(ctx context.Context, id uuid.UUID) error {
	l.mu.Lock()
	l.applied = nil
	l.mu.Unlock()
	return l.LabProvider.Revert(ctx, id)
}

func (l *breakingLab) Execute(_ context.Context, _ uuid.UUID, t emulation.Test) emulation.Execution {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := emulation.OutcomeBlocked
	if l.applied != nil {
		out = emulation.OutcomeMissed
	}
	now := time.Now()
	return emulation.Execution{TestGUID: t.GUID, TechniqueID: t.TechniqueID, TestName: t.Name, RiskTier: t.RiskTier, Outcome: out, StartedAt: now, FinishedAt: now}
}

type baselineFixture struct {
	svc    *Service
	runs   *fake.RunRepo
	repo   *fake.BaselineRepo
	ws     uuid.UUID
	twinID uuid.UUID
	guid   string
}

func newBaselineFixture(t *testing.T, lab ports.LabProvider) baselineFixture {
	t.Helper()
	ctx := context.Background()
	assets, twins, runs, repo := fake.NewAssetRepo(), fake.NewTwinRepo(), fake.NewRunRepo(), fake.NewBaselineRepo()
	ws := uuid.New()
	a, _ := assets.CreateAsset(ctx, ws, "host")
	snap, _ := assets.CreateSnapshot(ctx, ws, a.ID, []byte(`{}`), "sha")
	tw, _ := twins.Create(ctx, ws, snap.ID, "qemu")
	_, _ = twins.UpdateState(ctx, ws, tw.ID, twin.StateReady)
	catalog := atomic.Load()
	svc := NewService(catalog, runs, twins, lab, "qemu", fake.NewAuditRepo()).WithBaselines(repo)
	t.Cleanup(svc.Wait)
	var guid string
	for _, sc := range catalog.Scenarios() {
		if len(sc.TestGUIDs) > 0 {
			guid = sc.TestGUIDs[0]
			break
		}
	}
	return baselineFixture{svc: svc, runs: runs, repo: repo, ws: ws, twinID: tw.ID, guid: guid}
}

// prove records an earlier fix-verifying run on the twin in which turning
// on process-creation auditing (CD-AUD-001) made guid visible.
func (f baselineFixture) prove(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	run, err := f.runs.Create(ctx, emulation.Run{WorkspaceID: f.ws, TwinID: f.twinID, TestGUIDs: []string{f.guid}, Status: emulation.RunCompleted, VerifyFixes: true})
	if err != nil {
		t.Fatal(err)
	}
	_ = f.runs.SetVerification(ctx, f.ws, run.ID, emulation.Verification{
		Status:   emulation.VerifyCompleted,
		Controls: []emulation.ControlChange{{ControlID: "CD-AUD-001", Automated: true, Before: "fail", After: "pass"}},
		Tests: []emulation.TestChange{{TestGUID: f.guid, TechniqueID: "T0000", TestName: "proving test", Before: emulation.OutcomeMissed, After: emulation.OutcomeLogged,
			NowLogged: true, LoggedBy: []string{emulation.LogProcessCreation}}},
	})
}

func (f baselineFixture) templates(t *testing.T, ids ...string) baseline.Baseline {
	t.Helper()
	b, err := f.svc.CreateBaseline(context.Background(), uuid.New(), f.ws, CreateBaselineRequest{Name: "picked fixes", ControlIDs: ids})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func (f baselineFixture) validate(t *testing.T, b baseline.Baseline, scenarios ...string) (emulation.Run, ports.BaselineValidation) {
	t.Helper()
	run, err := f.svc.StartBaseline(context.Background(), uuid.New(), f.ws, true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, ScenarioIDs: scenarios, Acknowledged: true})
	if err != nil {
		t.Fatal(err)
	}
	f.svc.Wait()
	v, run, _, err := f.svc.GetValidation(context.Background(), f.ws, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return run, v
}

func TestBaseline_GoOnAFixingTwin(t *testing.T) {
	lab := &fixingLab{weak: loadDoc(t, "weak.json"), hardened: loadDoc(t, "hardened.json")}
	f := newBaselineFixture(t, lab)
	if _, pack, err := f.svc.RegressionPack(context.Background(), f.ws, f.twinID); err != nil || len(pack) != 0 {
		t.Fatalf("before any proof: pack = %v, err = %v", pack, err)
	}
	f.prove(t)
	if proven, pack, err := f.svc.RegressionPack(context.Background(), f.ws, f.twinID); err != nil || len(pack) != 1 || pack[0] != f.guid || len(proven) != 1 {
		t.Fatalf("after a proof: pack = %v, proven = %+v, err = %v", pack, proven, err)
	}
	b := f.templates(t, "CD-AUD-001", "CD-LSA-001")
	if b.Status != baseline.StatusReady {
		t.Fatalf("a template baseline should be ready, got %s", b.Status)
	}
	run, v := f.validate(t, b)

	if run.Status != emulation.RunCompleted || run.ScenarioID != "baseline" {
		t.Fatalf("run %s %q: %s", run.Status, run.ScenarioID, run.Detail)
	}
	r := v.Report
	if r.Verdict != baseline.VerdictGo {
		t.Fatalf("verdict %s: %+v", r.Verdict, r.Problems)
	}
	if len(r.RegressionTests) != 1 || r.RegressionTests[0] != f.guid || len(r.Proven) != 1 {
		t.Fatalf("regression pack = %v, proven = %+v", r.RegressionTests, r.Proven)
	}
	// Exactly the baseline's settings were applied, onto a reverted twin.
	if len(lab.applied) != len(b.Plan.Items) {
		t.Fatalf("applied %d settings, the baseline has %d", len(lab.applied), len(b.Plan.Items))
	}
	want := []string{"collect", "execute", "revert", "apply", "collect", "execute", "revert"}
	if len(lab.order) != len(want) {
		t.Fatalf("order = %v", lab.order)
	}
	improved := 0
	for _, c := range r.Controls {
		if c.Effect == "improved" {
			improved++
		}
	}
	if improved == 0 || len(r.Attacks) != 1 || !r.Attacks[0].Regression || r.Attacks[0].Effect != "improved" {
		t.Fatalf("controls %+v attacks %+v", r.Controls, r.Attacks)
	}
}

func TestBaseline_NoGoWhenItBreaksAProvenFix(t *testing.T) {
	lab := &breakingLab{weak: loadDoc(t, "weak.json"), hardened: loadDoc(t, "hardened.json")}
	f := newBaselineFixture(t, lab)
	f.prove(t)
	b := f.templates(t, "CD-LSA-001")
	_, v := f.validate(t, b, "discovery")
	r := v.Report
	if r.Verdict != baseline.VerdictNoGo {
		t.Fatalf("verdict %s: %+v", r.Verdict, r)
	}
	got := map[baseline.ProblemKind]bool{}
	for _, p := range r.Problems {
		got[p.Kind] = true
	}
	for _, k := range []baseline.ProblemKind{baseline.ProblemProvenFixUndone, baseline.ProblemCheckNowFails, baseline.ProblemAttackWorse, baseline.ProblemSettingsRefused} {
		if !got[k] {
			t.Errorf("no %s problem: %+v", k, r.Problems)
		}
	}
	if r.SettingsRefused != 1 || len(r.RefusedErrors) != 1 {
		t.Errorf("refused = %d %v", r.SettingsRefused, r.RefusedErrors)
	}
}

func TestBaseline_FakeLabIsInconclusive(t *testing.T) {
	f := newBaselineFixture(t, &fake.LabProvider{})
	b := f.templates(t, "CD-LSA-001")
	run, v := f.validate(t, b, "discovery")
	if v.Report.Verdict != baseline.VerdictInconclusive || v.Report.Status != emulation.VerifyUnsupported {
		t.Fatalf("report = %+v", v.Report)
	}
	for _, e := range run.Executions {
		if e.Phase == emulation.PhaseAfter {
			t.Fatal("the fake lab ran a second pass without applying anything")
		}
	}
}

const uploadYAML = `cyberditto_baseline: 1
name: From a file
settings:
  - registry: {path: 'HKLM\SYSTEM\CurrentControlSet\Control\Lsa', name: RunAsPPL, value: 1}
`

func TestBaseline_UploadNeedsApproval(t *testing.T) {
	f := newBaselineFixture(t, &fake.LabProvider{})
	ctx := context.Background()
	b, err := f.svc.CreateBaseline(ctx, uuid.New(), f.ws, CreateBaselineRequest{Upload: true, Filename: `C:\x\b.yaml`, Content: []byte(uploadYAML)})
	if err != nil {
		t.Fatal(err)
	}
	if b.Status != baseline.StatusPendingApproval || b.Name != "From a file" || b.Filename != "b.yaml" || len(b.SHA256) != 64 {
		t.Fatalf("baseline = %+v", b)
	}
	if _, err := f.svc.StartBaseline(ctx, uuid.New(), f.ws, true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, ScenarioIDs: []string{"discovery"}, Acknowledged: true}); !errors.Is(err, ErrBaselineNotRunnable) {
		t.Fatalf("unapproved: err = %v", err)
	}
	if _, err := f.svc.ApproveBaseline(ctx, uuid.New(), f.ws, false, b.ID, b.SHA256); !errors.Is(err, ErrNotApprover) {
		t.Fatalf("non-approver: err = %v", err)
	}
	if _, err := f.svc.ApproveBaseline(ctx, uuid.New(), f.ws, true, b.ID, "00"); !errors.Is(err, ports.ErrBaselineChanged) {
		t.Fatalf("wrong digest: err = %v", err)
	}
	if _, err := f.svc.ApproveBaseline(ctx, uuid.New(), uuid.New(), true, b.ID, b.SHA256); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other workspace: err = %v", err)
	}
	ok, err := f.svc.ApproveBaseline(ctx, uuid.New(), f.ws, true, b.ID, b.SHA256)
	if err != nil || ok.Status != baseline.StatusApproved || ok.ApprovedBy == nil {
		t.Fatalf("approve: %+v %v", ok, err)
	}
	if _, err := f.svc.ApproveBaseline(ctx, uuid.New(), f.ws, true, b.ID, b.SHA256); !errors.Is(err, ports.ErrBaselineNotPending) {
		t.Fatalf("twice: err = %v", err)
	}
	if _, err := f.svc.StartBaseline(ctx, uuid.New(), f.ws, true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, ScenarioIDs: []string{"discovery"}, Acknowledged: true}); err != nil {
		t.Fatalf("approved: err = %v", err)
	}
}

func TestBaseline_Refusals(t *testing.T) {
	f := newBaselineFixture(t, &fake.LabProvider{})
	ctx := context.Background()
	var empty *EmptyPlanError
	_, err := f.svc.CreateBaseline(ctx, uuid.New(), f.ws, CreateBaselineRequest{Upload: true, Filename: "b.yaml",
		Content: []byte("cyberditto_baseline: 1\nsettings:\n  - registry: {path: 'HKLM\\SOFTWARE\\Classes\\x', name: a, value: 1}\n")})
	if !errors.As(err, &empty) || len(empty.Plan.NotApplied) != 1 {
		t.Fatalf("nothing applicable: err = %v", err)
	}
	if _, err := f.svc.CreateBaseline(ctx, uuid.New(), f.ws, CreateBaselineRequest{Upload: true, Filename: "fix.ps1", Content: []byte("x")}); !errors.Is(err, baseline.ErrInvalid) {
		t.Fatalf("script: err = %v", err)
	}
	if _, err := f.svc.CreateBaseline(ctx, uuid.New(), f.ws, CreateBaselineRequest{Name: "bad\x00name", ControlIDs: []string{"CD-LSA-001"}}); !errors.Is(err, ErrBadBaselineName) {
		t.Fatalf("name: err = %v", err)
	}
	b := f.templates(t, "CD-LSA-001")
	if _, err := f.svc.StartBaseline(ctx, uuid.New(), f.ws, true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, Acknowledged: true}); !errors.Is(err, ErrNothingToTest) {
		t.Fatalf("no tests: err = %v", err)
	}
	// Preflight still gates a baseline run: no acknowledgement, no run,
	// and the validation says why.
	run, err := f.svc.StartBaseline(ctx, uuid.New(), f.ws, true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, ScenarioIDs: []string{"discovery"}})
	if !errors.Is(err, ErrPreflightFailed) {
		t.Fatalf("unacknowledged: err = %v", err)
	}
	v, _, _, err := f.svc.GetValidation(ctx, f.ws, run.ID)
	if err != nil || v.Report.Verdict != baseline.VerdictInconclusive {
		t.Fatalf("refused validation: %+v %v", v.Report, err)
	}
	// A twin in another workspace is not a target.
	if _, err := f.svc.StartBaseline(ctx, uuid.New(), uuid.New(), true, BaselineRunRequest{TwinID: f.twinID, BaselineID: b.ID, ScenarioIDs: []string{"discovery"}, Acknowledged: true}); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("other workspace: err = %v", err)
	}
}
