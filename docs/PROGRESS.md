# Progress

> Read this first at the start of every session (per `CLAUDE.md`). Then `docs/BLOCKERS.md` and `docs/OWNER_TODO.md`.

**Current phase:** 8 (hardening and launch) built on branch `phase-8/launch`; every phase 0 to 8 is built. The real lab now exists and is verified on real hardware: QEMU/KVM in Docker (ADR 0017) replaced the Hyper-V plan, so twins, the Fidelity Score, real test execution and outcome classification run end to end (see "Real lab verification" below). The phase branches are all merged into `main`; later work lands on `main` directly (see "Session 2026-12-08 (evening)"). What is still not built is listed under "Next action".
**Last updated:** 2026-12-11.

## Phase 0 checklist

- [x] Fresh repo (confirmed empty on GitHub before starting — no old commits, no forks), `LICENSE` (All Rights Reserved — see note below), `README.md` stub, `SECURITY.md`, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`
- [x] `CLAUDE.md` (`.claude/` was later removed per owner request — see note below)
- [x] Commit-msg attribution guard (`.githooks/commit-msg` + `core.hooksPath` set locally) — **verified**: rejects a message containing a `Co-Authored-By: Claude` trailer, accepts a clean one
- [x] Repo-local commit identity set to the GitHub no-reply address (`174120481+sshreyx1@users.noreply.github.com`), not the personal email that was in global git config
- [x] `.gitignore` repo-hygiene guard (blocks `security_posture.json`, `*.vagrant*`, `.vagrant/`, `node_modules/`, `.env*` except `.env.example`, anything under `legacy/`)
- [x] `docs/threat-model.md` v0, `docs/architecture.md`
- [x] ADRs 0001–0011 (`docs/adr/`), indexed in `docs/DECISIONS.md`
- [x] `api/openapi.yaml` with a health endpoint (auth stubs land with Phase 1 auth work)
- [x] Go side of the monorepo: `go.work` + `services/api` (Go 1.26.10) with `cmd/api` (health endpoint on stdlib `ServeMux`) and `internal/domain`, `internal/transport/http` — **build, vet and tests verified green** (see note below on how)
- [x] `Taskfile.yml` (dev/build/test/vet/lint wired to the Go module; gen/demo/e2e/release are placeholders until the phases that need them)
- [x] CI skeleton: `.github/workflows/ci.yml` (Go build/vet/test + repo-hygiene file-path guard), `security.yml` (gitleaks + govulncheck), `commit-hygiene.yml` (rejects AI-attribution trailers on PRs) — action versions pinned to verified commit SHAs (fetched via `gh api`, not fabricated), each ≥ 14 days old per §0.3
- [x] State files: this file, `docs/DECISIONS.md`, `docs/OWNER_TODO.md`, `docs/BLOCKERS.md`
- [x] Monorepo scaffold, JS/TS side: root `package.json`/`pnpm-workspace.yaml`/`turbo.json`, `apps/web` (Next.js 16.4.3, React 19.3.1, TypeScript 7.0.2, Tailwind v4.3.3, one placeholder page) — **verified**: `pnpm install` and `next build` both succeed (via WSL2, see note below); `ci.yml` gained a `web` job (typecheck + build). `packages/{ui,config}` deliberately **not** created yet — nothing exists to extract into a shared design system/config until Phase 1 builds real console UI; adding them now would be premature scaffolding.
- [ ] Devcontainer, `deploy/compose/dev.yml` dev stack — not started (no Postgres/MinIO consumer exists yet; follows Phase 1 auth/DB work)
- [ ] `lefthook` pre-commit hooks (gofmt/goimports/golangci-lint/eslint/prettier/tsc) — not installed locally; the attribution guard above already runs via a plain git hook independent of lefthook. Full lefthook wiring is a near-term follow-up once the JS toolchain exists.
- [x] First real commits pushed to `main`; confirmed via `gh api` that `git log` on GitHub shows only fresh history, correct author (`174120481+sshreyx1@users.noreply.github.com`), and no attribution text in any commit message; `ci` and `security` workflows both green on GitHub Actions (`fdb7e56`)

## Phase 1 checklist

- [x] Postgres schema + `goose` migrations (`services/api/internal/adapters/postgres/migrations/0001_init.sql`): `workspaces`, `users`, `memberships`, `sessions`, `audit_events`, `assets`, `snapshots`, `twins`; RLS enabled on the five workspace-scoped tables; a dedicated non-superuser `cyberditto_app` role (docs/MASTER_PLAN.md §6.2) — **verified against a real dockerized Postgres 18.6**, including manually confirming RLS actually blocks a cross-workspace INSERT/SELECT as `cyberditto_app` (the owner role is RLS-exempt by default, so the app must never connect as the owner — see `docs/adr/0012-integration-test-strategy.md` and `.env.example`'s `CD_APP_DATABASE_URL`)
- [x] `sqlc` wired up (`internal/adapters/postgres/sqlc.yaml`, generated code in `gen/`) for iam/audit/assets/twins queries
- [x] `cmd/migrate` (`up`/`down`/`status`/`grant-app-login`) — the LOGIN password for `cyberditto_app` is granted out of band (env var `CD_APP_DB_PASSWORD`), never baked into a migration; dev compose does the equivalent via `deploy/compose/initdb/01-app-role.sh` on first container init
- [x] `deploy/compose/dev.yml`: Postgres 18.6-alpine (note: 18+ images need the volume mounted at `/var/lib/postgresql`, not `.../postgresql/data` — the first attempt crash-looped until this was fixed)
- [x] Domain layer: `internal/domain/iam` (Role/Capability/RBAC `Can()` policy function + full authZ-matrix unit tests — every role × every capability, plus the approver-gate invariant), `internal/domain/audit` (hash-chain `ComputeHash`/`Verify`, pure, unit-tested)
- [x] App layer: `internal/app/iam.Service` — `Setup` (first-run, refuses if any user already exists), `Login`/`Logout`/`Authenticate`, same error for wrong-password vs unknown-email (no enumeration)
- [x] Adapters: `internal/adapters/postgres` (`IAMRepo`, `AuditRepo` — the audit repo takes a `pg_advisory_xact_lock` per workspace so the hash chain can't fork under concurrent writers), `internal/adapters/argon2` (Argon2id hasher, OWASP-baseline params, unit-tested), `internal/adapters/token` (256-bit session tokens)
- [x] **Real integration tests, not fabricated**: `internal/adapters/postgres/integration_test.go` (build tag `integration`) runs Setup→Login→Authenticate→Logout, cross-workspace RLS isolation, and audit hash-chain verification against the actual dockerized Postgres — all passing. `ci.yml`'s `go` job now runs a `postgres:18.6-alpine` service container and executes these in CI too.
- [x] HTTP transport: `GET /healthz`, `GET /api/v1/auth/setup-status`, `POST /api/v1/auth/{setup,login,logout}`, `GET /api/v1/me`; session-cookie middleware (`__Host-` prefix when `CD_ENV≠dev`, httpOnly, SameSite=Lax), Origin-based CSRF check on state-changing methods, 1 MiB request body cap, `requireCapability()` as the single authZ checkpoint (not yet exercised by a real mutating route — Assets/Twins handlers will be the first). `api/openapi.yaml` updated to match. **Verified** with fast unit tests against new in-memory `internal/adapters/fake` repos (`fake.IAMRepo`/`fake.AuditRepo`, reusing the real domain hash-chain logic) — full setup→login→/me→logout flow, wrong-password/unknown-email giving the same response, double-setup rejection, session-cookie flags, and a cross-origin CSRF rejection. `cmd/api/main.go` wires the real Postgres adapters.
- [x] Rate limiting on `/auth/login` and `/auth/setup`: in-memory sliding-window limiter (`internal/transport/http/ratelimit.go`), 10 attempts/minute, shared budget across both routes keyed by caller IP (deliberately not `X-Forwarded-For` — nothing establishes a trusted proxy yet). Single-instance only; revisit before running more than one control-plane replica. Unit-tested, including the shared-budget behaviour.
- [x] `fake` LabProvider + twin lifecycle state machine + SSE progress events: `internal/domain/twin` (pure state machine mirroring the `twins` table's CHECK constraint), `internal/adapters/fake.LabProvider` (timer-driven build simulation) + `fake.TwinRepo` (in-memory — Phase 1's ask was explicitly the fake provider, not real persistence; that's Phase 2), `internal/app/twins.Service` (create/start/stop/destroy, append-only event log, in-process pub/sub for live SSE). HTTP transport: create/list/get/start/stop/destroy plus `GET .../events` (SSE, replays recorded events then streams live, deduplicated by sequence). All unit- and integration-tested, including a real SSE stream read in a test.
- [x] Console shell in `apps/web`: hand-written typed API client (`lib/api.ts`), `/setup` and `/login` pages, a `(console)` route group with a nav layout + session gate, and a `/twins` page (create, list, live SSE build log, start/stop/destroy). **Verified end to end in a real browser** against the actual Go API (fake lab provider) and a throwaway Postgres container: first-run setup → login → create twin → watch live SSE progress to Ready → start → stop → destroy → logout → unauthenticated visit to `/twins` redirects to `/login`. No CSP or CORS console errors during any of it.
- [x] **CORS** (not originally itemised here, but required for the above to work at all): explicit allow-list, credentialed, no wildcard (`internal/transport/http/cors.go`) — there was no CORS support before this, which would have silently broken every browser call from the web app's origin to the API's.
- [x] The first HTTP-level authZ-matrix test (every **twins** route × every role), driven through the real middleware chain now that a real capability-gated route exists to exercise it against (`internal/transport/http/twin_handlers_test.go`). The route × role matrix grows as more capability-gated routes (Assets, membership management, emulation/remediation) land.
- [ ] TOTP, WebAuthn passkeys — deliberately deferred within Phase 1: password + Argon2id + sessions + RBAC + audit is the security-critical core (directly fixes the v1 defects in MASTER_PLAN §2.3 #1-2) and is built and tested first; 2FA layers on top without changing what's already verified. Tracked here, not forgotten.
- [x] Assets/Snapshots upload + schema validation — done in Phase 2 (see below). Signature *verification* waits on collector output signing; uploads get an integrity check (declared SHA-256) instead.

Phase 1 is otherwise complete: the full journey (login → create a fake twin → watch its build → start/stop/destroy it) works end to end in a real browser against the real API, matching the phase's acceptance criterion. Assets/Snapshots upload and 2FA are deliberately deferred past Phase 1, not blocking it — see the two items above.

## Phase 2 checklist

- [x] Go host collector (`services/collector`, its own module — a separate deployable binary, same pattern as `services/api`): `--consent`/`--dry-run` gating (collection never happens without explicit consent; `--dry-run` shows the full manifest and touches nothing), a `Collector` interface with one implementation per category so a category's failure is isolated and reported as `error` (never a default value — the exact class of defect v1 shipped, MASTER_PLAN §2.3 #3), canonical JSON output with a SHA-256 digest, and a local pseudonymisation map (`internal/pseudonymise`) that never leaves the machine.
  - **20 categories implemented:** `os.version`, `services`, `firewall.profiles`, `defender.status`; registry policy categories `security.uac`, `security.lsa`, `remote.rdp`, `logging.powershell`, `boot.secure_boot`, `network.smb`, `remote.winrm`, `security.autorun` (one generic collector, explicit key/value allow-lists; a missing policy key is reported as `present: false` — not configured — distinct from an unreadable key, which makes the category unknown; value names matched case-insensitively); PowerShell categories `accounts.local_users` (names/flags/RID only), `accounts.local_admins` (counts only, no names), `updates.hotfixes`, `security.device_guard`, `security.bitlocker`, `security.tpm`, `network.listening_ports`, `software.installed`. Every PowerShell script runs with `$ErrorActionPreference='Stop'` and an unknown category records PowerShell's actual reason.
  - **Still not collected:** audit policy (`auditpol`), scheduled tasks, optional features, SChannel/TLS settings, shares, AppLocker/WDAC policy presence, firewall *rules* (profile state only), NIC/DNS config.
  - **Not yet built:** code signing of the output, fuzz tests for the parsers, a published `snapshot.schema.json` (the OpenAPI `CollectorDocument` schema and the Go structs are the definitions today), and an `--upload URL` flag (upload today is via the console or `curl` with the session cookie + `X-Snapshot-SHA256`). *Update 2026-12-08: `--upload` and the full-configuration categories are built; see "Session 2026-12-08 (evening)".*
  - `--pseudonymise` replaces the hostname and the names of accounts someone created (RID ≥ 1000) with stable `HOST-`/`USER-` placeholders; built-in account names stay readable. The reverse map is a separate 0600 local file, gitignored.
  - **Verified for real**: run against this Windows host (via WSL2 interop calling `reg.exe`/`powershell.exe`); 18 of 20 categories read, BitLocker and TPM correctly reported unknown with "Access denied" (they need an elevated collector).
  - CI: `services/collector` has its own build/vet/test/govulncheck steps.
- [x] **Assets and snapshot upload** (`POST /api/v1/assets/{id}/snapshots`): the collector's file as-is, 5 MiB cap (1 MiB elsewhere), strict schema-v1 validation, immutable gapless versions per asset (advisory lock), SHA-256 of the exact bytes stored, optional `X-Snapshot-SHA256` integrity check (verified: the stored digest equals the one the collector prints; a wrong digest is rejected with 422). Console pages to register assets, upload, and see versions.
- [x] **Twins persist in Postgres** (`twins` + new `twin_events`, migration 0002, RLS) and require a real snapshot in the caller's workspace (422 otherwise). SSE honours `Last-Event-ID`.
- [x] authZ matrix covers every gated route × every role × approver on/off, plus a no-session → 401 sweep.
- [x] Real `LabProvider`, mTLS lab gateway, twin agent: built on QEMU/KVM instead of Hyper-V (Windows 11 Home has no Hyper-V; `docs/adr/0017-qemu-kvm-lab-provider.md`), branch `phase-2/qemu-lab`. Verified on real hardware 2026-12-08, see "Real lab verification".
- [ ] `ApplyConfig` from snapshot + re-collect + Fidelity Score — depends on the above.
- [ ] Twin detail UI (fidelity ring, config diff, resource metrics) — depends on the above.

## Phase 3 checklist

- [x] `ComplianceEngine` `native`: 28 controls (`internal/domain/compliance`), own IDs/wording (ADR 0008), each with rationale, remediation, ATT&CK techniques, and the snapshot categories it reads. Verdicts pass/fail/unknown/not_applicable, each with the observed values. Unset policies judged against Windows' documented defaults (including build-dependent ones) and labelled `explicit: false`. A test asserts no control returns pass/fail when its data wasn't collected.
- [x] Posture score per MASTER_PLAN §4.4 over pass/fail only; null when nothing is measurable. `engine` + `engine_version` stored with every result (scores reproducible against a pinned control set).
- [x] Assessments against a snapshot or a built twin, persisted immutably with findings (migration 0003, RLS, insert-only grants); `assessments:run` / `assessments:view` capabilities; `GET /api/v1/controls` lists the catalog and weights.
- [x] Console: assessments list, detail with fails-first findings, status filter, per-finding evidence/fix/ATT&CK; "Assess" on snapshots and built twins.
- [x] **Verified end to end** on this machine's real, pseudonymised snapshot through the real API and console: 84.71/100, 20 pass / 5 fail / 2 unknown (BitLocker, TPM — collector not elevated) / 1 not applicable (Credential Guard on Home). Twin assessment gives the same result (fake provider replicates configuration exactly).
- [ ] `wazuh-sca` adapter (needs the Wazuh stack; `docs/OWNER_TODO.md` item 7 defaults to `native`-only lite mode for the MVP).
- [x] Assessment history per asset (`GET /api/v1/assets/{id}/assessments`) and a diff between two assessments (`GET /api/v1/assessments/{id}/diff?against=`; refused with 409 if the engine versions differ, since the scores wouldn't be comparable). Console: history on the asset page, compare view.
- [ ] Policy/benchmark selection by OS build (all controls currently apply to every Windows build, with build-dependent defaults handled inside individual controls).
- [ ] Acceptance spot-check of 10 controls against an independent check on a real twin — needs a real twin (owner-blocked, above); done here against the host snapshot instead, by reading the evidence of each failing control.

## Phase 4 checklist

- [x] **Pinned Atomic Red Team catalog** (`internal/adapters/atomic`): `cmd/catalog-import` fetches the YAML at one commit (`a0e3f9bc…`), keeps only Windows tests with a PowerShell or cmd executor, no dependencies and no `PathToAtomicsFolder` references, and writes `catalog.json` with a SHA-256 per source file. 549 tests across 127 techniques in 13 scenarios, curated in `curation.json`: 26 hand-picked (credential access, UAC bypass, persistence, defense evasion, discovery) plus a broad sweep imported by rule (Windows, no prerequisites, nothing that reaches the network or another host, passes the denylist). Command-and-control, exfiltration, impact and remote lateral-movement tests are left out on purpose: the twin has nowhere to reach and should not be degraded. A run may join several scenarios (up to 25 tests), and the database allows one running run per twin (migration 0013). At startup `atomic.Load()` checks the file hash and commit against constants compiled into the binary and re-checks every test against the denylist; an unverified catalog refuses every run. Licence in `THIRD_PARTY_NOTICES.md`; `catalog.json` is `-text` in `.gitattributes` so line endings can't change its hash.
- [x] **Destructive denylist in code** (`domain/emulation/denylist.go`, ADR 0006): techniques (ransomware-style encryption, disk wipe, inhibit recovery, shutdown, account removal, …) plus command patterns (`vssadmin delete`, `bcdedit`, `cipher /w`, formatting, deleting whole drive roots or the Windows directory). Narrowed after it wrongly flagged a cleanup deleting one marker file under `C:\Windows\Temp`.
- [x] **Preflight policy engine** (`domain/emulation/preflight.go`) enforcing §6.4: twin ready, lab isolated, catalog verified, tests catalog-only and not destructive, run limits (≤ 25 tests, ≤ 30 min per run, ≤ 2 min per test), and the operator's authorised-use acknowledgement. Every check is recorded on the run; a refused run is stored as `preflight_failed` with the reasons (422). `invariants_test.go` has a failing test per invariant.
- [x] **Emulation runs** (migration 0004: `emulation_runs` with a NOT NULL twin FK — a run can't target anything but a twin — and `run_executions`, RLS, risk tier CHECK limited to benign/intrusive). `emulation:run` stays approver-gated. Abort reverts the twin and marks remaining tests skipped; the API waits for the run to settle so the response reflects the final state.
- [x] **No simulated outcomes** (ADR 0014): with only the `fake` provider, every test is recorded `not_executed` with that reason. Nothing derived from configuration is presented as an execution result.
- [x] Console: catalog with scenarios and risk tiers, run launcher with the acknowledgement, live run page with abort; a persistent "authorised testing only" banner on every console page.
- [ ] Real execution on a Hyper-V twin, Sysmon/Wazuh telemetry for detected/logged outcomes, Caldera — need the real lab (owner-blocked).
- [ ] ATT&CK technique metadata import (names/tactics for a heatmap) — the Navigator layer export covers the heatmap for now.

## Phase 5 checklist

- [x] **Prioritised gaps** (`domain/correlation`, `GET /api/v1/assessments/{id}/gaps`): each failed control joined with its techniques and the evidence from runs on twins built from the same snapshot. Priority = severity × evidence (1.0 if a technique was observed to succeed, else 0.3) × prevalence × exposure; prevalence and exposure are 1.0 and say so in their explanations until multi-asset data and asset criticality exist. Every factor carries an explanation.
- [x] **Remediation bundles** (`domain/remediation`, `GET .../remediation` and `.../remediation.ps1`): 18 templates (registry settings plus scripted firewall/Defender/account fixes). The script dry-runs by default; `-Apply` needs elevation, writes a rollback file of current values first, applies, and verifies each change; `-Rollback <file>` restores. Each template's "compliant" set is tested against the matching control's verdict for every probed value (this caught a bundle that would have lowered `RunAsPPL=2` to 1). A PowerShell parse test runs in CI. Exports are audit-logged. A dry run on this host changed nothing and wrote no rollback file.
- [x] **Reports** (`domain/report`, `GET .../report?format=json|sarif|navigator`): JSON (assessment, findings, gaps, score formula), SARIF 2.1.0 (one rule per control; failed controls as results at error/warning/note by severity, unknowns at `none` so a reader can see what wasn't checked), ATT&CK Navigator layer (techniques scored by their highest gap priority). Exports are audit-logged; the API exposes `Content-Disposition` to the console via CORS.
- [x] Re-test loop ("Prove the fixes", 2026-12-08): a run with `verify_fixes` attacks the twin, applies the reviewed fix settings to it, re-assesses, re-runs the same techniques and stores a before/after verification (score, control statuses, per-test outcome, fixes Windows refused). Covered by unit, handler and Postgres integration tests. Verified on the real lab on 2026-12-09 after the VBS fix (see "Real lab, this machine's real snapshot" below). See "Session 2026-12-08 (evening)" below.
- [ ] PDF report.

## Phase 6 checklist (local-only Copilot, ADR 0015)

- [x] **Self-trained intent router** (`domain/copilot/intent`): pure-Go logistic regression over hashed features, 14 intents, 585 hand-written training / 156 disjoint test examples; held-out accuracy 0.942; `cmd/train-intent` retrains byte-for-byte; embedded `model.json` pinned by SHA-256; safety rules run before the model; low confidence falls back to clarify.
- [x] **Local LLM port** (`ports.LLM`, `adapters/ollama`): `/api/chat` NDJSON streaming, `think:false`, loopback/compose-only URLs (checked at config and dial time) unless `CD_AI_ALLOW_REMOTE_LLM=true`; template narrator fallback.
- [x] **Grounded orchestration** (`app/copilot`): deterministic tools per intent, evidence `E1..En`, pseudonymised prompts with nonce-delimited untrusted evidence, citation post-validation, refusals, tool-call cap, timeout, per-user rate limit, per-workspace daily token budget. `propose_run` only creates a pending approval; approve needs `emulation:run` + acknowledgement and still goes through preflight. Evals: grounding, injection in evidence and in the message, unsafe refusals, schema validity, no hostname/user/secret leakage.
- [x] **Persistence**: migration 0005 (threads, messages, approvals with RLS; `api_tokens` hashed, read scope only), `copilot:use` and `tokens:manage` capabilities.
- [x] **HTTP**: `/api/v1/copilot/*` (SSE turns), `/api/v1/tokens`; 404 while `CD_AI_ENABLED=false`; authz matrix covers every new route and runs again with a read-scoped bearer token.
- [x] **MCP server** (`cmd/mcp`, `transport/mcp`): hand-written stdio JSON-RPC (initialize, ping, tools/list, tools/call), 12 read-only tools via the API with a read token. Docs: `docs/copilot.md`.
- [x] **Console**: `/copilot` page and a page-aware drawer (streaming, intent/confidence, tool trace, citation chips, approval cards); hidden when disabled.
- [x] **Compose**: opt-in `ollama` service (`ai` profile, `ollama/ollama:0.40.21`, loopback-bound).
- [ ] Answer quality with a real local model (no model was pulled or run while building this).

## Phase 6 verification (2026-12-08)

`go vet` and `go test ./... -count=1` clean (no `-race`: gcc isn't installed on this host). Postgres integration suites (including the new Copilot/API-token repos and migration 0005 down/up) pass against a throwaway container, removed afterwards. Real API binary against that database with the Copilot enabled and no model reachable: status reported the template narrator; a turn streamed intent/tool/evidence/token/done over SSE and was stored; a read token minted via the API worked through the MCP binary (initialize, `list_twins`, `search_catalog`) and got 403 on Copilot and run routes. Web: `tsc` clean and `next build` compiled every route, but the Next.js 16.4.3 CLI then exits non-zero (and refuses `next dev`) on a known-vulnerability gate, so the console UI was not exercised in a browser; the pinned `next` version needs a security upgrade.

## Phase 4–5 verification (2026-11-23)

Fresh Postgres (migrations 0001–0004), real API, real console. Emulation: an unacknowledged run refused at preflight with the reason shown; a completed run with every test `not_executed`; an abort mid-run (status aborted, remaining tests skipped, twin reverted). Gaps and remediation views render for an assessment of the synthetic weak fixture. Reports: all three formats downloaded through the console buttons with server-side filenames; the SARIF output validated against the official SARIF 2.1.0 JSON schema with zero errors (28 rules, 28 results); six `report.export` audit rows written, none for a rejected `format=pdf` (400). All Postgres integration suites pass, including runs. Test data lived in a throwaway container, removed afterwards.

## Important environment note (read before running Go tests on this Windows host)

Running a freshly-built Go test binary directly on this Windows machine is blocked by a host **Application Control policy** ("An Application Control policy has blocked this file") — this is outside the project directory and not something this automation can or should change (MASTER_PLAN §0.5.3.2). **Workaround that works and was used to verify Phase 0:** run Go inside the existing WSL2 **Ubuntu** distro (already present on this machine), where `go build`/`go test` execute normally. Go 1.26.3 was installed there under `~/sdk/go` (user-space, no `sudo`, consistent with §0.5.3.2's allowance for installing dev dependencies inside a WSL2 sandbox). Example:
```
wsl -e bash -lc 'export PATH=$HOME/sdk/go/bin:$PATH && cd /mnt/c/Users/shreya/Documents/GitHub/CyberDitto/services/api && go build ./... && go test ./... -race -count=1'
```
GitHub Actions (Linux runners) are unaffected by this and are the authoritative CI signal either way. The same applies to Node/pnpm: Corepack couldn't write into the native `C:\Program Files\nodejs\`, so Node v24.14.0 + pnpm 12.15.0 are installed user-space inside the same WSL2 Ubuntu distro — `docs/adr/0009-monorepo-layout.md` has the detail.

**First CI run caught a real issue**: `security.yml`'s `govulncheck` job failed on the first push because `go.mod`/`go.work` were pinned to `go1.26.3` (the version installed on this host), which has 14 stdlib vulnerabilities already fixed in `go1.26.10` (released 2026-10-19). Re-pinned to `go1.26.10` everywhere (go.mod, go.work, both CI workflows), re-verified `build`/`vet`/`test`/`govulncheck` clean via a `go1.26.10` toolchain installed in WSL2, and recorded the reasoning in `docs/adr/0002-backend-stack.md`.

**Phase 1 environment notes:**
- The WSL2 service itself hung once mid-session (`wsl -e ...` returned `Error code: Wsl/Service/0x8007274c` even for `echo hello`). Fixed with `wsl --shutdown` (a plain service restart, not a host config change) followed by a normal `wsl -e` call; no data was lost. If this recurs, that's the fix.
- `go run`/`go test` binaries are blocked by the same Application Control policy from `localhost` **and** from a bare `go run` too (confirmed while testing `cmd/migrate`), not just `go test` binaries as first thought.
- WSL2's own network namespace cannot reach `localhost:<port>` for ports Docker Desktop publishes to Windows (confirmed: `docker ps` works from WSL2 via the shared daemon socket, but a raw TCP connect to `localhost:5432` from WSL2 hangs). **The reliable way to run Go code against the dev Postgres, from this host, is a throwaway container on the compose network**, e.g.:
  ```
  docker run --rm --network cyberditto-dev_default -v "$(pwd):/work" -w /work/services/api \
    -e CD_DATABASE_URL="postgres://cyberditto:dev_only_password_change_me@postgres:5432/cyberditto?sslmode=disable" \
    golang:1.26.10 go run ./cmd/migrate up
  ```
  (On Windows Git Bash, prefix with `MSYS_NO_PATHCONV=1` or the container paths in `-v`/`-w` get mangled.) This is purely a local-dev-loop convenience issue; GitHub Actions runners have none of this duality (see `docs/adr/0012-integration-test-strategy.md`).
- `deploy/compose/dev.yml`'s Postgres container crash-looped on first boot: Postgres 18+ images require the data volume mounted at `/var/lib/postgresql`, not the older `/var/lib/postgresql/data`. Fixed; see the comment in that file.

## Owner-directed changes (2026-11-10, after initial Phase 0 push)

- **License changed to All Rights Reserved** (was MIT). Repo stays public; code is explicitly not open source. Updated: `LICENSE`, `README.md`, `CONTRIBUTING.md` (no longer invites external PRs), `SECURITY.md` wording, `docs/adr/0001-license-and-repo-identity.md` (amended), `docs/DECISIONS.md`. Mentions of "open source"/Scorecard badges/contribution flow elsewhere in `docs/MASTER_PLAN.md` (§8.6, §13) are superseded by this ADR — treat the ADR as authoritative over those passages.
- **Caldera brought into main v2.0 scope** (was deferred to stretch). Now an in-scope Phase 4 deliverable alongside Atomic Red Team — see `docs/adr/0011-caldera-in-scope.md`. No code impact yet (Phase 4 is still several phases away); recorded now so the Phase 4 plan is built around it from the start rather than retrofitted.
- **`.claude/` removed** at the owner's request. Note for future sessions: this previously carried the `attribution: {commit: "", pr: "", sessionUrl: false}` config and a `permissions.deny` list (blocking force-push, remote changes, `gh repo delete`, etc.) — the no-attribution rule is still enforced independently by `.githooks/commit-msg` + `commit-hygiene.yml` + the owner's standing chat instruction, but the `permissions.deny` guardrails no longer exist as repo-committed config. Nothing else currently depends on `.claude/` existing.

## Owner-directed changes (2026-11-21)

- **`CODE_OF_CONDUCT.md` and `CONTRIBUTING.md` removed.** This is a solo portfolio project, not one accepting outside contributions, and the all-rights-reserved license already makes that explicit — a contributor workflow and conduct policy for a project that doesn't take PRs was dead weight. `README.md` rewritten to lead with product/architecture/security content instead of repo-hygiene boilerplate (diagrams reused from `docs/MASTER_PLAN.md §5`; no screenshots yet since there's no real UI to show honestly — the README's own Status section says so directly).

## Phase 1 verification (2026-11-23)

Full manual E2E pass in a real browser, against the real Go API (not a mock), with a throwaway Postgres container (migrated, then discarded — the persistent dev volume's leftover test-fixture data was left untouched rather than truncated): first-run setup → login → create a twin → watch the fake provider's build (imaging → provisioning → applying → verifying → ready) stream live over SSE → start → stop → destroy → logout → confirmed an unauthenticated visit to `/twins` redirects to `/login`. Zero CSP or CORS errors in the browser console throughout. `go build/vet/test -race` and `pnpm typecheck/build` both clean on everything touched this session.

## Phase 2–3 verification (2026-11-23)

Fresh Postgres (migrations 0001–0003), real API, real console: owner setup and login; asset created; this machine's real pseudonymised collector snapshot uploaded through the API with the collector's printed digest (stored digest matched; a tampered digest was rejected 422); snapshot assessed in the console (84.71/100, evidence rendered per finding); twin built from the snapshot and assessed from the Twins page (same result, twin id recorded). No browser console errors; nothing in localStorage/sessionStorage; the session cookie isn't readable from JavaScript. All Postgres integration suites (IAM, audit chain, assets/snapshots incl. concurrent versioning, twins/events, assessments) pass against a real database with RLS. The real snapshot and its pseudonymisation map were deleted from scratch space afterwards; no real scan data is in the repo.

## Phase 6.5 console UI (2026-12-07, branch `phase-6.5/console-ui`)

Visual language recorded in `docs/adr/0016-console-visual-language.md`.

- [x] `packages/ui` (`@cyberditto/ui`): dark and light OKLCH tokens plus Radix-based components. Includes buttons, form controls, pills, panels, tables, tabs, dialog/sheet, menus, tooltip, toast, skeleton, empty/error states, gauge, sparkline, factor/stacked bars and code block.
- [x] `packages/eslint-config`: flat config (`next` + `typescript-eslint`, `any` banned). `lint` now runs for `apps/web` and `packages/ui`.
- [x] Console shell: collapsible sidebar, workspace menu, breadcrumbs, ⌘K palette (navigation plus entity search), theme toggle, `?` shortcut help and `g` go-keys. The persistent "Authorised testing only" notice is kept (§6.4). Copilot slots are left free in the top bar and the right-side region.
- [x] New pages:
  - Overview dashboard (real API data only)
  - ATT&CK heatmap: best outcome per technique including not executed, technique drawer, Navigator layer download
- [x] Restyled pages, same API calls and routes:
  - findings table with filter, sort, group and an evidence drawer
  - gap factor bars
  - twin builder
  - terminal-style run console with an always-visible kill switch
  - split-layout sign-in and setup
- [x] Playwright and axe smoke tests (`pnpm --filter web test:e2e`) against a mocked API with synthetic fixtures. They cover every page in both themes plus empty, error and interaction flows, and fail on any serious or critical WCAG A/AA violation. Screenshots: `docs/screenshots/`.
- [ ] Not done:
  - Storybook/Ladle
  - virtualised tables
  - topology view
  - config diff view
  - separate Gaps/Reports/Settings pages
  - ~~running the e2e suite in CI~~ (done in Phase 7: `ci.yml` web job)

## Phase 7 website, docs and demo (2026-12-08, branch `phase-7/website`)

Design and trade-offs in `docs/adr/0018-website-and-demo.md`. Branched from `phase-6/copilot-local` (5bee5e2), which carries the console design system, the real lab and the Copilot.

- [x] Marketing pages in `apps/web/app/(marketing)`: `/` (hero, text-only "built on" strip, loop stepper, bento, before/after slider, Copilot replay with approval card, safety invariants, architecture diagram, public code and CI block), `/product`, `/how-it-works`, `/security`, `/changelog` (from `git log`), `/about`, `/blog` with three posts. Product imagery is console components rendering the synthetic fixtures. `/` is now the landing page; the old setup/login gate moved into `/login`.
- [x] `/demo`: the real console on MSW in the browser, per-tab, with a "Demo data" badge, a seven-step tour, reset and exit. Runs are recorded not executed; uploads, new assessments and downloads are refused with a reason.
- [x] Docs at `/docs` (plain MDX, not Fumadocs; see ADR 0018): quickstart, concepts, safety model, lab guide, Copilot and MCP, outcome classification, FAQ, acceptable use. Static in-browser search. No hosted docs chatbot.
- [x] Per-page metadata, generated OG images, `sitemap.xml`, `robots.txt`. No analytics (`docs/OWNER_TODO.md` item 10).
- Verified on this Windows host, from `apps/web`, with `npx -y pnpm@12.15.0`:
  - `run typecheck`, `run lint`, `run build`: clean (44 static pages, including OG images).
  - `run test:e2e`: 71 passed. That is the existing console suite plus `e2e/site.smoke.spec.ts`: every marketing and docs page in both themes renders its h1 with no serious or critical axe WCAG A/AA violation; `/demo` in both themes lands on the console with the badge, tour and authorised-use notice, passes axe, and makes no request to `http://localhost:8080`; the tour walks all seven steps; reset and exit work; docs search navigates; sitemap, robots and the OG image respond.
  - `run screenshots`: 32 passed; new `docs/screenshots/site-*.png` and `demo-*.png`, reviewed by eye in both themes.
  - Lighthouse 12.6.1 on `/` against `next start` with Playwright's Chromium: desktop preset 100/100/100/100; default mobile preset performance 92, accessibility 100, best practices 100, SEO 100. The mobile LCP element is the hero heading (render delay under simulated throttling), so the §10 target of ≥ 95 is not met on mobile yet. Only `/` was measured.
- [ ] Not done:
  - mobile Lighthouse performance ≥ 95 on `/`, and Lighthouse on the other pages
  - ~~running the e2e suite in CI~~ (done: `ci.yml` web job runs typecheck, lint, build and the Playwright suite)
  - deployment, domain and analytics (owner items 9–10)
  - the demo was checked in Chromium only

## Real lab verification (2026-12-08)

On this Windows 11 Home host, with the lab in Docker Desktop's WSL2 VM (`docs/lab.md`):

- `task doctor` passes: KVM, Docker, ports (the local model moved to 21434 because Windows reserves 11429–11928), configuration.
- Golden image: unattended Windows 11 Enterprise LTSC Evaluation install, 115 min, 10.8 GiB, Secure Boot and a software TPM. The evaluation ISO in use is past its licence date; the desktop shows "Windows License is expired". The VM clock was not changed to hide that (`docs/OWNER_TODO.md` item 6).
- The API on `CD_LAB_PROVIDER=qemu` with a fresh Postgres. This host's pseudonymised snapshot was uploaded, and a twin was built in 5.5 min. It went through requested, imaging, provisioning, applying, verifying and ready.
- Fidelity 97.06 %: 33 of 34 compared settings match. The one mismatch is the OS build (26100 in the twin, 26300 here). Nine known gaps are listed in the report.
- Discovery run, six Atomic Red Team tests:
  - All seven preflight checks passed, including isolation: `restrict=on` user networking, the only forward is the agent socket, and an in-twin egress probe found all 7 targets unreachable.
  - Each test really ran in `DITTO-TWIN`. Its output is stored as evidence (`net user`, `systeminfo`, `ipconfig /all`, the firewall rules, `tasklist`).
  - All six were classified `missed`. That is correct for a stock configuration with no process-creation auditing or script-block logging.
  - The twin was reverted after the run.
- Copilot against that real data with the local model:
  - The intent router, tools and citations work, and the unsafe request was refused.
  - Testing found four problems, all fixed (ADR 0015 amendment):
    - The `qwen3:4b` tag is now a thinking-only build that ignores `think:false`.
    - Answers did not fit the 90 s timeout at about 6 tokens a second on CPU.
    - Uncited answers were stored.
    - The template printed "missed: missed:" and a wrong fake-provider note.
  - After the fixes, answers are grounded and cited: 28 s for a short one, 145 s cold for a long one.

## Phase 8 hardening and launch (2026-12-08, branch `phase-8/launch`)

- [x] Self pen-test against an OWASP ASVS 4.0.3 L2 subset, plus LLM and lab questions: `docs/security-assessment.md`.
  - No high-severity findings.
  - Fixed: five medium findings (headers and HSTS, atomic setup, session idle and absolute timeouts, rate limiting behind a proxy, security-event logging) and five low ones.
  - Accepted risks are recorded: no MFA yet, snapshots unencrypted at rest, plain HTTP to labd on a private link.
  - Migration 0007 adds the session idle clock.
- [x] Signed releases: `.github/workflows/release.yml` (tag `v*.*.*`).
  - Images for api, web and lab go to GHCR with BuildKit SBOM and provenance, cosign keyless signatures, SPDX SBOM attestations and GitHub build-provenance attestations.
  - The collector and MCP binaries come with a signed `SHA256SUMS`.
  - Verification commands are in `docs/releases.md`.
  - All action pins were resolved to commit SHAs from the GitHub API.
  - **Not run yet**: it needs a pushed tag (owner item 11).
- [x] Self-host guide (`docs/self-host.md`), backed by:
  - `deploy/compose/selfhost.yml`: Postgres, a one-shot migrate, the API, web and Caddy, with `lab` and `ai` profiles
  - `deploy/docker/{api,web}.Dockerfile`: non-root
  - `deploy/caddy/Caddyfile`: TLS and headers, with a single origin
- [x] Verified on this host: both images build (api 132 MB, web 289 MB), and the stack starts from empty volumes and turns healthy. Checked through Caddy over HTTPS:
  - setup works once (second attempt 409)
  - sign-in with a normalised email sets the `__Host-` cookie
  - an asset can be created
  - CSRF is refused (415 for text/plain, 403 cross-origin)
  - a spoofed `X-Forwarded-For` is ignored
  - CSP, HSTS and frame headers are present on the console and the API
- [x] Backup and restore runbook (`docs/backup-restore.md`): `pg_dump` and `pg_restore` were run on the self-hosted stack. Data written after the dump was gone after the restore, and RLS and sign-in still worked.
- [x] Upgrade guide (`docs/upgrade.md`).
- [x] `.env.example`: removed the settings nothing read (passkey, envelope-key and blob settings suggested protections that don't exist). Added `CD_TRUSTED_PROXIES` and the web build variables.
- [ ] Not done:
  - demo video and README GIFs
  - Scorecard
  - branch protection (owner item 4)
  - tag `v2.0.0`: after the PRs are merged, owner item 11

## Session 2026-12-08 (evening): full host replication, proving fixes, guided console

Owner asked for: a full host scan replicated in the twin (not just the 34 checked settings), automation instead of hand-run commands, a re-test that proves the fixes before the user runs them, and a cleaner, plainer console. Commits on `main` from `4b76d60` (collector) to `160fff4`: features first, then the lab fixes found on the real lab.

- [x] **Full configuration scan.** The collector reads the whole security configuration: the policy registry tree, every service's start mode, firewall profiles and rules, Defender preferences, security and audit policy, local users and groups, Windows features, exploit mitigations and AppLocker. `--upload URL --asset ID --token T` sends it straight to the API.
- [x] **Full replication.** The twin builds an apply plan from everything collected, phase by phase in batches of 400, and the Fidelity Score compares every collected value (a "By area" breakdown in the console). Settings the lab must own (the PowerShell execution policy that runs the agent) are reported as lab-reserved gaps, not hidden.
- [x] **Proving the fixes** (re-test loop, above).
- [x] **Automation.** "Scan this PC" in the console scans the API's own host with consent (UAC prompt, `CD_LOCAL_SCAN`). "Scan from that machine" mints a one-day upload-only token and shows a three-line PowerShell command. Home is a five-step guide: scan, build a twin, see what's weak, attack and prove the fixes, fix the real machine.
- [x] **Plain language.** Every control has a "problem" and "risk" sentence (tested: one per catalogue control), shown on gaps and findings.
- [x] **Twin names** (`host · twin N`, renameable; migration 0010).
- [x] **Ditto** (the Copilot, renamed): the draft answer shows at once, status streams while the model polishes it, the model stays loaded, answers render markdown, questions are grouped by category.
- [x] **Visual identity:** new fonts and a lime-on-ink palette (ADR 0016 revision). The authorised-testing notice stays visible as a compact top-bar note plus a callout in the attack flow (§6.4 invariant 10).
- [x] **Lab fixes found on the real lab** (nothing unsafe ran in any of these: builds waited or failed, runs were refused at preflight):
  - the agent's protection step changed its own scheduled task and killed itself before saying hello; it now never touches the task;
  - AppLocker allow rules merged into a twin with no AppLocker policy switched enforcement on and blocked the agent's launcher after a reboot; they are now added only where AppLocker is already enforced;
  - a twin booted right after sealing looked "connected" from the previous boot's poll; labd forgets the last poll on every boot;
  - one slow collector category could hold up the whole collect and the agent behind it; each category now has 2 minutes, and the agent stops any job 20 minutes after it was issued;
  - labd silently cut job waits over 15 minutes to 5; it now clamps to the agent's own 20-minute limit;
  - an in-guest restart crashed the VM with a KVM internal error (nested virtualisation). A build-time reboot was tried and dropped;
  - the slow collect after a twin boot was the copied virtualization-based security setting (`EnableVirtualizationBasedSecurity=1`) starting Windows' hypervisor inside the nested lab VM. VBS settings are now a lab-reserved gap and a lab protection.
- **Real lab, this machine's real snapshot** (pseudonymised; the snapshot stayed in scratch space and is not in the repo), final run on the committed code, 2026-12-09:
  - snapshot assessed at 74.51/100;
  - twin built in 12.5 minutes, **fidelity 92.8%: 876 of 944 compared settings match** (registry policy tree 227/294, services 221/224, firewall rules 375/375, Defender preferences 12/12, users 6/6, groups 4/4, mitigations 7/7, features 9/11; security policy, audit policy and AppLocker came back unknown because the twin's collect isn't elevated for them); 106 settings applied, 5 refused by Windows;
  - "credential-access" run with "Prove the fixes": preflight passed (isolation probe included), 5 tests ran and were classified (1 logged, 2 missed, 1 stopped at its time limit, 1 skipped while the agent was busy), twin reverted. The verification failed: the before-snapshot collect overran 20 minutes after the twin's boot.
  - rerun after the VBS fix: twin built in 9 minutes (fidelity 92.84%, 856 of 922; the VBS values are no longer compared), 92 settings applied, 5 refused by Windows. "credential-access" with "Prove the fixes" completed in 10 minutes: **verification completed, score 50.83 to 76.67, 11 of 19 failed controls pass after 11 fixes, none refused**; the 8 still failing have manual fixes only (VBS, BitLocker, updates, SMB1 feature, Defender, accounts). Test outcomes were unchanged before and after: none of the 11 fixes targets those techniques.
- Tests: Go unit (api, lab, collector) and vet; Postgres integration with RLS (migrations 0001 to 0010); web typecheck, lint, build; Playwright e2e and axe 71/71.

## Session 2026-12-09: scale-out architecture, deployment, security pass 2

- **Durable jobs (ADR 0019).** Twin builds and attack runs go through a Postgres `jobs` queue (migration 0011) with renewable leases, `SKIP LOCKED` claims and an owner token per worker. One binary, `CD_ROLE` = all | api | worker.
  - Recovery never re-runs an attack. A recovered run reverts its twin and is aborted; a half-built twin is marked failed.
  - The kill switch works from any replica, through the queue.
  - Twin event streams poll the database, so they work across replicas.
  - Graceful SIGTERM shutdown; `/readyz` checks the database.
  - The lease is renewed until the handler returns, so a slow revert after cancel is never mistaken for a dead worker. A test covers this.
  - Tests: worker unit tests (`app/jobs`), service tests for queued runs, cross-replica abort and recovery, and a Postgres integration test of leases, recovery and RLS.
- **Security pass 2:** F13 to F28 in `docs/security-assessment.md`.
  - Setup code, bounded Argon2, lockout-proof sign-in throttling shared in Postgres (migration 0012).
  - `CD_ENV` defaults to prod. The API refuses a DB role that bypasses RLS.
  - labd TLS/mTLS and a pinned job key. QEMU seccomp sandbox. All capabilities dropped and read-only root filesystems in compose.
  - Images pinned by digest. Dependabot. `pnpm audit` in CI. CI blocks committed snapshots, `.env` files and keys.
- **Deployment:** `docs/deploy.md`, `deploy/k8s` (Kustomize base, minikube and production overlays, lab component), `render.yaml`, `apps/web/vercel.json`.
- **README media:** `docs/images/architecture.svg` and `flow.gif`, generated by `scripts/readme-media/*.mjs` (sharp from the workspace, no new dependency).
- **Verified:**
  - All Go tests (api, lab, collector) and the Postgres integration tests pass. Web typecheck, lint and Docker build pass.
  - The hardened self-host stack was brought up under a test project. Setup without the code or with a wrong code returns 403; the right code returns 201, then 409. Sign-in sets the `__Host-` cookie. Headers are present. `/readyz` is internal only.
  - That run found Docker giving Caddy's fixed address to another container; fixed with an `ip_range`.
  - On the real lab, `elevateprivileges=deny` stopped the twin agent from ever connecting (QEMU's guestfwd child calls `setsid`). That option is dropped; the rest of the sandbox stays.
  - **Real lab, full flow on the new architecture** (hardened lab container, QEMU sandbox, job queue):
    - The twin build and the attack run were each claimed by the worker and finished first try.
    - The twin was ready in 10.5 min at 92.84% fidelity.
    - The run completed 10 tests. Fix verification applied 11 fixes with 0 failures and the score went from 50.83 to 76.67.
  - **Known classifier issue found by this run:** T1112 (WDigest `reg add`) was scored "blocked" before the fixes. The Defender alert in its window was `HackTool:PowerShell/Lsassdump.A` from the preceding T1003 test, landing late. The command succeeded both times, so the "regressed" verdict is false. The classifier should only credit a Defender event that matches the test.
  - Not verified: minikube itself (not installed; owner item 14) and Render/Vercel (need accounts; owner item 15).

## Session 2026-12-09 (afternoon): Kubernetes for real, free hosting

- **minikube installed (owner's go-ahead) and CyberDitto run on it** with the real lab and Ollama outside the cluster: `scripts/k8s-local.sh`, `task k8s:*`. The results are in `docs/deploy.md` → Kubernetes and minikube.
- **Bugs found by running it:**
  - The overlay's own resources had no namespace and landed in `default`.
  - Mounted secrets were unreadable by uid 10001 (added `fsGroup`, mode 0440).
  - A copied `secrets.env.example` was accepted as secrets; the script now replaces it.
  - Probes had 1 s timeouts.
  - Two WSL2 + Cilium quirks, with workarounds kept in the minikube overlay and script: probe traffic is labelled "world", and no masquerade rule is installed.
- **Lab link mutual TLS now has a test** (`qemulab/tls_test.go`): a trusted client certificate is accepted; a missing one, one from another CA, and a lab with an untrusted server certificate are all refused.
- **Free hosting researched** (ADR 0020, `docs/deploy.md` → Free hosting). No free tier offers x86 KVM, so the free route keeping every feature is home-hosted, reached through Tailscale or Cloudflare Tunnel + Access. The Copilot's model stays local.
- **Cleanup:**
  - The Taskfile placeholders became real tasks (`e2e`, `media`, `k8s:*`).
  - The README module diagram now shows only components that exist.
  - The lab compose file accepts the job-key pin.

## Session 2026-12-10: one-click scans, team management, sharper results

- **Scans run in the background.** "Scan this PC" queues a durable scan (`scan_requests`, migration 0014). On minikube the scan helper on the host (`bin/scan-helper.exe`, started by `scripts/k8s-local.sh up`) claims it over the loopback port-forward with `CD_SCAN_HELPER_KEY`, runs the collector through UAC and posts the snapshot. The machine page shows progress; a shell watcher notifies when scans, twin builds and attack runs finish or fail.
- **Machines can be deleted** (refused while a twin still exists).
- **Classifier fix (was next action 0):** a Defender alert that names another test's script is set aside, so a late alert can no longer mark the next test blocked. Kept in the evidence as `foreign_defender_events`.
- **Team management (part of next action 2):** password change, members (roles, approver mark, removal that revokes sessions and tokens) and invite links (`/invite#<token>`, 7 days, single use), migration 0015. Console: Settings → Account / Members / API tokens.
- **Passkeys (security assessment A1, ADR 0022):** any signed-in user can add passkeys (Settings → Account) and sign in with one instead of the password ("Sign in with a passkey"). go-webauthn v0.18.2 behind `ports.WebAuthn`; discoverable, user-verified, no attestation; relying party id from the console origin (`CD_WEBAUTHN_RP_ID` overrides). Migration 0016 (`user_passkeys`, single-use `passkey_ceremonies`). Audited (`passkey.register`, `passkey.delete`, `passkey.login`); API tokens get 403. Unit, HTTP and Postgres integration tests drive the real library with a software authenticator. Not yet tried with a real browser authenticator on minikube. MFA enforcement and a breached-password check are still open.
- **Copilot (next action 4):** citation ranges and lists (`[E2-E7]`, `[E2, E5]`) are expanded and checked one by one; API tokens have a console page.
- **Console and site:** Focused/Broad depth inside one attack scenario; the coverage map filters by machine; a large brand-led landing hero; the architecture walkthrough holds a clicked step for 12 s; the README banner is drawn in the site's own fonts with a looping mark.
- **Snapshots encrypted at rest (A2 closed, next action 3):** AES-256-GCM per-snapshot data keys wrapped by `CD_SNAPSHOT_KEYS`, row-bound associated data, migration 0017, `migrate encrypt-/rewrap-/decrypt-snapshots`; required outside dev/test (ADR 0021).
- **Collector signing and elevation (was next action 4):** see ADR 0023 and migration 0018.
  - **Signing:** each snapshot is signed with a per-machine Ed25519 key kept in an administrators-only `%ProgramData%\CyberDitto\collector-key`. The signature is embedded over the snapshot's canonical form.
  - **API checks:** a bad signature is refused with 422. The first signed upload pins the machine's key; a different key is accepted and shown as "key changed"; unsigned uploads still work. The machine page shows a verified / unsigned / key changed badge.
  - **Elevation:** the collector records whether it ran elevated. Without elevation, `security.policy` and `audit.policy` say "needs an elevated run", and `--elevate` relaunches through UAC.
  - **AppLocker:** `applocker.policy` falls back to the SrpV2 policy key where `Get-AppLockerPolicy` is missing (Windows Home) or fails, so "no policy configured" is a real reading.
  - **Verified:** collector tests on Windows (Linux build and vet only); API unit tests; the Postgres integration suite on a throwaway container, with migrate up, then down to 0.
  - **Not verified:** the UAC relaunch and key creation in the real ProgramData folder (both need a person at the prompt); web typecheck and lint (no `node_modules` in the worktree).

- **Landing and brand (owner feedback):** the hero is centred and in proportion; scrolling flies the lockup into the header slot (pixel-exact hand-over). "Ditto" is built as in the brand study: outline, then fill, on a loop; the README banner traces each letter's outline. Below-the-fold sections use `content-visibility: auto`.
- **Lighthouse, mobile, `/`** (Lighthouse 12.6.1 with Playwright's headless shell, on this busy laptop, so absolute numbers run low; main measured 65–76 the same way): performance 72–80, accessibility, best practices and SEO 100. Style and layout work halved; observed LCP is now first paint (0.44–0.63 s, the hero text). The simulated LCP and TBT are held up by client JavaScript: the remaining step to ≥ 95 is server-rendering the animated marketing sections.
- **Machines:** rename any machine (pencil on its page, `PATCH /assets/{id}`); a machine created by "Scan this PC" takes the computer name from its first scan unless someone renamed it.
- **minikube:** port-forwards restart themselves and `up`/`open` start a stopped cluster, so a Docker restart no longer leaves https://cyberditto.localhost down. (The twin build that was running during the outage finished: builds run in the cluster.)
- **Passkeys hardening:** adding a passkey needs the current password, so a stolen session can't add a way back in.
- **Scorecard:** `.github/workflows/scorecard.yml` and a README badge.

### Session 2026-12-10 (night)

- **Sign-in crash fixed:** after password or passkey sign-in, Home crashed on a verification stored before attacks were linked to fixes (`fixes: null`). The console now treats a missing list as "not recorded", the API back-fills the links from the control catalog when it reads an older run, and console and site pages have on-brand error screens (`error.tsx`, `global-error.tsx`) instead of the framework's default.
- **Landing:** the first screen holds only the lockup, tagline, description and the two buttons at any desktop size; the console frame with its breadcrumb is back just below. After the intro the hero loops a rebuild of only the twin cube and the word "Ditto".
- **Sign-in:** the six steps are a numbered snake (1→2 across, down to 3→4 back, down to 5→6) with glowing dots running along the line.
- **From the competitor research** (`docs/research-attack-validation.md`): prevention / alerting / visibility rates on the run page and coverage map, and a next step on every missed or logged attack.
- **Attacks now drive the fixes (owner feedback):** the run page has "What to fix, from this run's attacks" (per attack: counters, twin state, re-test result, credited fix; proven-only script; re-test link), and Home's fix link goes there. Eight new controls give the scenarios' techniques real counters (catalog 36 → 44, engine 2026.12.1); ASR audit events (1122) now classify as detected, never blocked. Machines show drift since the last scan, with undone proven fixes flagged on the machine page, Home and a notification. Rates on the run page and coverage map have plain explanations. Sign-in snake: square elbows, lit step by step. Not verified on a real twin: whether each new ASR rule fires against the scenario tests.

### Session 2026-12-11

- **Threat groups (roadmap item 8):** Coverage map has a Threat groups tab (`/attack/groups`): each MITRE ATT&CK 20.1 group with the share of its techniques the catalog can test, the share tested on the chosen machine's twins and the weakest result per technique; a group page puts its techniques on the matrix and "Run the tests for this group's techniques" preselects them on Attack & verify (an approver starts the run, within the run limit). Labelled as technique overlap, not an emulation. Data pinned and hashed (ADR 0024, `scripts/attack-data/`).
- **Tests to run next (item 9):** a run page panel with deterministic, rule-based suggestions (variants of blocked techniques, untested techniques behind failed controls, follow-on tactics), each with a reason; one click preselects them on Attack & verify, which now accepts picked tests (`?tests=…&source=…`).
- **D3FEND and exports (item 10):** fixes in the run fix plan and the remediation view say which D3FEND 1.6.0 technique they implement and, where D3FEND agrees, which ATT&CK technique it counters. Both places export a JSON proof pack with SHA-256 hashes (per run, or per proven fix) and Markdown / Jira CSV issue text; nothing is sent anywhere.
- **Found:** ATT&CK 20.1 retired T1562.001, T1562.004 and T1562.010 (now T1685, T1686, T1689), which CD-AV-001, CD-FW-001 and CD-PSV-001 still link; the catalog uses the new IDs, so those controls don't match the catalog's tests for them. Not changed here.
- **Verified:** web typecheck, lint, production build and the full smoke suite (both themes, axe) with new tests; Go compliance tests including a drift test for the D3FEND file. **Not verified:** the views against a real API and real twin runs (fixtures only); Jira's CSV importer and GitHub with the exported files.
### Session 2026-12-11: detection rules on the twin's events, time to alert

- **Roadmap item 3 (`docs/research-attack-validation.md`):** 1,195 SigmaHQ rules (r2026-07-01, `sigma_core+`; Detection Rule License 1.1, ADR 0025, `THIRD_PARTY_NOTICES.md`) are vendored verbatim, pinned by SHA-256, and replayed offline by a new Go Sigma evaluator (`internal/domain/sigma`) on each test's recorded events. `GET /api/v1/runs/{id}/detections` returns, per test, the rules that fire (title, level, author, link, copyable rule) and what evidence was missing (CD-AUD-001/002, CD-LOG-001); the run page lists them under each missed and logged attack.
- **Time to alert (VECTR-style):** first alert source and seconds from the test's start for blocked and detected attacks; median and "caught by" on the run page. Missing timestamps are said, not estimated.
- **Agent:** events now carry the fields the rules need (`EventRecord.fields`, ≤ 8 KiB each, no account names); older evidence falls back to the summaries, flagged as possibly truncated.
- **Verified:** Go build/vet/test (api, lab; lab also with `GOOS=windows vet`), real SigmaHQ rules against synthetic twin-shaped events, web typecheck, lint, build and the smoke suite including axe. **Not verified:** on a real twin (the new agent fields, Defender EventData names, and which rules fire on the real scenario tests). Rebuild the golden image's agent to get the full fields.
### Session 2026-12-11: continuous validation (roadmap item 6, ADR 0026)

- **Scheduled scans:** a per-machine daily or weekly schedule (machine page) queues the same read-only scan as "Scan this PC". A machine scanned only by upload says it can't be scheduled. Each scheduled scan is compared with the one before. A worker tick runs once a minute, in the worker role.
- **Standing authorisations:** an approver signs one per machine, with their password (one twin, server-pinned proving tests of chosen fixes, ≤ 10 runs a day or week, ≤ 90 days, optional keep-validating interval). It is audited and revocable. Under it the server re-tests an undone fix through the normal preflight and kill switch. Without one, the machine page alerts and offers an approver "Re-test now".
- **Trend:** posture score and prevention, alerting and visibility rates across runs, and "last validated" per proven fix.
- Migration 0022.
- **Verified:** Go unit tests; the Postgres integration suite on a throwaway container (migrate up, down one, up); web typecheck, lint, build and smoke tests (axe, both themes).
- **Not verified:** a scheduled scan through the real helper and its elevation prompt; a server-started re-test on a real twin.
- **Kill-chain campaigns (research roadmap 4, ADR 0027):** ordered chains in the pinned catalog where each step is an existing curated test that declares the typed facts it needs and produces. Facts are extracted from the step's output/evidence by a declared one-group regexp, validated against a strict type pattern (`path`, `account`, `task`, `service`, `hostname`: no spaces or shell metacharacters), and passed **only** as a declared `input_argument` of the next test through its own `#{input}` placeholder — never spliced into a command. `CompileCampaign` validates the whole chain in the importer and on catalog load; an invalid chain makes the catalog unverified. A step runs only if its prerequisite facts exist and no earlier step was blocked; a blocked/failed step stops the chain and the rest are `skipped`. A campaign is an ordinary run (same preflight, per-step kill switch, closing revert); verify-fixes re-runs the chain. Three Windows campaigns ship (`chain-credential-raid`, `chain-rogue-account`, `chain-evasion-execution`); the catalog SHA is re-pinned. The production fake provider still reports `not_executed` (ADR 0014); the chain report is computed on read, never persisted (no migration).
- **Attack-path view and chain breakers (research roadmap 5):** the run page draws the chain in order (tactic labels, per-step outcome, the facts passed between steps, where it broke and the control credited) and ranks fixes by how many campaigns/steps each closes ("Turning on X breaks N of M campaigns at step K"), from the control → technique mapping and the run's verify results. Campaigns are on the Attack & verify picker with a plain explanation. Demo data (two campaign runs, one complete, one broken) and smoke tests added. Not verified on a real twin: whether the campaigns' fact-extraction patterns match real Windows output, and whether each step's outcome matches a real run.
### Session 2026-12-11: test a baseline before roll-out

- **Roadmap item 7** ([ADR 0028](adr/0028-baseline-validation.md)): **Attack & verify → Test a baseline**.
  - A baseline is either reviewed fix templates or an uploaded declarative file (CyberDitto JSON or YAML, GPO `registry.pol`, `audit.csv`). It is parsed into the lab agent's typed settings only; anything else is listed as not applied.
  - An approver approves an uploaded file by its SHA-256.
  - The test is a fix-verifying run: the baseline is its fix set, and its tests are the regression pack (attacks that proved earlier fixes on the same snapshot) plus any chosen scenarios.
  - The result page shows each check before and after, each attack before and after, what the baseline broke, and a go / no-go / inconclusive verdict.
  - New: migration 0023 (`baselines`, `baseline_validations`, with row-level security), and the `/api/v1/baselines` routes.
- **Verified:**
  - API unit and handler tests (go, no-go, the fake provider giving inconclusive, refusals, approval);
  - the Postgres integration suite on a throwaway container, with migrate up, then down and up again;
  - web typecheck, lint and build;
  - smoke tests, including axe in both themes.
- **Not verified:** a baseline test on a real QEMU twin. The fake provider reports it as inconclusive by design.

## Next action

1. **Owner:** tag `v2.0.0` (owner item 11) and check the release with `docs/releases.md`.
2. Security assessment A1: passkeys, password change and member management are done. Next: try passkeys with a real browser authenticator on minikube, then require a second factor for owners and admins and add a breached-password check.
3. ~~Envelope encryption for snapshots at rest (A2).~~ Done (ADR 0021). (A3 is closed.)
4. Collector follow-ups (signing and elevation are done, ADR 0023): add an audited "trust the new key" action for machines shown as "key changed" after a reinstall; check `--elevate` and the first-run key on a real elevated run.
5. Mobile Lighthouse performance ≥ 95 on `/` (server-render the animated marketing sections to cut client JavaScript); demo video. Scorecard is in place.
6. Attack-validation roadmap in `docs/research-attack-validation.md`: items 1 to 10 are built (2026-12-11). Remaining: check them on a real Windows twin (which SigmaHQ rules fire, campaign fact patterns, baseline settings applying, scheduled scans through the helper) and rebuild the golden image's lab agent so it sends full event fields.
