package emulation

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/atomic"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
)

// scriptedChainLab executes a campaign's steps with scripted outcomes and
// records the derived command each step actually ran, so a test can prove a
// fact was substituted into the next step's input. Its stdout is the
// resolved command, which is where the catalog tests' fact strings live, so
// the real fact extractor runs against realistic text.
type scriptedChainLab struct {
	fake.LabProvider
	outcomes map[string]emulation.Outcome // test GUID -> scripted outcome (default missed)
	mu       sync.Mutex
	ran      []emulation.Test
}

func (l *scriptedChainLab) Execute(_ context.Context, _ uuid.UUID, t emulation.Test) emulation.Execution {
	l.mu.Lock()
	l.ran = append(l.ran, t)
	l.mu.Unlock()
	cmd, _, err := emulation.ResolveCommand(t)
	if err != nil {
		cmd = "resolve error: " + err.Error()
	}
	out := emulation.OutcomeMissed
	if o, ok := l.outcomes[t.GUID]; ok {
		out = o
	}
	ev, _ := json.Marshal(emulation.Evidence{Stdout: cmd, Rule: "test"})
	now := time.Now()
	return emulation.Execution{TestGUID: t.GUID, TechniqueID: t.TechniqueID, TestName: t.Name, RiskTier: t.RiskTier, Outcome: out, Detail: cmd, Evidence: ev, StartedAt: now, FinishedAt: now}
}

func newChainFixture(t *testing.T, lab *scriptedChainLab) (*Service, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	assets, twins := fake.NewAssetRepo(), fake.NewTwinRepo()
	ws := uuid.New()
	a, _ := assets.CreateAsset(ctx, ws, "host")
	snap, _ := assets.CreateSnapshot(ctx, ws, a.ID, []byte(`{}`), "sha")
	tw, _ := twins.Create(ctx, ws, snap.ID, "qemu")
	_, _ = twins.UpdateState(ctx, ws, tw.ID, twin.StateReady)
	svc := NewService(atomic.Load(), fake.NewRunRepo(), twins, lab, "qemu", fake.NewAuditRepo())
	t.Cleanup(svc.Wait)
	return svc, ws, tw.ID
}

const credRaid = "chain-credential-raid"

// The campaign's hive-dump step and the persistence step that consumes it.
const (
	hiveDumpGUID    = "5c2571d0-1572-416d-9676-812e64ca9f44"
	runOnceGUID     = "554cbd88-cde1-4b56-8168-0be552eed9eb"
	defenseEvadGUID = "95b25212-91a7-42ff-9613-124aca6845a8"
)

func runCampaign(t *testing.T, lab *scriptedChainLab) emulation.Run {
	t.Helper()
	svc, ws, twinID := newChainFixture(t, lab)
	run, err := svc.Start(context.Background(), uuid.New(), ws, true, Request{TwinID: twinID, CampaignID: credRaid, Acknowledged: true})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	svc.Wait()
	run, err = svc.Get(context.Background(), ws, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func TestCampaign_FactPassesToNextStep(t *testing.T) {
	lab := &scriptedChainLab{} // every step "missed": the chain runs end to end
	run := runCampaign(t, lab)

	if run.Status != emulation.RunCompleted {
		t.Fatalf("status %s: %s", run.Status, run.Detail)
	}
	if run.Chain == nil {
		t.Fatal("no chain report")
	}
	if !run.Chain.Completed || run.Chain.BrokeAtStep != 0 {
		t.Fatalf("chain broke: broke_at=%d reason=%q", run.Chain.BrokeAtStep, run.Chain.BrokeReason)
	}
	// The persistence step must have run with the hive path substituted into
	// its thing_to_execute input — proof the typed fact flowed through.
	var runOnce *emulation.Test
	for i := range lab.ran {
		if lab.ran[i].GUID == runOnceGUID {
			runOnce = &lab.ran[i]
		}
	}
	if runOnce == nil {
		t.Fatal("persistence step did not run")
	}
	if got := runOnce.Inputs["thing_to_execute"].Default; got != `%temp%\sam` {
		t.Fatalf("fact not passed: thing_to_execute = %q", got)
	}
	cmd, _, _ := emulation.ResolveCommand(*runOnce)
	if !strings.Contains(cmd, `%temp%\sam`) {
		t.Fatalf("resolved command lacks the passed fact: %s", cmd)
	}
	// The chain report records which step consumed the fact.
	var consumed bool
	for _, s := range run.Chain.Steps {
		if s.TestGUID == runOnceGUID {
			for _, c := range s.Consumed {
				if c.Name == "hive_path" && c.Value == `%temp%\sam` && c.Input == "thing_to_execute" {
					consumed = true
				}
			}
		}
	}
	if !consumed {
		t.Fatalf("chain report missing consumed fact: %+v", run.Chain.Steps)
	}
}

func TestCampaign_BlockedStepStopsChain(t *testing.T) {
	// The credential-access step is blocked: the chain must stop there and
	// the later steps are skipped, never run.
	lab := &scriptedChainLab{outcomes: map[string]emulation.Outcome{hiveDumpGUID: emulation.OutcomeBlocked}}
	run := runCampaign(t, lab)

	if run.Chain == nil || run.Chain.Completed {
		t.Fatalf("chain should be incomplete: %+v", run.Chain)
	}
	if run.Chain.BrokeAtStep != 2 {
		t.Fatalf("broke at step %d, want 2 (the blocked credential step)", run.Chain.BrokeAtStep)
	}
	for _, s := range run.Chain.Steps {
		switch s.TestGUID {
		case runOnceGUID, defenseEvadGUID:
			if s.Reached {
				t.Errorf("step %s ran after the chain broke", s.TestGUID)
			}
		}
	}
	for _, tr := range lab.ran {
		if tr.GUID == runOnceGUID || tr.GUID == defenseEvadGUID {
			t.Errorf("provider executed %s after the chain broke", tr.GUID)
		}
	}
	// The run's executions after the blocked step are recorded as skipped.
	skipped := 0
	for _, e := range run.Executions {
		if e.Outcome == emulation.OutcomeSkipped {
			skipped++
		}
	}
	if skipped != 2 {
		t.Fatalf("want 2 skipped steps, got %d", skipped)
	}
}
