# 0023: Collector output signing with a per-machine Ed25519 key, pinned on first use

- **Status:** accepted
- **Date:** 2026-12-10

## Context

MASTER_PLAN §5.10 asks for signed collector output. Until now an upload carried only an optional `X-Snapshot-SHA256`: that catches corruption in transit but not a snapshot edited on disk, or one made up and uploaded with a leaked upload token. A snapshot decides what the twin looks like and what the posture score says, so who produced it matters.

Constraints:
- The collector is a single static binary with no dependencies beyond the Go standard library, and it often runs on machines with no CyberDitto account of their own.
- Snapshots reach the API three ways: a file uploaded in the console, `--upload`, and the scan helper / local scanner, which read the file the elevated collector wrote and post it. A signature has to survive all three.
- Older collectors, unelevated runs and the `fake` lab provider produce unsigned snapshots, and must keep working.
- Release signing (cosign, Authenticode; §6.6) proves who built the binary. It says nothing about which machine produced a given snapshot.

## Decision

**Key.** On its first elevated run the collector creates an Ed25519 key pair for the machine and keeps the private key (PKCS#8 PEM, `signing-key.pem`) in `%ProgramData%\CyberDitto\collector-key\` (`/var/lib/cyberditto/collector-key/` elsewhere).
- On Windows the directory is created with a protected DACL: full control for SYSTEM, Administrators and the owner only, with nothing inherited from ProgramData. The key file inherits it.
- The collector refuses a key directory or key file that is a junction or symlink, or that is owned by anyone other than Administrators, SYSTEM or the current user. Outside Windows it also refuses group or world access. A standard user can create folders in ProgramData, so without these checks they could plant a key there in advance and sign as the machine.
- The default directory is used only on an elevated run. An unelevated run never creates it; it writes an unsigned snapshot and says so on stderr. `--key-dir` chooses another directory, and `--sign=false` turns signing off.
- The private key never leaves the directory. It is not in the snapshot, the pseudonymisation map, or anything uploaded.

**What is signed.** The signature is embedded in the document, not kept in a separate `.sig` file, so it travels with the snapshot on every path:

```json
"signature": {"alg": "ed25519", "public_key": "<base64, 32 bytes>", "signature": "<base64, 64 bytes>"}
```

- The signature is Ed25519 over `"cyberditto.snapshot.v1:" || SHA-256(canonical)`. The prefix keeps a snapshot signature from ever being valid for anything else.
- `canonical` is the document parsed as JSON, with the top-level `signature` member removed, then written as follows:
  - object members sorted by key, compared bytewise;
  - no insignificant whitespace;
  - numbers exactly as written;
  - strings with only `"`, `\` and control characters (`\u00XX`) escaped, everything else raw UTF-8.
- This does not use `encoding/json`'s encoder, so a change in Go's encoder cannot break signatures. Pretty-printing and member order do not matter.
- Signing is the last step, after pseudonymisation, so it covers exactly what is written and uploaded.
- The snapshot also records `elevated` (true, false, or absent when unknown), and the signature covers it.

**Verification (API).** `asset.VerifySignature` holds its own copy of the canonical form; the two modules are separate deployables. The collector's test vector (`services/collector/internal/signing/testdata/signed_vector.json`) is copied into `services/api/internal/domain/asset/testdata/`, and both test suites verify it, so the two copies cannot drift apart unnoticed.

On upload, through any of the three paths:
- **No signature:** accepted, shown as `unsigned`.
- **Signature present but invalid** (malformed, unsupported alg, or does not verify): **422**, and nothing is stored.
- **Valid signature:** stored. Migration 0018 adds:
  - `asset_signing_keys`: the first signed upload for an asset pins its key (trust on first use; a concurrent first upload loses to whichever insert committed first);
  - `snapshot_signatures`: each signed snapshot's result, `verified` (matches the pin) or `key_changed` (valid, but by a different key).
- A different key is **accepted and flagged, not rejected**. A reinstalled machine, a deleted key directory, and a snapshot from another machine all look the same, and only a person can tell them apart.

Both tables are append-only for the app role and protected by RLS `workspace_isolation`. The repository checks, under RLS, that the snapshot belongs to the asset in the caller's workspace, because foreign keys ignore RLS. Snapshot summaries (list, get, upload response) carry `"signature": "verified" | "key_changed" | "unsigned"`, and the machine page shows it as a badge.

## Consequences

- An edited snapshot file no longer uploads: a bad signature is refused. A forged snapshot needs the machine's private key, which only administrators on that machine can read. A snapshot from a different machine shows as "key changed".
- TOFU trusts whatever signs first. If the first signed upload is forged, the real machine later shows "key changed". The badge exists so a person looks, and the threat model already treats the machine's administrators as trusted.
- **Trusting a new key** (migration 0019): on a snapshot marked "key changed", an owner or admin can choose "Trust key". It replaces the pin (recording who and when), is audited as `asset.signing_key.trust` with both key fingerprints, and needs a signed-in session. Recorded results stay append-only: a flagged snapshot whose key is now the pinned one reads as verified, and later snapshots signed by the old key are flagged.
- The public key is a stable per-machine identifier inside every signed snapshot, including pseudonymised ones. It names nothing (no hostname, user or address), but it links one machine's snapshots to each other. That is the point of pinning. `--sign=false` leaves it out.
- An API older than this change rejects signed snapshots: its strict document parser does not know `signature` or `elevated`. Upgrade the server before the collectors.
- Recording the result runs after the snapshot row is stored, not in the same transaction, to keep this change out of the snapshot repository (snapshot encryption at rest is being changed there at the same time). If that write fails, the upload returns an error and the stored snapshot shows as `unsigned`. That errs toward less trust, never more.

## Alternatives rejected

- **Detached `.sig` file.** Simple for `--output`, but the scan helper and console uploads would need a second file and a second request field, and it is easy to lose.
- **Signing the exact bytes.** The signature member cannot be inside the bytes it signs without a canonical form or text splicing, and any re-encoding would break it.
- **cosign/minisign per snapshot.** It adds a dependency and a key-management story to a dependency-free binary, for no gain over Ed25519 from the standard library.
- **Rejecting a changed key.** A reinstall would lock the machine out of uploads with no way to fix it in the console.
- **Keeping the key in the user's profile.** Every user would get their own "machine" key, so the flag would fire whenever a different person ran the scan. Any user could also sign as the machine.
