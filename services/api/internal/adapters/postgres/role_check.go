package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckAppRole refuses a connection that would make row-level security a
// no-op: a superuser, a role with BYPASSRLS, or the owner of the tables
// (owners are exempt from their tables' policies). Managed Postgres often
// hands out exactly such a role by default, and nothing else would notice.
func CheckAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	var user string
	var super, bypass bool
	if err := pool.QueryRow(ctx,
		`SELECT current_user, rolsuper, rolbypassrls FROM pg_roles WHERE rolname = current_user`,
	).Scan(&user, &super, &bypass); err != nil {
		return fmt.Errorf("postgres: read the connected role: %w", err)
	}
	if super || bypass {
		return fmt.Errorf("postgres: the API connects as %q, which bypasses row-level security (superuser or BYPASSRLS); connect as the cyberditto_app role (docs/self-host.md)", user)
	}
	var owned int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM pg_tables WHERE schemaname = 'public' AND tableowner = current_user`,
	).Scan(&owned); err != nil {
		return fmt.Errorf("postgres: read table owners: %w", err)
	}
	if owned > 0 {
		return fmt.Errorf("postgres: the API connects as %q, which owns %d tables and so is exempt from row-level security; connect as the cyberditto_app role (docs/self-host.md)", user, owned)
	}
	return nil
}
