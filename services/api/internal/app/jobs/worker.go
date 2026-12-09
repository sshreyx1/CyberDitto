// Package jobs runs durable background work (twin builds, attack runs)
// claimed from a ports.JobQueue (docs/adr/0019).
//
// A worker holds each job by a lease it renews while the work runs. If the
// worker dies, the lease runs out and the next worker to claim the job is
// told it was recovered: handlers then clean up instead of redoing the
// work, so an attack is never re-run on its own.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ErrCancelRequested is the cause of a job context cancelled because
// someone asked the job to stop (the kill switch, from any API replica).
var ErrCancelRequested = errors.New("jobs: cancel requested")

// ErrShuttingDown is the cause of a job context cancelled because the
// worker is stopping and the grace period ran out.
var ErrShuttingDown = errors.New("jobs: worker shutting down")

// ErrLeaseLost is the cause when another worker took the job over.
var ErrLeaseLost = errors.New("jobs: lease lost")

// Handler does one kind of job.
type Handler interface {
	// Run does the work. ctx is cancelled (see context.Cause) on a cancel
	// request, a lost lease or shutdown.
	Run(ctx context.Context, j ports.Job) error
	// Recover cleans up a job whose previous worker stopped mid-way.
	Recover(ctx context.Context, j ports.Job) error
}

type Worker struct {
	Queue    ports.JobQueue
	Handlers map[string]Handler
	// Concurrency is how many jobs this worker runs at once.
	Concurrency int
	// Lease is how long a claim lasts without renewal; Renew is how often
	// it is renewed (well inside Lease). Poll is the idle wait between
	// claims.
	Lease, Renew, Poll time.Duration
	// Grace is how long Run waits for jobs in flight after ctx is
	// cancelled before cancelling them too.
	Grace  time.Duration
	Logger *slog.Logger

	owner string
	wg    sync.WaitGroup
}

func (w *Worker) defaults() {
	if w.Concurrency <= 0 {
		w.Concurrency = 4
	}
	if w.Lease <= 0 {
		w.Lease = 90 * time.Second
	}
	if w.Renew <= 0 {
		w.Renew = w.Lease / 3
	}
	if w.Poll <= 0 {
		w.Poll = time.Second
	}
	if w.Grace <= 0 {
		w.Grace = 30 * time.Second
	}
	if w.Logger == nil {
		w.Logger = slog.Default()
	}
	// A random owner token per process: only the claimer can renew or
	// finish its lease.
	w.owner = "worker-" + uuid.NewString()
}

// Run claims and runs jobs until ctx is cancelled, then waits up to Grace
// for jobs in flight before cancelling them with ErrShuttingDown, and
// returns once they have all returned.
func (w *Worker) Run(ctx context.Context) {
	w.defaults()
	w.Logger.Info("job worker started", "owner", w.owner, "concurrency", w.Concurrency)

	jobCtx, cancelJobs := context.WithCancelCause(context.WithoutCancel(ctx))
	defer cancelJobs(nil)
	slots := make(chan struct{}, w.Concurrency)

	for ctx.Err() == nil {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		j, err := w.Queue.Claim(ctx, w.owner, w.Lease)
		if err != nil || j == nil {
			<-slots
			if err != nil && ctx.Err() == nil {
				w.Logger.Warn("claiming a job failed", "error", err)
			}
			select {
			case <-time.After(w.Poll):
			case <-ctx.Done():
			}
			continue
		}
		w.wg.Add(1)
		go func(j ports.Job) {
			defer w.wg.Done()
			defer func() { <-slots }()
			w.handle(jobCtx, j)
		}(*j)
	}

	done := make(chan struct{})
	go func() { w.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(w.Grace):
		w.Logger.Warn("jobs still running after the grace period; stopping them", "grace", w.Grace)
		cancelJobs(ErrShuttingDown)
		<-done
	}
	w.Logger.Info("job worker stopped")
}

func (w *Worker) handle(parent context.Context, j ports.Job) {
	log := w.Logger.With("job", j.ID, "kind", j.Kind, "subject", j.SubjectID, "attempt", j.Attempts)
	h, ok := w.Handlers[j.Kind]
	if !ok {
		log.Error("no handler for job kind")
		_ = w.Queue.Finish(context.WithoutCancel(parent), j.ID, w.owner, "no handler for "+j.Kind)
		return
	}

	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	// The lease is renewed until the handler returns, not until ctx ends:
	// a cancelled run still has to revert its twin, and that must not be
	// mistaken for a dead worker.
	handlerDone := make(chan struct{})
	renewDone := make(chan struct{})
	go func() {
		defer close(renewDone)
		w.renew(handlerDone, cancel, j.ID, log)
	}()
	defer func() {
		if handlerDone != nil {
			close(handlerDone)
			<-renewDone
		}
	}()

	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v", r)
			}
		}()
		if j.Recovered() {
			log.Warn("recovering a job whose worker stopped")
			err = h.Recover(ctx, j)
		} else {
			err = h.Run(ctx, j)
		}
	}()

	msg := ""
	if err != nil {
		msg = err.Error()
		log.Error("job failed", "error", err)
	}
	if errors.Is(context.Cause(ctx), ErrLeaseLost) {
		return // another worker owns it now
	}
	close(handlerDone)
	<-renewDone
	handlerDone = nil
	if ferr := w.Queue.Finish(context.WithoutCancel(parent), j.ID, w.owner, msg); ferr != nil {
		log.Error("recording the job's end failed; its lease will run out and it will be recovered", "error", ferr)
	}
}

// renew keeps the lease alive until done closes, and turns a lost lease or
// a cancel request into a cancellation of the job's context.
func (w *Worker) renew(done <-chan struct{}, cancel context.CancelCauseFunc, id uuid.UUID, log *slog.Logger) {
	t := time.NewTicker(w.Renew)
	defer t.Stop()
	cancelled := false
	for {
		select {
		case <-done:
			return
		case <-t.C:
		}
		rctx, rcancel := context.WithTimeout(context.Background(), w.Renew)
		res, err := w.Queue.Renew(rctx, id, w.owner, w.Lease)
		rcancel()
		switch {
		case err != nil:
			// Keep going: a short database blip must not kill an attack
			// run half-way. If renewals keep failing the lease runs out and
			// another worker recovers the job.
			log.Warn("renewing the job lease failed", "error", err)
		case res == ports.LeaseLost:
			log.Error("job lease lost; stopping")
			cancel(ErrLeaseLost)
			return
		case res == ports.LeaseCancel && !cancelled:
			log.Info("job cancel requested")
			cancelled = true
			cancel(ErrCancelRequested)
		}
	}
}
