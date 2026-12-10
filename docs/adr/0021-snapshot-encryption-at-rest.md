# 0021: Snapshots encrypted at rest with per-snapshot data keys

- **Status:** accepted
- **Date:** 2026-12-10
- **Closes:** accepted risk A2 in [security-assessment.md](../security-assessment.md)

## Context

A snapshot is the collector's JSON for one machine: OS build, patches, services, firewall, audit policy, local accounts. It is a map of that machine's weaknesses. Until now it sat in `snapshots.data` as plain `jsonb`. Row-level security keeps workspaces apart, but anyone who gets the database files, a backup, or an owner connection reads every snapshot. Full-disk encryption does not help once the database is running or a dump has left the host.

Requirements:
- No new dependency, no KMS service: self-hosted on one PC must keep working.
- Keys can be rotated without re-encrypting every document.
- A ciphertext copied onto another row (another workspace's, say) must not decrypt there.
- Callers (assessments, twins, copilot, reports, scans) stay unchanged.
- `sha256` keeps meaning "hash of the uploaded document".

## Decision

**Envelope encryption in the Postgres adapter, using only Go's standard library** (`crypto/aes`, `crypto/cipher`, `crypto/rand`; package `internal/adapters/envelope`).

- **Data key (DEK).** Every snapshot gets a fresh random 256-bit key. The document is sealed with AES-256-GCM under it, with a random 96-bit nonce. A DEK seals exactly one document.
- **Key-encryption key (KEK).** The DEK is sealed (wrapped) with AES-256-GCM under a KEK from configuration. The row stores `data_ciphertext`, `data_nonce`, `dek_wrapped`, `dek_nonce` and `key_id`, the KEK's id. GCM rather than AES-KW: the same audited primitive as the data, it takes associated data, and the standard library has no AES-KW.
- **Associated data binds each row.** The document's AAD is `cyberditto/snapshot/v1 ‖ 0 ‖ workspace_id ‖ snapshot_id` (raw 16-byte UUIDs). The wrapped DEK's AAD is `cyberditto/snapshot-dek/v1 ‖ 0 ‖ <document AAD> ‖ 0 ‖ key_id`. Moving a ciphertext or a wrapped DEK to another row, or relabelling its key id, fails authentication. The snapshot id is part of the AAD, so the adapter now chooses it (`uuid.New()`, crypto/rand) instead of the database default.
- **Keys from configuration.** `CD_SNAPSHOT_KEYS` holds comma-separated `id:base64(32 bytes)` entries; `CD_SNAPSHOT_KEYS_FILE` names a file (a mounted secret) with the same content. Setting both is an error. The **first** entry seals new snapshots; every entry can open. Ids are 1 to 32 of `A-Z a-z 0-9 _ -`. Errors never print key material.
- **Where it happens.** `postgres.AssetRepo.CreateSnapshot` seals; `GetSnapshot` opens. Nothing else reads `snapshots.data` (`ListSnapshots` returns summaries only), so no caller changed. A sealed row that fails to open is an error, never empty data.
- **sha256** stays the SHA-256 of the uploaded bytes. Newly sealed rows return exactly the uploaded bytes. Rows sealed by `encrypt-snapshots` return Postgres's `jsonb` rendering, as they did before.
- **Schema (migration 0017).** `data` becomes nullable; a check constraint requires either plaintext `data` or all five sealed columns, never both, never neither. The app role keeps `SELECT, INSERT` only: snapshots stay immutable for it.

### Production must have a key; dev and test may not

- With `CD_ENV` anything but `dev` or `test` (unset means `prod`), the API and worker **refuse to start** without a key, before connecting to the database.
- In `dev` and `test` with no key, new snapshots are stored in **plaintext**, and the API logs one warning at start saying so. Local development, the integration tests and existing dev databases keep working with no setup.
- Reading a sealed row without the key fails with a clear error instead of returning nothing.

### Existing rows, rotation, rollback (`cmd/migrate`, run as the database owner)

- `migrate encrypt-snapshots` seals every plaintext row under the primary key. `selfhost.yml`, the Kubernetes migrate Job and Render's pre-deploy step run it after `up`, so upgrading encrypts old snapshots.
- `migrate rewrap-snapshots` re-wraps every DEK that is not under the primary key. Document ciphertexts are untouched, so rotation costs one small AES operation per row. Rotation is: add the new key first in `CD_SNAPSHOT_KEYS`, keep the old one after it, deploy, run `rewrap-snapshots`, then remove the old key.
- `migrate decrypt-snapshots` turns sealed rows back into plaintext. It exists only so that 0017's Down can run: SQL never sees the keys and cannot decrypt, so the Down section **refuses while any sealed row exists**.
- All three work in batches (`CD_SNAPSHOT_BATCH`, default 100), one transaction per batch with `FOR UPDATE SKIP LOCKED`. They only select rows still needing work, so they are idempotent and safe to interrupt and repeat. The owner is not bound by RLS, so every workspace is covered.

## Consequences

- A database dump, a stolen volume or a backup without the key reveals snapshot metadata (asset, version, hash, time) but not the documents.
- **Not protected:** a process holding the key. That includes the running API, and anyone who can read its environment or the mounted key file. Defence there stays RLS, the app role and host hardening.
- **Losing every copy of the key loses every sealed snapshot.** Back up the key separately from the database ([deploy.md](../deploy.md), [backup-restore.md](../backup-restore.md)).
- Postgres no longer checks that a sealed document is JSON. The upload path validates the document first, and GCM authenticates it.
- Random nonces under one KEK are safe up to about 2^32 wrapped DEKs, far beyond any realistic snapshot count. Rotate the KEK long before that.

## Rejected alternatives

- **pgcrypto in SQL.** The key would travel in every query and could end up in database logs.
- **One key for all documents, no envelope.** Rotation would mean re-encrypting every document, and one nonce misuse would expose everything.
- **A KMS (Vault, cloud KMS) now.** It adds a service the single-PC install doesn't have. A KMS can later supply the KEK through the same keyring.
- **Encrypting in the app layer.** Every service would need the key; keeping it in the adapter leaves callers unchanged.
- **Plaintext allowed in prod with a warning.** A forgotten key would silently leave A2 open. Failing to start is the secure default, as with `CD_ENV`.
