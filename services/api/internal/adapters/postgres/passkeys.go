package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// PasskeyRepo stores passkeys and WebAuthn ceremony state (migration
// 0016), hand-written pgx like members.go. Both tables hang off users,
// which are identity rows without RLS: every query names its user or its
// credential id.
type PasskeyRepo struct {
	pool *pgxpool.Pool
}

var _ ports.PasskeyRepository = (*PasskeyRepo)(nil)

func NewPasskeyRepo(pool *pgxpool.Pool) *PasskeyRepo {
	return &PasskeyRepo{pool: pool}
}

const passkeyColumns = `id, user_id, name, credential_id, public_key, sign_count, aaguid, transports,
	flags, attestation_format, created_at, last_used_at`

func scanPasskey(row pgx.Row) (iam.Passkey, error) {
	var p iam.Passkey
	var signCount int64
	var flags int16
	err := row.Scan(&p.ID, &p.UserID, &p.Name, &p.CredentialID, &p.PublicKey, &signCount, &p.AAGUID,
		&p.Transports, &flags, &p.AttestationFormat, &p.CreatedAt, &p.LastUsedAt)
	p.SignCount = uint32(signCount) //nolint:gosec // the column is checked to 0..2^32-1
	p.Flags = uint8(flags)          //nolint:gosec // the column is checked to 0..255
	if p.Transports == nil {
		p.Transports = []string{}
	}
	return p, err
}

func (r *PasskeyRepo) ListPasskeys(ctx context.Context, userID uuid.UUID) ([]iam.Passkey, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+passkeyColumns+` FROM user_passkeys
		WHERE user_id = $1 ORDER BY created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []iam.Passkey{}
	for rows.Next() {
		p, err := scanPasskey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *PasskeyRepo) CreatePasskey(ctx context.Context, p iam.Passkey) (iam.Passkey, error) {
	transports := p.Transports
	if transports == nil {
		transports = []string{}
	}
	format := p.AttestationFormat
	if format == "" {
		format = "none"
	}
	out, err := scanPasskey(r.pool.QueryRow(ctx, `INSERT INTO user_passkeys
		(user_id, name, credential_id, public_key, sign_count, aaguid, transports, flags, attestation_format)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING `+passkeyColumns,
		p.UserID, p.Name, p.CredentialID, p.PublicKey, int64(p.SignCount), p.AAGUID, transports, int16(p.Flags), format))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return iam.Passkey{}, ports.ErrPasskeyExists
	}
	return out, err
}

func (r *PasskeyRepo) DeletePasskey(ctx context.Context, userID, id uuid.UUID) (iam.Passkey, error) {
	p, err := scanPasskey(r.pool.QueryRow(ctx, `DELETE FROM user_passkeys WHERE id = $1 AND user_id = $2
		RETURNING `+passkeyColumns, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Passkey{}, ports.ErrNotFound
	}
	return p, err
}

func (r *PasskeyRepo) GetPasskeyByCredentialID(ctx context.Context, credentialID []byte) (iam.Passkey, error) {
	p, err := scanPasskey(r.pool.QueryRow(ctx, `SELECT `+passkeyColumns+` FROM user_passkeys
		WHERE credential_id = $1`, credentialID))
	if errors.Is(err, pgx.ErrNoRows) {
		return iam.Passkey{}, ports.ErrNotFound
	}
	return p, err
}

func (r *PasskeyRepo) RecordPasskeyUse(ctx context.Context, id uuid.UUID, signCount uint32, flags uint8) error {
	tag, err := r.pool.Exec(ctx, `UPDATE user_passkeys SET sign_count = $2, flags = $3, last_used_at = now()
		WHERE id = $1`, id, int64(signCount), int16(flags))
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ports.ErrNotFound
	}
	return nil
}

// ceremonyUser is NULL for a sign-in ceremony (uuid.Nil).
func ceremonyUser(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// SaveCeremony stores c and drops ceremonies that expired, so the table
// stays as small as the number of sign-ins begun in the last few minutes.
func (r *PasskeyRepo) SaveCeremony(ctx context.Context, c ports.PasskeyCeremony) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM passkey_ceremonies WHERE expires_at <= now()`); err != nil {
		return err
	}
	_, err := r.pool.Exec(ctx, `INSERT INTO passkey_ceremonies (challenge_hash, kind, user_id, state, expires_at)
		VALUES ($1, $2, $3, $4, $5)`, c.ChallengeHash, string(c.Kind), ceremonyUser(c.UserID), c.State, c.ExpiresAt)
	return err
}

// TakeCeremony deletes and returns the ceremony in one statement, so of
// two concurrent finishes only one gets it.
func (r *PasskeyRepo) TakeCeremony(ctx context.Context, kind ports.PasskeyCeremonyKind, challengeHash string, userID uuid.UUID) ([]byte, error) {
	var state []byte
	err := r.pool.QueryRow(ctx, `DELETE FROM passkey_ceremonies
		WHERE challenge_hash = $1 AND kind = $2 AND user_id IS NOT DISTINCT FROM $3 AND expires_at > now()
		RETURNING state`, challengeHash, string(kind), ceremonyUser(userID)).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ports.ErrNotFound
	}
	return state, err
}
