# Security assessment (v2.0, December 2026)

A self-assessment of CyberDitto against a practical subset of
[OWASP ASVS 4.0.3](https://owasp.org/www-project-application-security-verification-standard/)
Level 2, plus the LLM and lab-specific questions this product raises. It is
a code-and-configuration review by the project itself, not a third-party
penetration test. Report anything it missed through [SECURITY.md](../SECURITY.md).

**Scope.** The Go API (`services/api`), the console and site
(`apps/web`), labd and the in-guest agent (`services/lab`), the Copilot and
MCP server, and the self-hosted deployment (`deploy/compose/selfhost.yml`,
`deploy/caddy/Caddyfile`). Threat model: [threat-model.md](threat-model.md).

**Method.** A reviewer who had not written the code read every route,
middleware, repository and migration against the ASVS requirements below,
checking each claim in code rather than comments. Findings were fixed and
re-tested, both with unit and integration tests and against the self-hosted
stack running behind Caddy over HTTPS.

## Summary

| Area | Result | Notes |
|---|---|---|
| V2 Authentication | Pass, with accepted gaps | Argon2id (19 MiB, t=2, p=1); 12-character minimum; per-IP and per-account rate limits; atomic first-run setup; constant work for unknown emails. Passkeys (WebAuthn, user verification required) can replace the password ([ADR 0022](adr/0022-passkeys.md)). No MFA enforcement or breached-password check yet (A1). |
| V3 Session management | Pass | 256-bit random tokens stored as SHA-256; `__Host-` cookie, HttpOnly, Secure, SameSite=Lax; new session at login; server-side logout; 12 h absolute and 30 min idle timeouts. |
| V4 Access control | Pass | One policy check on every route (`requireCapability` → `CanScoped`); approver gating in RBAC and again in preflight; Postgres row-level security on every workspace table, with the API connecting as a non-owner role. |
| V5 Validation and injection | Pass | All SQL through sqlc with bind parameters; 1 MiB body limit (5 MiB for snapshots); strict JSON decoding; `exec.Command` only with fixed programs and argument lists; PowerShell literals escaped, including typographic quotes. |
| V7 Errors and logging | Pass, with an accepted gap | Problem+json errors with no internals; hash-chained, append-only audit log; failed sign-ins audited; refusals and server errors logged with a request id and client address. Handlers do not yet log the underlying error of a 500 (A3). |
| V8 Data protection | Partial | API tokens and sessions stored hashed; `Cache-Control: no-store` on every API response. Snapshots are encrypted at rest with per-snapshot AES-256-GCM data keys wrapped by an operator-held key ([ADR 0021](adr/0021-snapshot-encryption-at-rest.md)); A2 closed. |
| V9 Communications | Pass | TLS at the proxy with HSTS; mTLS (TLS 1.3, pinned server certificate, per-twin client certificates) between labd and each twin's agent; the API-to-labd and API-to-Postgres links are private (loopback or an internal Docker network with no route out). |
| V13/V14 API and configuration | Pass | CSRF: SameSite plus an Origin allow-list, plus JSON-only bodies and `Sec-Fetch-Site` checks for cookie requests; CSP, HSTS, `frame-ancestors 'none'`, nosniff on the API and the console; pinned dependencies and images; non-root containers. |
| LLM (Copilot) | Pass | Model output never selects tools, builds proposals or starts runs; answers must cite evidence or are replaced by the template; read-scoped API tokens cannot reach the Copilot or start runs. |
| Lab invariants (MASTER_PLAN §6.4) | Pass | No code path executes an attack technique anywhere but a lab twin. Verified on real hardware: see "Lab verification" below. |

No high-severity issue was found.

## Findings and fixes

| # | Finding | Severity | ASVS | Status |
|---|---|---|---|---|
| F1 | The console sent no security headers, and HSTS was only sent when the API itself terminated TLS, which in production it never does. | Medium | V14.4 | **Fixed.** Next.js sends CSP, `X-Frame-Options`, nosniff, Referrer- and Permissions-Policy (`apps/web/next.config.ts`); the API sends HSTS whenever it runs with `CD_ENV=prod`; Caddy adds HSTS at the edge. |
| F2 | First-run setup checked "no users yet" and then inserted in separate statements, so two racing requests could both create an owner. | Medium | V2.1, V4.1.3 | **Fixed.** `SetupOwner` does the check and all inserts in one transaction behind an advisory lock. Tested with 8 concurrent setups against Postgres: exactly one succeeds. |
| F3 | Sessions lasted 30 days with no idle timeout. | Medium | V3.3.2 | **Fixed.** 12 h absolute, 30 min idle (migration 0007 adds `sessions.last_seen_at`, refreshed at most once a minute). An idle session is revoked, not just refused. |
| F4 | The sign-in rate limit keyed only on the TCP peer, so behind a reverse proxy every user shared one budget, and anyone could lock everyone out; there was no per-account limit. | Medium | V2.2.1 | **Fixed.** `CD_TRUSTED_PROXIES` names the proxies whose `X-Forwarded-For` is believed (only the entry the proxy appended is used; spoofed entries are ignored); a second limit applies per account. |
| F5 | Failed sign-ins, authorisation refusals and server errors left no record. | Medium | V7.1.3, V7.2 | **Fixed.** Failed sign-ins for real accounts are written to the audit log; 401, 403, 415, 429 and 5xx responses are logged with a request id (also returned as `X-Request-Id`). |
| F6 | No MFA, passkeys, breached-password check or password change. | Low | V2.1.5, V2.1.7, V2.8 | **Partly fixed.** Password change (December 2026) and passkeys ([ADR 0022](adr/0022-passkeys.md): discoverable, user-verified, origin-bound, single-use challenges, clone detection) are done. MFA enforcement and a breached-password check remain open (A1). |
| F7 | The CSRF check allowed requests with no `Origin`, and request bodies were parsed whatever their `Content-Type`. | Low | V13.2.5 | **Fixed.** With a session cookie, a body must be JSON (415 otherwise) and a request without `Origin` must not be marked cross-site by `Sec-Fetch-Site`. |
| F8 | Sign-in returned faster for unknown emails, and emails were case-sensitive. | Low | V2.2 | **Fixed.** Unknown emails are verified against a dummy Argon2id hash; emails are trimmed and lower-cased and matched case-insensitively. |
| F9 | labd listened on all interfaces by default; only the compose file restricted it. | Low | V9.2.2 | **Fixed.** The binary defaults to `127.0.0.1:7070`; the container image sets `:7070` and compose publishes it to loopback only (no published port at all in the self-hosted stack). The channel stays plain HTTP with a bearer token on that private link (A4). |
| F10 | `psQuote` did not escape the typographic quotes PowerShell also treats as string delimiters. | Low | V5.3 | **Fixed** and tested. Only reviewed constants reach remediation scripts, so it was not exploitable. |
| F11 | `.env.example` listed settings nothing reads, including `CD_REQUIRE_PASSKEY_FOR_ADMIN` and `CD_ENVELOPE_KEY_FILE`, which suggested protections that do not exist. | Low | V14.1 | **Fixed.** Removed. Snapshot encryption now exists for real, configured with `CD_SNAPSHOT_KEYS` (ADR 0021). |
| F12 | No read or idle timeout on the API's HTTP server. | Info | V14 | **Fixed.** 60 s read, 120 s idle (no write timeout, because of server-sent event streams). |

The Copilot work in the same release also tightened model output: an
answer about the environment that cites none of the evidence, one cut off
at the token limit, or reasoning a "thinking" model leaks before a lone
`</think>` is no longer shown; the cited template answer is used instead
(ADR 0015 amendment).

## Deployment review (December 2026, second pass)

The second pass reviewed the system as something deployed on the internet with several replicas, not only one machine. It found nothing critical.

| # | Finding | Severity | Status |
|---|---|---|---|
| F13 | First-run setup was open to whoever reached a fresh install first: a public deploy could be claimed before its owner signed in. | High | **Fixed.** In production, setup needs a code: `CD_SETUP_TOKEN`, or a one-time code printed to the API log while no users exist. The comparison is constant-time. Tested. |
| F14 | Each sign-in held a 19 MiB Argon2id buffer with no limit on how many ran at once, so a burst of sign-ins could exhaust memory. | Medium | **Fixed.** At most `CD_HASH_SLOTS` (4) hashes run at once; others wait briefly, then get 503. |
| F15 | The per-account sign-in limit counted attempts from anywhere, so anyone could lock the owner out by failing sign-ins with the owner's email. | Medium | **Fixed.** Failures are counted per account *and* address (10 in 15 min). Failures across all addresses only add a 2 s delay after 30. Successful sign-ins are never blocked by others' failures. Counts are kept in Postgres (`auth_failures`, hashed keys) so they hold across replicas. IPv6 clients are grouped by /64. Tested. |
| F16 | With `CD_ENV` unset, the API ran in dev mode: no Secure cookies, no HSTS. | Medium | **Fixed.** Unset now means `prod`. Dev must be asked for (`.env.example` sets it). |
| F17 | Row-level security would silently not apply if the API connected as a superuser, a `BYPASSRLS` role, or the table owner. | Medium | **Fixed.** The API checks its role at startup and refuses to run. |
| F18 | API-to-labd could only be plain HTTP, and any holder of the lab token could create twins that trust their own job key. | Medium | **Fixed.** labd serves TLS 1.3 with optional client-certificate auth (`LABD_TLS_*`); the control plane presents a client certificate (`CD_LAB_*_FILE`) and refuses http to public addresses; labd can pin the control plane's job key (`LABD_JOB_PUBLIC_KEY`). Replaces A4. |
| F19 | QEMU ran with its seccomp sandbox off, and the lab container kept Docker's default capabilities. | Medium | **Fixed.** `-sandbox on,obsolete=deny,resourcecontrol=deny` (not `elevateprivileges=deny`: it blocks the `setsid` in the child that bridges the agent socket; the container rules out privilege gain instead); the lab and every self-host service drop all capabilities (`no-new-privileges`). The API, web, migrate and Caddy root filesystems are read-only. Checked on the real lab: QEMU runs with seccomp mode 2 and no effective capabilities, and twins build and run. |
| F20 | Placeholder secrets (`CHANGE_ME`) were accepted by the binaries. | Low | **Fixed.** The API, labd and migrate refuse them. Lab tokens must be at least 32 characters. |
| F21 | The dev Postgres was published on all interfaces. | Low | **Fixed.** Loopback only. |
| F22 | A production web build without `NEXT_PUBLIC_API_URL` called `localhost:8080`. | Low | **Fixed.** Production defaults to the same origin. |
| F23 | Twin event streams stayed open after the session that opened them ended. | Low | **Fixed.** Streams end after 15 minutes and must reconnect with a valid session. |
| F24 | Self-host trusted `X-Forwarded-For` from every private range. | Low | **Fixed.** Only Caddy's fixed internal address is trusted. |
| F25 | Images were tagged, not pinned; `govulncheck@latest`; no JavaScript audit; no update automation. | Low | **Fixed.** Postgres, Caddy and Ollama are pinned by digest; govulncheck is pinned; CI runs `pnpm audit` for production dependencies; Dependabot covers Go, npm, Docker and Actions. |
| F26 | The collector would upload a snapshot over plain http to any host. | Low | **Fixed.** http only to loopback. |
| F27 | A real `snapshot.json` could be committed by mistake. | Low | **Fixed.** Git-ignored, and CI rejects tracked snapshots, `.env` files, keys and certificates. |
| F28 | A sign-in for an unknown email returns a few milliseconds faster than for a known one, under load. | Info | Open. The dummy hash keeps the work the same; the remaining difference is database lookups. Rate limits make it impractical to enumerate. |

Scale-out also closed a safety bug: with two replicas, the kill switch on one could treat a run still executing on the other as orphaned and revert its twin mid-test. Abort now goes through the job queue ([ADR 0019](adr/0019-durable-jobs-and-scale-out.md)).

## Accepted risks

- **A1. Single-factor sign-in.** Passwords with rate limits and
  Argon2id, or a passkey (WebAuthn) instead
  ([ADR 0022](adr/0022-passkeys.md)). A passkey needs the device plus its
  PIN or biometric and cannot be phished to another site, but it is an
  alternative to the password, not a second factor: requiring MFA for
  owners and admins, and a breached-password check, are still open.
  Mitigation now: deploy on a private network or behind an
  identity-aware proxy, and use passkeys.
- **A2. Snapshots unencrypted at rest.** *Closed* ([ADR 0021](adr/0021-snapshot-encryption-at-rest.md)):
  each snapshot is sealed with AES-256-GCM under its own random data key,
  which is wrapped by a key-encryption key from `CD_SNAPSHOT_KEYS` (or a
  mounted key file). Associated data binds every ciphertext to its
  workspace and snapshot id, so rows cannot be swapped. The API refuses to
  start outside `CD_ENV=dev`/`test` without a key; `migrate
  encrypt-snapshots` seals older rows and runs on every deploy;
  `rewrap-snapshots` rotates keys without re-encrypting documents. What
  remains: a process that holds the key (the running API and worker) can
  read snapshots, so RLS, the app role and host hardening still matter. The
  key must be backed up apart from the database
  ([deploy.md](deploy.md#snapshot-encryption-key)). Running the collector
  with `-pseudonymise` is still recommended.
- **A3. 500s don't log their cause.** *Closed:* every 500 now logs the
  underlying error with the request id.
- **A4. API-to-labd is HTTP with a bearer token.** *Closed for remote
  labs* (F18): TLS 1.3 with client certificates and a pinned job key. A
  lab on loopback or an internal Docker network may still use plain HTTP.
- **No `FORCE ROW LEVEL SECURITY`.** RLS binds the app role because that
  role does not own the tables; migrations run as the owner on purpose.
- **An approver can approve their own Copilot proposal.** Separation of
  duties between proposer and approver is a policy choice left to the
  workspace for now.
- **Isolation is checked once per run**, at start, for runs of at most
  30 minutes; the twin's network configuration is fixed by labd for the
  VM's lifetime and cannot be changed from inside the guest.
- **`'unsafe-inline'` in the console's CSP** for Next.js's inline bootstrap
  and theme scripts. Nonce-based CSP would force every page to render
  dynamically; the console renders no user-supplied HTML.

## Lab verification (real hardware)

On 7 to 8 December 2026 the full loop ran on real hardware: a Windows 11
Home host, with Windows 11 Enterprise LTSC Evaluation in QEMU/KVM inside
Docker Desktop's WSL2 VM.

- **Golden image:** unattended build, 115 minutes, 10.8 GiB, Secure Boot and
  a software TPM.
- **Twin:** built from a pseudonymised snapshot of the host in 5.5 minutes
  (imaging, provisioning, applying configuration, verifying). Measured
  fidelity 97.06 %, with 33 of 34 compared settings matching. The one
  mismatch is the OS build (26100 in the twin, 26300 on the host). Nine
  known gaps are reported, not hidden.
- **Run:** six benign discovery tests from the pinned Atomic Red Team
  catalog. All seven preflight checks passed. One of them is a live
  isolation check: an in-twin probe found all 7 egress targets
  unreachable. Each test really ran inside the twin; its output is kept as
  evidence. All six were classified "missed", which is correct for a stock
  configuration with process-creation auditing and script-block logging
  off. The twin was reverted afterwards.

## How to re-check

```sh
task lint test                                    # unit tests, including the hardening tests
go test -tags integration ./internal/adapters/postgres/   # with CD_TEST_DATABASE_URL set
curl -skI https://<your-host>/login                # CSP, HSTS, X-Frame-Options
curl -skI https://<your-host>/api/v1/auth/setup-status   # default-src 'none', no-store
```
