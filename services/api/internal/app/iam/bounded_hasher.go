package iam

import (
	"errors"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ErrBusy means every password-hashing slot stayed taken for the whole
// wait: the server is shedding sign-in load rather than running out of
// memory (each Argon2id hash holds ~19 MiB).
var ErrBusy = errors.New("iam: too many sign-ins in progress")

// boundedHasher caps how many hashes run at once, so a flood of
// unauthenticated sign-in attempts cannot exhaust memory.
type boundedHasher struct {
	h     ports.PasswordHasher
	slots chan struct{}
	wait  time.Duration
}

// NewBoundedHasher wraps h so at most slots hashes run at once; a caller
// that cannot get a slot within wait gets ErrBusy.
func NewBoundedHasher(h ports.PasswordHasher, slots int, wait time.Duration) ports.PasswordHasher {
	if slots < 1 {
		slots = 1
	}
	return &boundedHasher{h: h, slots: make(chan struct{}, slots), wait: wait}
}

func (b *boundedHasher) acquire() bool {
	t := time.NewTimer(b.wait)
	defer t.Stop()
	select {
	case b.slots <- struct{}{}:
		return true
	case <-t.C:
		return false
	}
}

func (b *boundedHasher) Hash(password string) (string, error) {
	if !b.acquire() {
		return "", ErrBusy
	}
	defer func() { <-b.slots }()
	return b.h.Hash(password)
}

func (b *boundedHasher) Verify(password, encoded string) (bool, error) {
	if !b.acquire() {
		return false, ErrBusy
	}
	defer func() { <-b.slots }()
	return b.h.Verify(password, encoded)
}
