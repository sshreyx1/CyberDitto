package jobs_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/app/jobs"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type funcHandler struct {
	run, recover func(ctx context.Context, j ports.Job) error
}

func (h funcHandler) Run(ctx context.Context, j ports.Job) error     { return h.run(ctx, j) }
func (h funcHandler) Recover(ctx context.Context, j ports.Job) error { return h.recover(ctx, j) }

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func newWorker(q ports.JobQueue, h jobs.Handler, lease time.Duration) *jobs.Worker {
	return &jobs.Worker{
		Queue:    q,
		Handlers: map[string]jobs.Handler{ports.JobEmulationRun: h},
		Lease:    lease,
		Renew:    lease / 4,
		Poll:     5 * time.Millisecond,
		Grace:    200 * time.Millisecond,
		Logger:   quietLogger(),
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func enqueue(t *testing.T, q *fake.JobQueue) (ws, subject uuid.UUID) {
	t.Helper()
	ws, subject = uuid.New(), uuid.New()
	if err := q.Enqueue(context.Background(), ws, ports.JobEmulationRun, subject, nil); err != nil {
		t.Fatal(err)
	}
	return ws, subject
}

func TestWorker_RunsAndFinishesJobs(t *testing.T) {
	q := &fake.JobQueue{}
	enqueue(t, q)
	enqueue(t, q)
	var ran atomic.Int32
	h := funcHandler{
		run:     func(context.Context, ports.Job) error { ran.Add(1); return nil },
		recover: func(context.Context, ports.Job) error { t.Error("recover called"); return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { newWorker(q, h, time.Second).Run(ctx); close(done) }()
	waitFor(t, "both jobs done", func() bool { s := q.States(); return s[0] == "done" && s[1] == "done" })
	stop()
	<-done
	if ran.Load() != 2 {
		t.Fatalf("ran %d jobs, want 2", ran.Load())
	}
}

func TestWorker_FailedAndPanickingJobsAreRecordedFailed(t *testing.T) {
	q := &fake.JobQueue{}
	enqueue(t, q)
	enqueue(t, q)
	var n atomic.Int32
	h := funcHandler{
		run: func(context.Context, ports.Job) error {
			if n.Add(1) == 1 {
				return errors.New("boom")
			}
			panic("worse")
		},
		recover: func(context.Context, ports.Job) error { return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go newWorker(q, h, time.Second).Run(ctx)
	waitFor(t, "both jobs failed", func() bool { s := q.States(); return s[0] == "failed" && s[1] == "failed" })
}

// A cancel request reaches the job through lease renewal, and the lease is
// kept alive while the handler cleans up, however long that takes.
func TestWorker_CancelRequestKeepsTheLeaseWhileCleaningUp(t *testing.T) {
	q := &fake.JobQueue{}
	ws, subject := enqueue(t, q)
	lease := 80 * time.Millisecond
	started := make(chan struct{})
	var cause atomic.Value
	h := funcHandler{
		run: func(ctx context.Context, j ports.Job) error {
			close(started)
			<-ctx.Done()
			cause.Store(context.Cause(ctx))
			// Cleanup (a twin revert) taking several lease lengths.
			time.Sleep(4 * lease)
			return nil
		},
		recover: func(context.Context, ports.Job) error { t.Error("recover called"); return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go newWorker(q, h, lease).Run(ctx)
	<-started
	if live, _ := q.RequestCancel(context.Background(), ws, ports.JobEmulationRun, subject); !live {
		t.Fatal("job not live")
	}

	// A second worker must find nothing to recover during the cleanup.
	other := 0
	deadline := time.Now().Add(3 * lease)
	for time.Now().Before(deadline) {
		if j, _ := q.Claim(context.Background(), "other-worker", lease); j != nil {
			other++
		}
		time.Sleep(10 * time.Millisecond)
	}
	if other != 0 {
		t.Fatal("another worker claimed the job while it was still cleaning up")
	}
	waitFor(t, "job done", func() bool { return q.States()[0] == "done" })
	if c, _ := cause.Load().(error); !errors.Is(c, jobs.ErrCancelRequested) {
		t.Fatalf("cause = %v, want ErrCancelRequested", c)
	}
}

func TestWorker_RecoveredJobsGoToRecover(t *testing.T) {
	q := &fake.JobQueue{}
	enqueue(t, q)
	// A previous worker claimed it and died.
	if j, _ := q.Claim(context.Background(), "dead-worker", time.Minute); j == nil {
		t.Fatal("no job")
	}
	q.Expire()
	var recovered atomic.Bool
	h := funcHandler{
		run:     func(context.Context, ports.Job) error { t.Error("run called for a recovered job"); return nil },
		recover: func(context.Context, ports.Job) error { recovered.Store(true); return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go newWorker(q, h, time.Second).Run(ctx)
	waitFor(t, "job done", func() bool { return q.States()[0] == "done" })
	if !recovered.Load() {
		t.Fatal("Recover was not called")
	}
}

// On shutdown, jobs get the grace period, then are cancelled with
// ErrShuttingDown, and Run returns only after they have.
func TestWorker_ShutdownStopsJobsAfterTheGracePeriod(t *testing.T) {
	q := &fake.JobQueue{}
	enqueue(t, q)
	started := make(chan struct{})
	var cause atomic.Value
	h := funcHandler{
		run: func(ctx context.Context, j ports.Job) error {
			close(started)
			<-ctx.Done()
			cause.Store(context.Cause(ctx))
			return context.Cause(ctx)
		},
		recover: func(context.Context, ports.Job) error { return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { newWorker(q, h, time.Second).Run(ctx); close(done) }()
	<-started
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	if c, _ := cause.Load().(error); !errors.Is(c, jobs.ErrShuttingDown) {
		t.Fatalf("cause = %v, want ErrShuttingDown", c)
	}
	if s := q.States()[0]; s != "failed" {
		t.Fatalf("state = %s, want failed", s)
	}
}

// A worker whose lease was taken over stops and leaves the job alone.
func TestWorker_LostLeaseStopsTheJob(t *testing.T) {
	q := &fake.JobQueue{}
	enqueue(t, q)
	lease := 60 * time.Millisecond
	started := make(chan struct{})
	var cause atomic.Value
	h := funcHandler{
		run: func(ctx context.Context, j ports.Job) error {
			close(started)
			<-ctx.Done()
			cause.Store(context.Cause(ctx))
			return nil
		},
		recover: func(context.Context, ports.Job) error { return nil },
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	w := newWorker(q, h, lease)
	w.Concurrency = 1
	go w.Run(ctx)
	<-started
	q.Expire()
	if j, _ := q.Claim(context.Background(), "new-owner", time.Minute); j == nil {
		t.Fatal("could not take the expired job over")
	}
	waitFor(t, "lost lease", func() bool { c, _ := cause.Load().(error); return c != nil })
	if c := cause.Load().(error); !errors.Is(c, jobs.ErrLeaseLost) {
		t.Fatalf("cause = %v, want ErrLeaseLost", c)
	}
	if s := q.States()[0]; s != "running" {
		t.Fatalf("the old worker changed the new owner's job: state %s", s)
	}
}
