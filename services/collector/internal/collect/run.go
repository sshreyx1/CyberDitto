package collect

import (
	"context"
	"fmt"
	"os"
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
	// Best-effort: an empty hostname is a visibly odd value an operator can
	// notice, so this doesn't need the Field{Error} treatment the way a
	// Collector's result does.
	hostname, _ := os.Hostname()

	snap := snapshot.Snapshot{
		SchemaVersion: snapshot.SchemaVersion,
		Hostname:      hostname,
		CollectedAt:   now(),
		Fields:        make(map[string]snapshot.Field, len(collectors)),
	}

	for _, c := range collectors {
		collectedAt := now()
		value, err := collectOne(ctx, c)
		field := snapshot.Field{Source: c.ID(), CollectedAt: collectedAt}
		if err != nil {
			field.Error = err.Error()
		} else {
			field.Value = value
		}
		snap.Fields[c.ID()] = field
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
