package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/envelope"
)

// Bulk snapshot key management for cmd/migrate (docs/adr/0021). These run
// as the database owner: the app role may not UPDATE snapshots, and the
// owner is not bound by row-level security, so every workspace is covered.
// Each batch is one transaction that locks its rows (SKIP LOCKED), so a
// run can be interrupted and repeated, and two runs never fight.

const defaultSnapshotBatch = 100

func batchSize(n int) int {
	if n <= 0 {
		return defaultSnapshotBatch
	}
	return n
}

// EncryptSnapshots seals every plaintext snapshot with the primary key and
// returns how many it sealed. Rows already sealed are left alone, so it is
// safe to run again (for example on every deploy).
func EncryptSnapshots(ctx context.Context, pool *pgxpool.Pool, keys *envelope.Keyring, batch int) (int, error) {
	if keys == nil {
		return 0, errors.New("encrypt-snapshots needs CD_SNAPSHOT_KEYS or CD_SNAPSHOT_KEYS_FILE")
	}
	return eachBatch(ctx, pool, batchSize(batch),
		`SELECT id, workspace_id, data FROM snapshots WHERE data IS NOT NULL
		  ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, nil,
		func(tx pgx.Tx, rows pgx.Rows) (int, error) {
			type plain struct {
				id, ws uuid.UUID
				data   []byte
			}
			var todo []plain
			for rows.Next() {
				var p plain
				if err := rows.Scan(&p.id, &p.ws, &p.data); err != nil {
					return 0, err
				}
				todo = append(todo, p)
			}
			if err := rows.Err(); err != nil {
				return 0, err
			}
			for _, p := range todo {
				s, err := keys.Seal(p.data, envelope.SnapshotAAD(p.ws, p.id))
				if err != nil {
					return 0, err
				}
				if _, err := tx.Exec(ctx,
					`UPDATE snapshots SET data = NULL, data_ciphertext = $2, data_nonce = $3,
					        dek_wrapped = $4, dek_nonce = $5, key_id = $6
					  WHERE id = $1 AND data IS NOT NULL`,
					p.id, s.Ciphertext, s.Nonce, s.WrappedDEK, s.WrapNonce, s.KeyID); err != nil {
					return 0, err
				}
			}
			return len(todo), nil
		})
}

// RewrapSnapshots re-wraps every data key that is not under the primary
// key, leaving the documents' ciphertexts untouched. After it finishes,
// the older keys can be removed from CD_SNAPSHOT_KEYS.
func RewrapSnapshots(ctx context.Context, pool *pgxpool.Pool, keys *envelope.Keyring, batch int) (int, error) {
	if keys == nil {
		return 0, errors.New("rewrap-snapshots needs CD_SNAPSHOT_KEYS or CD_SNAPSHOT_KEYS_FILE")
	}
	return eachBatch(ctx, pool, batchSize(batch),
		`SELECT id, workspace_id, data_ciphertext, data_nonce, dek_wrapped, dek_nonce, key_id
		   FROM snapshots WHERE key_id IS NOT NULL AND key_id <> $2
		  ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, []any{keys.PrimaryID()},
		func(tx pgx.Tx, rows pgx.Rows) (int, error) {
			todo, err := scanSealed(rows)
			if err != nil {
				return 0, err
			}
			for _, r := range todo {
				s, changed, err := keys.Rewrap(r.s, envelope.SnapshotAAD(r.ws, r.id))
				if err != nil {
					return 0, fmt.Errorf("snapshot %s: %w", r.id, err)
				}
				if !changed {
					continue
				}
				if _, err := tx.Exec(ctx,
					`UPDATE snapshots SET dek_wrapped = $2, dek_nonce = $3, key_id = $4 WHERE id = $1`,
					r.id, s.WrappedDEK, s.WrapNonce, s.KeyID); err != nil {
					return 0, err
				}
			}
			return len(todo), nil
		})
}

// DecryptSnapshots turns every sealed snapshot back into plaintext. It
// exists for migrating down past 0017, which refuses while sealed rows
// remain; it is not part of normal operation.
func DecryptSnapshots(ctx context.Context, pool *pgxpool.Pool, keys *envelope.Keyring, batch int) (int, error) {
	if keys == nil {
		return 0, errors.New("decrypt-snapshots needs CD_SNAPSHOT_KEYS or CD_SNAPSHOT_KEYS_FILE")
	}
	return eachBatch(ctx, pool, batchSize(batch),
		`SELECT id, workspace_id, data_ciphertext, data_nonce, dek_wrapped, dek_nonce, key_id
		   FROM snapshots WHERE data IS NULL
		  ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, nil,
		func(tx pgx.Tx, rows pgx.Rows) (int, error) {
			todo, err := scanSealed(rows)
			if err != nil {
				return 0, err
			}
			for _, r := range todo {
				plain, err := keys.Open(r.s, envelope.SnapshotAAD(r.ws, r.id))
				if err != nil {
					return 0, fmt.Errorf("snapshot %s: %w", r.id, err)
				}
				if _, err := tx.Exec(ctx,
					`UPDATE snapshots SET data = $2::jsonb, data_ciphertext = NULL, data_nonce = NULL,
					        dek_wrapped = NULL, dek_nonce = NULL, key_id = NULL
					  WHERE id = $1 AND data IS NULL`,
					r.id, string(plain)); err != nil {
					return 0, err
				}
			}
			return len(todo), nil
		})
}

type sealedRow struct {
	id, ws uuid.UUID
	s      envelope.Sealed
}

func scanSealed(rows pgx.Rows) ([]sealedRow, error) {
	var out []sealedRow
	for rows.Next() {
		var r sealedRow
		if err := rows.Scan(&r.id, &r.ws, &r.s.Ciphertext, &r.s.Nonce, &r.s.WrappedDEK, &r.s.WrapNonce, &r.s.KeyID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// eachBatch runs query (the batch size is $1, then args) and fn in one
// transaction per batch until a batch comes back empty.
func eachBatch(ctx context.Context, pool *pgxpool.Pool, batch int, query string, args []any,
	fn func(tx pgx.Tx, rows pgx.Rows) (int, error)) (int, error) {
	total := 0
	for {
		n, err := func() (int, error) {
			tx, err := pool.Begin(ctx)
			if err != nil {
				return 0, err
			}
			defer tx.Rollback(ctx) //nolint:errcheck // no-op once committed
			rows, err := tx.Query(ctx, query, append([]any{batch}, args...)...)
			if err != nil {
				return 0, err
			}
			n, err := fn(tx, rows)
			rows.Close()
			if err != nil {
				return 0, err
			}
			return n, tx.Commit(ctx)
		}()
		if err != nil {
			return total, err
		}
		total += n
		if n == 0 {
			return total, nil
		}
	}
}
