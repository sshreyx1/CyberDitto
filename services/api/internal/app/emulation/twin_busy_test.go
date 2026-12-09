package emulation

import (
	"errors"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// One twin runs one run at a time: a second run would execute its tests and
// revert the twin in the middle of the first.
func TestStart_RefusesASecondRunOnABusyTwin(t *testing.T) {
	f := newFixture(t, &fake.LabProvider{ExecDelay: 100 * time.Millisecond}, nil)
	first, err := f.start(t, Request{ScenarioID: "discovery", Acknowledged: true})
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if _, err := f.start(t, Request{ScenarioID: "persistence", Acknowledged: true}); !errors.Is(err, ports.ErrTwinBusy) {
		t.Fatalf("second run on a busy twin: err = %v, want ErrTwinBusy", err)
	}
	if got := waitFinished(t, f, first.ID); got.Status != emulation.RunCompleted {
		t.Fatalf("first run = %s", got.Status)
	}
	// Once the first run is done the twin is free again.
	next, err := f.start(t, Request{ScenarioID: "persistence", Acknowledged: true})
	if err != nil {
		t.Fatalf("run after the first finished: %v", err)
	}
	waitFinished(t, f, next.ID)
}

// A refused run (preflight failed) is recorded but never holds the twin.
func TestStart_PreflightFailureDoesNotHoldTheTwin(t *testing.T) {
	f := newFixture(t, &fake.LabProvider{}, nil)
	if _, err := f.start(t, Request{ScenarioID: "discovery", Acknowledged: false}); !errors.Is(err, ErrPreflightFailed) {
		t.Fatalf("unacknowledged run: %v", err)
	}
	run, err := f.start(t, Request{ScenarioID: "discovery", Acknowledged: true})
	if err != nil {
		t.Fatalf("acknowledged run after a refused one: %v", err)
	}
	waitFinished(t, f, run.ID)
}

func TestStart_SeveralScenariosInOneRun(t *testing.T) {
	f := newFixture(t, &fake.LabProvider{}, nil)
	a, _ := f.catalog.Scenario("uac-bypass")
	b, _ := f.catalog.Scenario("discovery")
	run, err := f.start(t, Request{ScenarioIDs: []string{"uac-bypass", "discovery", "uac-bypass"}, Acknowledged: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if run.ScenarioID != "uac-bypass+discovery" {
		t.Errorf("scenario_id = %q", run.ScenarioID)
	}
	if want := len(a.TestGUIDs) + len(b.TestGUIDs); len(run.TestGUIDs) != want {
		t.Errorf("%d tests, want %d (both scenarios, no duplicates)", len(run.TestGUIDs), want)
	}
	waitFinished(t, f, run.ID)
}

// Joining scenarios never lifts the per-run limit.
func TestStart_SeveralScenariosStillRespectTheLimit(t *testing.T) {
	f := newFixture(t, &fake.LabProvider{}, nil)
	run, err := f.start(t, Request{ScenarioIDs: []string{"privilege-escalation", "stealth"}, Acknowledged: true})
	if !errors.Is(err, ErrPreflightFailed) || !failed(run)["run.limits"] {
		t.Fatalf("over-limit run: err = %v, failed checks %v", err, failed(run))
	}
	if _, err := f.start(t, Request{ScenarioIDs: []string{"discovery", "nope"}, Acknowledged: true}); !errors.Is(err, ErrUnknownScenario) {
		t.Fatalf("unknown scenario in the list: %v", err)
	}
}
