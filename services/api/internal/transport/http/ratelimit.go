package http

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

// rateLimiter is a simple in-memory sliding-window limiter, keyed by caller
// IP. It is intentionally not distributed: Phase 1 runs a single
// control-plane instance (docs/MASTER_PLAN.md §5.1, "modular monolith
// first"), so there is nothing to coordinate with yet. If/when the control
// plane is ever run with more than one replica, this must move to a shared
// store (Postgres/River already in the stack) before it's load-bearing —
// tracked in docs/PROGRESS.md, not forgotten.
//
// docs/MASTER_PLAN.md §6.3 calls for rate limiting on auth endpoints
// specifically because they are the one place an unauthenticated caller can
// make the server do repeated, meaningful work (a password hash comparison)
// — this is what closes that gap.
type rateLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
	limit    int
	window   time.Duration
	now      func() time.Time
	// sweepEvery bounds how often allow() also sweeps the whole map for
	// keys that have gone fully idle, so long-lived processes don't
	// accumulate one slice per IP ever seen, forever.
	sweepEvery int
	calls      int
}

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		attempts:   map[string][]time.Time{},
		limit:      limit,
		window:     window,
		now:        time.Now,
		sweepEvery: 1000,
	}
}

// allow reports whether key may make another attempt right now, and records
// the attempt if so. It always prunes key's own history to the current
// window first, so a caller that stops retrying stops counting against
// itself immediately rather than after some global sweep.
func (rl *rateLimiter) allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := rl.now()
	cutoff := now.Add(-rl.window)
	kept := pruneBefore(rl.attempts[key], cutoff)

	allowed := len(kept) < rl.limit
	if allowed {
		kept = append(kept, now)
	}
	rl.attempts[key] = kept

	rl.calls++
	if rl.calls%rl.sweepEvery == 0 {
		rl.sweepLocked(cutoff)
	}
	return allowed
}

func (rl *rateLimiter) sweepLocked(cutoff time.Time) {
	for k, times := range rl.attempts {
		kept := pruneBefore(times, cutoff)
		if len(kept) == 0 {
			delete(rl.attempts, k)
		} else {
			rl.attempts[k] = kept
		}
	}
}

func pruneBefore(times []time.Time, cutoff time.Time) []time.Time {
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	return kept
}

// clientIP returns the caller's IP for rate limiting and logs.
//
// By default it is RemoteAddr only: X-Forwarded-For is client-supplied, and
// trusting it would let any caller claim a fresh identity per request. When
// the API sits behind a reverse proxy (deploy/caddy), every request arrives
// from the proxy, so CD_TRUSTED_PROXIES lists the addresses such a proxy
// connects from. For a request from one of those, the client is the
// rightmost X-Forwarded-For entry: the address the proxy itself saw and
// appended. Entries to its left came from the client and are ignored. One
// proxy hop is supported; behind a CDN as well, this is the CDN's address.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if len(trusted) == 0 || !inPrefixes(host, trusted) {
		return host
	}
	parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	if last := strings.TrimSpace(parts[len(parts)-1]); last != "" {
		if a, err := netip.ParseAddr(last); err == nil {
			return a.Unmap().String()
		}
	}
	return host
}

// rateKey is the identity a client address is limited under: the address
// itself for IPv4, its /64 for IPv6 (one subscriber usually holds a whole
// /64, so per-address limits would not bind).
func rateKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return ip
	}
	a = a.Unmap()
	if a.Is4() {
		return a.String()
	}
	if p, err := a.Prefix(64); err == nil {
		return p.String()
	}
	return a.String()
}

func inPrefixes(ip string, prefixes []netip.Prefix) bool {
	a, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ParseTrustedProxies reads CD_TRUSTED_PROXIES: comma-separated IPs or CIDRs.
func ParseTrustedProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.Contains(f, "/") {
			a, err := netip.ParseAddr(f)
			if err != nil {
				return nil, err
			}
			out = append(out, netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, err
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// rateLimit wraps next so repeated requests from the same caller beyond the
// limiter's budget get a 429 with Retry-After, instead of reaching next at
// all (docs/MASTER_PLAN.md §6.3).
func rateLimit(rl *rateLimiter, trusted []netip.Prefix, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.allow(rateKey(clientIP(r, trusted))) {
			w.Header().Set("Retry-After", strconv.Itoa(int(rl.window.Seconds())))
			writeProblem(w, http.StatusTooManyRequests, "too many requests", "Rate limit exceeded for this endpoint. Try again later.")
			return
		}
		next(w, r)
	}
}
