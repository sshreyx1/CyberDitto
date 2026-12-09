package ports

import (
	"context"
	"time"
)

// LoginThrottle counts failed sign-ins per key, shared by every API
// replica, so lockouts hold however many replicas run and are triggered
// only by failures (a correct password never adds to the count). Keys
// are opaque hashes: no email or address is stored.
type LoginThrottle interface {
	Failures(ctx context.Context, key string, window time.Duration) (int, error)
	RecordFailure(ctx context.Context, key string) error
}
