# Backup and restore

For the self-hosted stack ([self-host.md](self-host.md)). The commands
assume you are in the repository root and use this shorthand:

```sh
dc() { docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env "$@"; }
```

## What to back up

| What | Where | Needed? |
|---|---|---|
| Database: users, assets, snapshots, twins, assessments, runs, Copilot threads, the audit log | `pg_data` volume | **Yes.** This is everything. |
| Lab job-signing key | `api_secrets` volume (`lab-signing.key`) | Only with real twins. Without it the API makes a new key; existing twins keep working because each job carries the public key, but keep it to avoid confusion when reading old audit entries. |
| `deploy/compose/selfhost.env` | the host | **Yes.** Holds the database passwords and the lab token. Store it like a password. |
| Golden image | `cyberditto-lab` volume | No. It is large (about 12 GB) and is rebuilt with `golden-build`. |
| TLS certificates | `caddy_data` volume | No. Caddy gets them again. |
| Local model weights | `ollama` volume | No. `ollama pull` fetches them again. |

Snapshots in the database hold pseudonymised configuration of real
machines. Treat backups as confidential: encrypt them at rest and limit who
can read them.

## Back up

A consistent logical dump while everything keeps running:

```sh
mkdir -p backups
dc exec -T postgres pg_dump -U cyberditto -d cyberditto --format=custom --no-owner \
  > "backups/cyberditto-$(date +%Y%m%d-%H%M%S).dump"
```

And, with real twins, the signing key:

```sh
dc run --rm --no-deps -v "$PWD/backups:/out" --entrypoint sh api \
  -c 'cp /var/lib/cyberditto/secrets/lab-signing.key /out/ 2>/dev/null || echo "no lab key yet"'
```

Check the dump is readable before you rely on it:

```sh
dc exec -T postgres pg_restore --list < backups/cyberditto-YYYYMMDD-HHMMSS.dump | head
```

Schedule the dump with cron or a systemd timer and copy the files off the
machine. The database is small (megabytes per hundred snapshots), so daily
dumps with 30 days' retention are cheap.

## Restore

Restoring replaces everything in the database.

1. Stop the services that write to it:

   ```sh
   dc stop api web
   ```

2. Recreate the database and load the dump:

   ```sh
   dc exec -T postgres dropdb -U cyberditto --force cyberditto
   dc exec -T postgres createdb -U cyberditto cyberditto
   dc exec -T postgres pg_restore -U cyberditto -d cyberditto --no-owner --exit-on-error \
     < backups/cyberditto-YYYYMMDD-HHMMSS.dump
   ```

   The app role `cyberditto_app` is a cluster-wide role and survives the
   drop; the dump restores its grants and the row-level security policies.

3. Bring the schema up to this release (a no-op if the dump is from the same
   version) and restart:

   ```sh
   dc up -d
   ```

   The `migrate` service runs first, then the API.

4. Sign in and check the data is there. `GET /healthz` returns 200 once the
   API is up.

To restore onto a new machine, copy `selfhost.env` first so the passwords
match, start only Postgres (`dc up -d postgres`), then follow steps 2 and 3.

## Point-in-time recovery

The dumps above are point-in-time snapshots. If you need recovery to any
moment, run Postgres with WAL archiving (for example with pgBackRest or
WAL-G) instead; that is outside what this compose file sets up.
