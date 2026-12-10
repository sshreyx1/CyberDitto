package jobs

import (
	"context"
	"log/slog"
	"time"
)

// Periodic calls Tick every Every until ctx ends: the scheduler behind
// scan schedules and standing re-tests (docs/adr/0024). It adds no queue
// of its own. Tick claims due rows in the database, so every worker
// replica can run a Periodic and each row is still acted on once; work
// that must outlive a process (an attack run) is handed to the job queue
// by what Tick calls.
type Periodic struct {
	Name   string
	Every  time.Duration
	Tick   func(context.Context) error
	Logger *slog.Logger
	// Timeout bounds one tick (default: Every).
	Timeout time.Duration
}

// Run ticks once at start and then on every interval, until ctx ends.
func (p *Periodic) Run(ctx context.Context) {
	if p.Every <= 0 {
		p.Every = time.Minute
	}
	if p.Timeout <= 0 {
		p.Timeout = p.Every
	}
	log := p.Logger
	if log == nil {
		log = slog.Default()
	}
	t := time.NewTicker(p.Every)
	defer t.Stop()
	for {
		tctx, cancel := context.WithTimeout(ctx, p.Timeout)
		if err := p.Tick(tctx); err != nil && ctx.Err() == nil {
			log.Warn("periodic task failed", "task", p.Name, "error", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
