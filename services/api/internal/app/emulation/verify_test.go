package emulation

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// fixingLab is a lab whose twin really "changes": it reports the weak
// snapshot until fixes are applied and the hardened one afterwards, and
// attacks go unnoticed before the fixes and are blocked after them. It
// checks the order the service must follow: revert before applying.
type fixingLab struct {
	fake.LabProvider
	weak, hardened asset.Document

	mu       sync.Mutex
	fixed    bool
	reverted bool
	applied  []protocol.Setting
	order    []string
}

func (l *fixingLab) log(s string) { l.mu.Lock(); l.order = append(l.order, s); l.mu.Unlock() }

func (l *fixingLab) Collect(context.Context, uuid.UUID) (asset.Document, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.order = append(l.order, "collect")
	if l.fixed {
		return l.hardened, nil
	}
	return l.weak, nil
}

func (l *fixingLab) ApplyFixes(_ context.Context, _ uuid.UUID, s []protocol.Setting) (int, []string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.order = append(l.order, "apply")
	l.applied, l.fixed = s, l.reverted
	return 0, nil, nil
}

func (l *fixingLab) Revert(ctx context.Context, id uuid.UUID) error {
	l.mu.Lock()
	l.reverted, l.fixed = true, false
	l.order = append(l.order, "revert")
	l.mu.Unlock()
	return l.LabProvider.Revert(ctx, id)
}

func (l *fixingLab) Execute(_ context.Context, _ uuid.UUID, t emulation.Test) emulation.Execution {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.order = append(l.order, "execute")
	out := emulation.OutcomeMissed
	if l.fixed {
		out = emulation.OutcomeBlocked
	}
	now := time.Now()
	return emulation.Execution{TestGUID: t.GUID, TechniqueID: t.TechniqueID, TestName: t.Name, RiskTier: t.RiskTier, Outcome: out, StartedAt: now, FinishedAt: now}
}

func loadDoc(t *testing.T, name string) asset.Document {
	t.Helper()
	raw, err := os.ReadFile("../../domain/compliance/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	d, err := asset.ParseDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func newVerifyFixture(t *testing.T, lab ports.LabProvider) (*Service, uuid.UUID, uuid.UUID, string) {
	t.Helper()
	ctx := context.Background()
	assets, twins := fake.NewAssetRepo(), fake.NewTwinRepo()
	ws := uuid.New()
	a, _ := assets.CreateAsset(ctx, ws, "host")
	snap, _ := assets.CreateSnapshot(ctx, ws, a.ID, []byte(`{}`), "sha")
	tw, _ := twins.Create(ctx, ws, snap.ID, "qemu")
	_, _ = twins.UpdateState(ctx, ws, tw.ID, twin.StateReady)
	catalog := atomic.Load()
	svc := NewService(catalog, fake.NewRunRepo(), twins, lab, "qemu", fake.NewAuditRepo())
	t.Cleanup(svc.Wait)
	var guid string
	for _, sc := range catalog.Scenarios() {
		if len(sc.TestGUIDs) > 0 {
			guid = sc.TestGUIDs[0]
			break
		}
	}
	return svc, ws, tw.ID, guid
}

func TestVerifyFixes_BeforeAndAfter(t *testing.T) {
	lab := &fixingLab{weak: loadDoc(t, "weak.json"), hardened: loadDoc(t, "hardened.json")}
	svc, ws, twinID, guid := newVerifyFixture(t, lab)
	run, err := svc.Start(context.Background(), uuid.New(), ws, true, Request{TwinID: twinID, TestGUIDs: []string{guid}, Acknowledged: true, VerifyFixes: true})
	if err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	run, _ = svc.Get(context.Background(), ws, run.ID)

	if run.Status != emulation.RunCompleted {
		t.Fatalf("run = %s: %s", run.Status, run.Detail)
	}
	v := run.Verification
	if v == nil || v.Status != emulation.VerifyCompleted {
		t.Fatalf("verification = %+v", v)
	}
	if v.ScoreBefore == nil || v.ScoreAfter == nil || *v.ScoreAfter <= *v.ScoreBefore {
		t.Fatalf("scores before %v after %v", v.ScoreBefore, v.ScoreAfter)
	}
	if len(lab.applied) == 0 || v.FixesApplied != len(lab.applied) {
		t.Fatalf("applied %d, reported %d", len(lab.applied), v.FixesApplied)
	}
	automated := 0
	for _, c := range v.Controls {
		if c.Before != "fail" {
			t.Errorf("%s listed but did not fail before", c.ControlID)
		}
		if c.Automated {
			automated++
		}
	}
	if automated == 0 || automated == len(v.Controls) {
		t.Errorf("want both automated and manual controls on the weak fixture, got %d of %d", automated, len(v.Controls))
	}
	if len(v.Tests) != 1 || !v.Tests[0].Improved || v.Tests[0].Before != emulation.OutcomeMissed || v.Tests[0].After != emulation.OutcomeBlocked {
		t.Fatalf("tests = %+v", v.Tests)
	}
	phases := map[emulation.Phase]int{}
	for _, e := range run.Executions {
		phases[e.Phase]++
	}
	if phases[emulation.PhaseBefore] != 1 || phases[emulation.PhaseAfter] != 1 {
		t.Fatalf("phases = %v", phases)
	}
	// The fixes go onto a clean twin, never onto one the first pass of
	// attacks already changed; and every run still ends reverted.
	want := []string{"collect", "execute", "revert", "apply", "collect", "execute", "revert"}
	if len(lab.order) != len(want) {
		t.Fatalf("order = %v, want %v", lab.order, want)
	}
	for i := range want {
		if lab.order[i] != want[i] {
			t.Fatalf("order = %v, want %v", lab.order, want)
		}
	}
}

func TestVerifyFixes_FakeLabSaysUnsupported(t *testing.T) {
	svc, ws, twinID, guid := newVerifyFixture(t, &fake.LabProvider{})
	run, err := svc.Start(context.Background(), uuid.New(), ws, true, Request{TwinID: twinID, TestGUIDs: []string{guid}, Acknowledged: true, VerifyFixes: true})
	if err != nil {
		t.Fatal(err)
	}
	svc.Wait()
	run, _ = svc.Get(context.Background(), ws, run.ID)
	if run.Verification == nil || run.Verification.Status != emulation.VerifyUnsupported {
		t.Fatalf("verification = %+v", run.Verification)
	}
	for _, e := range run.Executions {
		if e.Phase == emulation.PhaseAfter {
			t.Fatal("a second pass ran without any real fix")
		}
	}
}

func TestCompareTests(t *testing.T) {
	got := emulation.CompareTests([]emulation.Execution{
		{TestGUID: "a", Outcome: emulation.OutcomeMissed, Phase: emulation.PhaseBefore},
		{TestGUID: "b", Outcome: emulation.OutcomeBlocked, Phase: emulation.PhaseBefore},
		{TestGUID: "c", Outcome: emulation.OutcomeError, Phase: emulation.PhaseBefore},
		{TestGUID: "a", Outcome: emulation.OutcomeDetected, Phase: emulation.PhaseAfter},
		{TestGUID: "b", Outcome: emulation.OutcomeLogged, Phase: emulation.PhaseAfter},
		{TestGUID: "c", Outcome: emulation.OutcomeBlocked, Phase: emulation.PhaseAfter},
	})
	if len(got) != 3 || !got[0].Improved || got[0].Regressed || !got[1].Regressed || got[2].Improved || got[2].Regressed {
		t.Fatalf("%+v", got)
	}
}
