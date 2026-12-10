# 0026: Scheduled scans and approver-signed standing authorisations for re-tests

- **Status:** accepted
- **Date:** 2026-12-11

## Context

Roadmap item 6 in `docs/research-attack-validation.md` asks for continuous regression: catch a proven fix that is undone without anyone scanning by hand, and re-prove fixes on a schedule (Prelude Detect's "keep validating"). The drift panel, Home alert and notification already flag an undone fix once a scan shows it. Two pieces were missing:

1. A scan nobody has to start.
2. A re-test nobody has to start.

The second collides with a core rule. MASTER_PLAN §6.4 and `docs/copilot.md` say an approver starts every attack run: the copilot proposes, a person acknowledges the authorisation statement and starts it. A run the server starts on its own needs a narrow, explicit exception that keeps every other §6.4 invariant intact.

Constraints:
- The collector stays read-only and needs administrator rights. "Scan this PC" already queues a request that the helper on the PC (or the local scanner) runs, after Windows shows its elevation prompt.
- Machines whose scans were only uploaded have nothing that can scan them.
- Runs go through `appemulation.Service.Start`: twin ready, lab isolated, catalog verified and pinned, tests from the catalog and not destructive, at most 25 tests, approver plus acknowledged statement. The kill switch aborts any run.
- Workspaces are isolated by Postgres RLS. The worker ticks across workspaces, so it needs the same SECURITY DEFINER claim pattern as the job queue (ADR 0019).

## Decision

**Scheduled scans.** A machine can have one schedule: daily or weekly, at a local time in an IANA time zone (the browser's). An owner, admin or analyst sets it.
- When it is due, the worker queues the same scan request as "Scan this PC" (`scans.Service.Request`). Nothing new runs on the machine. The collector stays read-only, and the person at the PC still approves its elevation prompt. A prompt nobody answers times out and is recorded as a failed scan.
- A machine with no scan from the helper or the local scanner cannot have a schedule (409, "can't scan on a schedule: upload a new scan").
- Once the scan finishes, the server compares it with the previous scan of the machine. Fixes a twin of the machine proved are matched with the rule the console uses (`lib/drift.ts`). The outcome is recorded: `no_change`, `regressed`, `undone_alert`, `retest_started`, `retest_refused`, `not_comparable` or `scan_failed`.

**Standing authorisation.** An approver may sign a standing authorisation for one machine. It is the only way the server starts a run. Its scope is fixed when it is signed and cannot be widened later:
- **Twin:** one twin built from one of the machine's snapshots.
- **Fixes:** the proven fixes it covers (1 to 50), each proved by an attack on that machine's twins.
- **Tests:** the proving tests of those fixes, computed by the server from the verify runs and pinned (1 to 25). The client never sends test IDs.
- **Rate:** at most 1 to 10 runs per day or per week.
- **Expiry:** 1 to 90 days. The database enforces `expires_at <= created_at + 90 days`.
- **Keep validating:** optionally, re-run every pinned test daily or weekly even when nothing changed.

Signing requires:
- the approver capability;
- the standing statement acknowledged;
- the signer's password, checked again. API tokens are refused, and a failed check is audited.

The full scope is written to the audit log. Only one authorisation can be active per machine. Revoking one is immediate and audited.

**When the server starts a run.** It starts one only:
- after a scheduled scan shows a covered fix undone, or when a keep-validating interval is due;
- while the authorisation is active (not revoked, not expired);
- for the pinned tests of the fixes involved, and nothing else;
- while the signer is still an approver in the workspace (checked on every run);
- within the run limit. The count is reserved under an advisory lock, so parallel workers can't exceed it.

The run goes through the ordinary `Start` with the signer recorded as authoriser and fix verification on. It gets the same preflight and kill switch as a run a person starts. A refused or failed start is recorded, not retried in a loop. Every start is audited with no human actor.

Without an authorisation, an undone fix is only flagged. An approver can press "Re-test now", which opens the ordinary run flow (statement, preflight) for exactly that fix's proving tests.

**Copilot.** The copilot has no tool that creates, changes or uses a standing authorisation, and nothing it proposes can start a run. `docs/copilot.md` is unchanged.

**Storage.** Migration 0022 adds `scan_schedules`, `scheduled_scans`, `standing_authorisations` and `standing_runs`.
- Every table has workspace RLS.
- The app role may update only `revoked_at`, `revoked_by` and `next_validation_at` on an authorisation: the scope columns are immutable.
- The worker claims due work through SECURITY DEFINER functions that return only IDs and workspace IDs. Each claim is leased, so two workers can't act on one item.

**Trend.** The machine page shows posture score per scan and prevention, alerting and visibility rates per run on the machine's twins (counted as in `lib/efficacy.ts`). It also shows when each proven fix was last validated.

## Safety argument

The exception is narrower than an approver starting a run by hand:

- **Who decides.** A person with the approver capability, re-checked by password, signs a bounded scope. The server only executes inside that scope. Losing approver rights stops it at the next run.
- **What can run.** Only catalog tests that already proved a fix on that machine's twin, pinned at signing. Catalog pinning, the destructive-tier block and the 25-test limit still apply at each run's preflight.
- **Where.** Only the named twin, through the lab isolation check. Attacks never target a machine (§6.4); the scheduled scan on the machine is the read-only collector.
- **How much.** At most 10 runs per day or week, for at most 90 days, with one active authorisation per machine.
- **Stopping it.** Revoke stops future runs. The kill switch stops a run in progress.
- **Accountability.** Signing, revoking, each scheduled scan's conclusion and each run start or refusal are in the hash-chained audit log, with the signer named on every run.
- **No AI path.** Only the server's scheduler starts runs under an authorisation, and it acts on scan results and timers only.

## Consequences

- A fix that silently stops working shows up without anyone scanning or starting a run, within limits the approver chose.
- Scheduled scans still need someone at the PC to approve the elevation prompt. Unattended collection (a service with standing admin rights) is deliberately not built: it would make the collector a privileged always-on agent.
- An approver who leaves the team stops the authorisation working at the next run. A new approver has to sign a new one.
- The worker gains a periodic scheduler (`jobs.Periodic`, once a minute). It runs only with the worker role (ADR 0019).

## Alternatives considered

- **Let the copilot start re-tests.** Rejected: it would break "copilot never starts runs".
- **A per-workspace standing authorisation.** Rejected: the scope would be too wide. Per machine and twin keeps the blast radius to tests that have already run there.
- **Re-run the whole original scenario.** Rejected: proving tests only is the smallest set that answers "does the fix still hold?".
