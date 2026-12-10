package jobs

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// Periodic ticks at once, keeps ticking after a failed tick, and stops
// when its context ends.
func TestPeriodic(t *testing.T) {
	var n atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	p := &Periodic{Name: "test", Every: 5 * time.Millisecond, Tick: func(context.Context) error {
		if n.Add(1) == 1 {
			return errors.New("first tick fails")
		}
		return nil
	}}
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	deadline := time.After(5 * time.Second)
	for n.Load() < 3 {
		select {
		case <-deadline:
			t.Fatalf("only %d ticks", n.Load())
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
}
