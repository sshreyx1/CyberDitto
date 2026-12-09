package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// LoginThrottle is ports.LoginThrottle on the auth_failures table
// (migration 0012).
type LoginThrottle struct {
	pool *pgxpool.Pool
}

func NewLoginThrottle(pool *pgxpool.Pool) *LoginThrottle { return &LoginThrottle{pool: pool} }

var _ ports.LoginThrottle = (*LoginThrottle)(nil)

func hashKey(key string) string {
	sum := sha256.Sum256([]byte("cyberditto-login-throttle\x00" + key))
	return hex.EncodeToString(sum[:])
}

func (t *LoginThrottle) Failures(ctx context.Context, key string, window time.Duration) (int, error) {
	var n int
	err := t.pool.QueryRow(ctx,
		`SELECT count(*) FROM auth_failures WHERE key_hash = $1 AND failed_at > now() - make_interval(secs => $2)`,
		hashKey(key), window.Seconds()).Scan(&n)
	return n, err
}

func (t *LoginThrottle) RecordFailure(ctx context.Context, key string) error {
	if _, err := t.pool.Exec(ctx, `INSERT INTO auth_failures (key_hash) VALUES ($1)`, hashKey(key)); err != nil {
		return err
	}
	// Now and then, drop rows older than any window that reads them.
	if rand.IntN(100) == 0 {
		_, _ = t.pool.Exec(ctx, `DELETE FROM auth_failures WHERE failed_at < now() - interval '1 day'`)
	}
	return nil
}
