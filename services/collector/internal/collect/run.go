package collect

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/sshreyx1/cyberditto/services/collector/internal/snapshot"
)

// CategoryTimeout bounds one category. A category that hangs (DISM
// waiting on servicing after a reboot, say) is reported unknown with the
// reason instead of holding up every other category, and the lab agent
// that runs this collector, forever.
var CategoryTimeout = 2 * time.Minute

// Run executes every collector and assembles the canonical Snapshot. One
// collector failing never stops the others — an "unknown" firewall reading
// must not cost you the OS version too (docs/MASTER_PLAN.md §5.10).
func Run(ctx context.Context, collectors []Collector, now func() time.Time) snapshot.Snapshot {
	return RunWith(ctx, collectors, now, Options{})
}

// NeedsElevationReason is the error recorded for a category that can only
// be read elevated, on a run that was not.
const NeedsElevationReason = "needs an elevated run: run the collector as Administrator (or add --elevate) to read this"

// ElevationRequired is implemented by collectors that cannot read their
// category without administrator rights.
type ElevationRequired interface {
	RequiresElevation() bool
}

// Options describe the run.
type Options struct {
	// Elevated says whether the collector has administrator rights; nil
	// when that could not be determined (every category is then tried).
	Elevated *bool
	// Workers is how many categories are read at once (default
	// DefaultWorkers). Each category is a separate reg.exe or PowerShell
	// process, so reading them one by one is mostly waiting.
	Workers int
	// Budget bounds the whole collection (0: no bound beyond each
	// category's own CategoryTimeout). A category not finished in time is
	// reported unknown with BudgetReason, and the snapshot is still
	// produced: a caller with a deadline (the lab agent) gets what was read
	// instead of nothing.
	Budget time.Duration
}

// DefaultWorkers is how many categories are read at once by default.
const DefaultWorkers = 4

// BudgetReason is the error recorded for a category the collection's
// overall time budget ran out on.
const BudgetReason = "not read: the collection's time budget ran out (the machine was busy); collect again to read it"

// RunWith is Run with Options. On a run known not to be elevated, the
// categories that need elevation are not attempted: they are reported
// unknown with NeedsElevationReason, which says what to do, instead of the
// tool's own "access denied" text.
func RunWith(ctx context.Context, collectors []Collector, now func() time.Time, opts Options) snapshot.Snapshot {
	// Best-effort: an empty hostname is a visibly odd value an operator can
	// notice, so this doesn't need the Field{Error} treatment the way a
	// Collector's result does.
	hostname, _ := os.Hostname()

	snap := snapshot.Snapshot{
		SchemaVersion: snapshot.SchemaVersion,
		Hostname:      hostname,
		CollectedAt:   now(),
		Elevated:      opts.Elevated,
		Fields:        make(map[string]snapshot.Field, len(collectors)),
	}
	notElevated := opts.Elevated != nil && !*opts.Elevated

	if opts.Budget > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Budget)
		defer cancel()
	}
	workers := opts.Workers
	if workers <= 0 {
		workers = DefaultWorkers
	}
	fields := make([]snapshot.Field, len(collectors))
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, max(len(collectors), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				c := collectors[i]
				field := snapshot.Field{Source: c.ID(), CollectedAt: now()}
				if er, ok := c.(ElevationRequired); ok && notElevated && er.RequiresElevation() {
					field.Error = NeedsElevationReason
					fields[i] = field
					continue
				}
				if ctx.Err() != nil {
					field.Error = BudgetReason
					fields[i] = field
					continue
				}
				value, err := collectOne(ctx, c)
				switch {
				case err != nil && ctx.Err() != nil && opts.Budget > 0:
					field.Error = BudgetReason
				case err != nil:
					field.Error = err.Error()
				default:
					field.Value = value
				}
				fields[i] = field
			}
		}()
	}
	for i := range collectors {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	for i, c := range collectors {
		snap.Fields[c.ID()] = fields[i]
	}

	return snap
}

// collectOne runs one collector under CategoryTimeout. It does not wait for
// a collector that ignores its context: the result is abandoned and the
// category reported as timed out.
func collectOne(ctx context.Context, c Collector) (any, error) {
	cctx, cancel := context.WithTimeout(ctx, CategoryTimeout)
	defer cancel()
	type result struct {
		value any
		err   error
	}
	done := make(chan result, 1)
	go func() {
		v, err := c.Collect(cctx)
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		if r.err != nil && cctx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return nil, fmt.Errorf("timed out after %s", CategoryTimeout)
		}
		return r.value, r.err
	case <-cctx.Done():
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("timed out after %s", CategoryTimeout)
	}
}
