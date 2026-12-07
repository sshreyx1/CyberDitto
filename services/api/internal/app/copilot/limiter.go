package copilot

import (
	"encoding/json"
	"sync"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
)

// limiter is a per-key sliding window (single instance, in memory, like
// the login limiter in the HTTP transport).
type limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(limit int, window time.Duration) *limiter {
	return &limiter{limit: limit, window: window, hits: map[string][]time.Time{}}
}

func (l *limiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

// localUserNames reads account names from a snapshot's
// accounts.local_users field, if it was collected.
func localUserNames(doc asset.Document) []string {
	f, ok := doc.Fields["accounts.local_users"]
	if !ok || !f.Known() {
		return nil
	}
	var users []struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(f.Value, &users) != nil {
		return nil
	}
	out := make([]string, 0, len(users))
	for _, u := range users {
		out = append(out, u.Name)
	}
	return out
}
