package fake

import (
	"bytes"
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// PasskeyRepo is an in-memory ports.PasskeyRepository.
type PasskeyRepo struct {
	mu         sync.Mutex
	passkeys   map[uuid.UUID]iam.Passkey
	ceremonies map[string]ports.PasskeyCeremony // keyed by challenge hash
}

var _ ports.PasskeyRepository = (*PasskeyRepo)(nil)

func NewPasskeyRepo() *PasskeyRepo {
	return &PasskeyRepo{passkeys: map[uuid.UUID]iam.Passkey{}, ceremonies: map[string]ports.PasskeyCeremony{}}
}

func clonePasskey(p iam.Passkey) iam.Passkey {
	p.CredentialID = bytes.Clone(p.CredentialID)
	p.PublicKey = bytes.Clone(p.PublicKey)
	p.AAGUID = bytes.Clone(p.AAGUID)
	p.Transports = append([]string(nil), p.Transports...)
	if p.LastUsedAt != nil {
		t := *p.LastUsedAt
		p.LastUsedAt = &t
	}
	return p
}

func (r *PasskeyRepo) ListPasskeys(ctx context.Context, userID uuid.UUID) ([]iam.Passkey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []iam.Passkey{}
	for _, p := range r.passkeys {
		if p.UserID == userID {
			out = append(out, clonePasskey(p))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (r *PasskeyRepo) CreatePasskey(ctx context.Context, p iam.Passkey) (iam.Passkey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, q := range r.passkeys {
		if bytes.Equal(q.CredentialID, p.CredentialID) {
			return iam.Passkey{}, ports.ErrPasskeyExists
		}
	}
	p.ID = uuid.New()
	p.CreatedAt = time.Now()
	p.LastUsedAt = nil
	r.passkeys[p.ID] = clonePasskey(p)
	return clonePasskey(p), nil
}

func (r *PasskeyRepo) DeletePasskey(ctx context.Context, userID, id uuid.UUID) (iam.Passkey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.passkeys[id]
	if !ok || p.UserID != userID {
		return iam.Passkey{}, ports.ErrNotFound
	}
	delete(r.passkeys, id)
	return p, nil
}

func (r *PasskeyRepo) GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (iam.Passkey, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.passkeys {
		if bytes.Equal(p.CredentialID, credentialID) {
			return clonePasskey(p), nil
		}
	}
	return iam.Passkey{}, ports.ErrNotFound
}

func (r *PasskeyRepo) RecordPasskeyUse(ctx context.Context, id uuid.UUID, signCount uint32, flags uint8) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, ok := r.passkeys[id]
	if !ok {
		return ports.ErrNotFound
	}
	now := time.Now()
	p.SignCount, p.Flags, p.LastUsedAt = signCount, flags, &now
	r.passkeys[id] = p
	return nil
}

func (r *PasskeyRepo) SaveCeremony(ctx context.Context, c ports.PasskeyCeremony) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now()
	for k, old := range r.ceremonies {
		if !old.ExpiresAt.After(now) {
			delete(r.ceremonies, k)
		}
	}
	c.State = bytes.Clone(c.State)
	r.ceremonies[c.ChallengeHash] = c
	return nil
}

func (r *PasskeyRepo) TakeCeremony(ctx context.Context, kind ports.PasskeyCeremonyKind, challengeHash string, userID uuid.UUID) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.ceremonies[challengeHash]
	if !ok || c.Kind != kind || c.UserID != userID || !c.ExpiresAt.After(time.Now()) {
		return nil, ports.ErrNotFound
	}
	delete(r.ceremonies, challengeHash)
	return c.State, nil
}

// Ceremonies is how many begun ceremonies are stored (tests).
func (r *PasskeyRepo) Ceremonies() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ceremonies)
}

// ExpireCeremonies makes every stored ceremony expired (tests).
func (r *PasskeyRepo) ExpireCeremonies() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, c := range r.ceremonies {
		c.ExpiresAt = time.Now().Add(-time.Second)
		r.ceremonies[k] = c
	}
}
