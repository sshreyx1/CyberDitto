// Command migrate applies goose migrations against CD_DATABASE_URL.
// Usage: migrate [up|down|status|grant-app-login|encrypt-snapshots|
// rewrap-snapshots|decrypt-snapshots] (default: up).
//
// The *-snapshots commands manage snapshot encryption at rest
// (docs/adr/0021) with the keys in CD_SNAPSHOT_KEYS or
// CD_SNAPSHOT_KEYS_FILE, in batches of CD_SNAPSHOT_BATCH rows (default
// 100). Each is idempotent and safe to interrupt and run again.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // database/sql driver, required by goose
	"github.com/pressly/goose/v3"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/envelope"
	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/postgres"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	dsn := os.Getenv("CD_DATABASE_URL")
	if dsn == "" {
		slog.Error("CD_DATABASE_URL is required")
		os.Exit(1)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		slog.Error("open database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	goose.SetBaseFS(postgres.MigrationsFS)
	if err := goose.SetDialect("postgres"); err != nil {
		slog.Error("set dialect", "error", err)
		os.Exit(1)
	}

	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	switch cmd {
	case "up":
		err = goose.Up(db, "migrations")
	case "down":
		err = goose.Down(db, "migrations")
	case "status":
		err = goose.Status(db, "migrations")
	case "grant-app-login":
		err = grantAppLogin(db)
	case "encrypt-snapshots":
		err = snapshotKeys(dsn, "encrypted", postgres.EncryptSnapshots)
	case "rewrap-snapshots":
		err = snapshotKeys(dsn, "rewrapped", postgres.RewrapSnapshots)
	case "decrypt-snapshots":
		err = snapshotKeys(dsn, "decrypted", postgres.DecryptSnapshots)
	default:
		slog.Error("unknown migrate command", "cmd", cmd,
			"want", "up|down|status|grant-app-login|encrypt-snapshots|rewrap-snapshots|decrypt-snapshots")
		os.Exit(1)
	}
	if err != nil {
		slog.Error("migrate", "cmd", cmd, "error", err)
		os.Exit(1)
	}
	slog.Info("migrate ok", "cmd", cmd)
}

// snapshotKeys runs one of the bulk snapshot key operations as the owner.
func snapshotKeys(dsn, done string, op func(context.Context, *pgxpool.Pool, *envelope.Keyring, int) (int, error)) error {
	keys, err := envelope.FromEnv(os.Getenv)
	if err != nil {
		return err
	}
	if keys == nil {
		return fmt.Errorf("set %s or %s", envelope.EnvKeys, envelope.EnvKeysFile)
	}
	batch, _ := strconv.Atoi(os.Getenv("CD_SNAPSHOT_BATCH"))
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
	defer cancel()
	pool, err := postgres.NewPool(ctx, dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	n, err := op(ctx, pool, keys, batch)
	slog.Info("snapshots "+done, "rows", n, "primary_key_id", keys.PrimaryID())
	return err
}

// grantAppLogin gives the cyberditto_app role (created NOLOGIN by
// 0001_init.sql) a password and LOGIN rights, sourced from CD_APP_DB_PASSWORD
// — never from a migration file (docs/MASTER_PLAN.md §6.2: no secrets in
// committed SQL). The dev compose stack does the equivalent via
// deploy/compose/initdb/01-app-role.sh (which runs before any migration, on
// first container init); this subcommand is the same operation for CI and
// for any environment that provisions the role after running migrations.
func grantAppLogin(db *sql.DB) error {
	password := os.Getenv("CD_APP_DB_PASSWORD")
	if password == "" {
		return fmt.Errorf("CD_APP_DB_PASSWORD is required for grant-app-login")
	}
	if strings.Contains(password, "CHANGE_ME") || len(password) < 12 {
		return fmt.Errorf("CD_APP_DB_PASSWORD must be a random value of at least 12 characters, not the example")
	}
	// ALTER ROLE does not accept a bind parameter for PASSWORD; the value
	// comes only from our own env var, never user input, so building this
	// one statement with fmt.Sprintf (quoted via a literal, not
	// interpolated into identifiers) is the standard pattern — pgx/lib/pq
	// have no parameterized ALTER ROLE support.
	_, err := db.ExecContext(context.Background(),
		fmt.Sprintf(`ALTER ROLE cyberditto_app LOGIN PASSWORD %s`, quoteLiteral(password)))
	return err
}

// quoteLiteral escapes a string for use as a single-quoted SQL literal by
// doubling embedded single quotes (the standard SQL escaping, valid with
// Postgres's default standard_conforming_strings=on) — this is the one
// place in the codebase that must build SQL text rather than use a bind
// parameter, since ALTER ROLE ... PASSWORD has no parameterized form.
func quoteLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
