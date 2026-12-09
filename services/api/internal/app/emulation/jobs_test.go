package emulation

import (
	"context"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/app/jobs"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// startWorker runs a fast worker for svc until the test ends.
func startWorker(t *testing.T, q ports.JobQueue, svc *Service) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &jobs.Worker{
		Queue:    q,
		Handlers: map[string]jobs.Handler{ports.JobEmulationRun: RunJob{S: svc}},
		Lease:    400 * time.Millisecond, Renew: 50 * time.Millisecond, Poll: 10 * time.Millisecond,
		Grace: 5 * time.Second,
	}
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
}

func waitStatus(t *testing.T, f fixture, svc *Service, id interface{ String() string }, want func(emulation.Run) bool) emulation.Run {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		runs, _ := svc.List(context.Background(), f.ws)
		for _, r := range runs {
			if r.ID.String() == id.String() && want(r) {
				return r
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("run %s never reached the expected state", id)
	return emulation.Run{}
}

func TestQueuedRun_WorkerExecutesAndReverts(t *testing.T) {
	p := &fake.LabProvider{}
	f := newFixture(t, p, nil)
	q := &fake.JobQueue{}
	f.svc.WithJobs(q)

	run, err := f.start(t, Request{ScenarioID: "discovery", Acknowledged: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got, _ := f.svc.Get(context.Background(), f.ws, run.ID); len(got.Executions) != 0 {
		t.Fatal("a queued run executed before any worker claimed it")
	}
	startWorker(t, q, f.svc)
	got := waitStatus(t, f, f.svc, run.ID, func(r emulation.Run) bool { return r.Status != emulation.RunRunning })
	if got.Status != emulation.RunCompleted {
		t.Fatalf("status = %s (%s), want completed", got.Status, got.Detail)
	}
	if p.Reverts() < 1 {
		t.Fatal("the run did not revert the twin")
	}
	time.Sleep(50 * time.Millisecond)
	if s := q.States(); len(s) != 1 || s[0] != "done" {
		t.Fatalf("job states = %v, want [done]", s)
	}
}

// The kill switch works from an API replica that is not running the run.
func TestQueuedRun_KillSwitchFromAnotherReplica(t *testing.T) {
	p := &fake.LabProvider{ExecDelay: 300 * time.Millisecond}
	f := newFixture(t, p, nil)
	q := &fake.JobQueue{}
	worker := f.svc.WithJobs(q)
	// A second service over the same stores, as another API replica.
	api := NewService(f.catalog, worker.runs, f.twins, p, "fake", fake.NewAuditRepo()).WithJobs(q)

	run, err := api.Start(context.Background(), f.actor, f.ws, true, Request{TwinID: f.twinID, ScenarioID: "persistence", Acknowledged: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	startWorker(t, q, worker)
	time.Sleep(150 * time.Millisecond) // claimed, first test under way

	aborted, err := api.Abort(context.Background(), f.actor, f.ws, run.ID)
	if err != nil {
		t.Fatalf("Abort: %v", err)
	}
	if aborted.Status != emulation.RunAborted {
		t.Fatalf("Abort returned %s (%s); it should wait for the other worker to stop", aborted.Status, aborted.Detail)
	}
	if p.Reverts() < 1 {
		t.Fatal("the twin was not reverted")
	}
	got, _ := api.Get(context.Background(), f.ws, run.ID)
	if len(got.Executions) != len(got.TestGUIDs) {
		t.Errorf("%d executions for %d tests: every test must be accounted for", len(got.Executions), len(got.TestGUIDs))
	}
}

// A run whose worker died is reverted and aborted, never re-run.
func TestRecoveredRun_RevertsAndNeverReruns(t *testing.T) {
	p := &fake.LabProvider{}
	f := newFixture(t, p, nil)
	q := &fake.JobQueue{}
	f.svc.WithJobs(q)

	run, err := f.start(t, Request{ScenarioID: "discovery", Acknowledged: true})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	// A worker claims it and dies without renewing.
	if j, _ := q.Claim(context.Background(), "dead-worker", time.Minute); j == nil {
		t.Fatal("nothing to claim")
	}
	q.Expire()

	startWorker(t, q, f.svc)
	got := waitStatus(t, f, f.svc, run.ID, func(r emulation.Run) bool { return r.Status != emulation.RunRunning })
	if got.Status != emulation.RunAborted {
		t.Fatalf("status = %s (%s), want aborted", got.Status, got.Detail)
	}
	if len(got.Executions) != 0 {
		t.Fatalf("a recovered run executed %d tests; it must never re-run attacks", len(got.Executions))
	}
	if p.Reverts() < 1 {
		t.Fatal("the recovered run's twin was not reverted")
	}
}
