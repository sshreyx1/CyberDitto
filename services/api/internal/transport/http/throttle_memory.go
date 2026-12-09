package http

import (
	"context"
	"sync"
	"time"
)

// memoryThrottle is the single-process ports.LoginThrottle used when no
// shared one is configured (tests, the in-process demo).
type memoryThrottle struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (t *memoryThrottle) Failures(_ context.Context, key string, window time.Duration) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(pruneBefore(t.hits[key], time.Now().Add(-window))), nil
}

func (t *memoryThrottle) RecordFailure(_ context.Context, key string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.hits == nil {
		t.hits = map[string][]time.Time{}
	}
	t.hits[key] = append(pruneBefore(t.hits[key], time.Now().Add(-24*time.Hour)), time.Now())
	return nil
}
