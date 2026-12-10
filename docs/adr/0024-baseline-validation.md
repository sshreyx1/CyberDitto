# 0024: Validate a proposed baseline in a twin, from typed settings only

- **Status:** accepted
- **Date:** 2026-12-11

## Context

Roadmap item 7 in [research-attack-validation.md](../research-attack-validation.md): before a team rolls out a new security baseline, it should be able to apply that baseline to a twin, attack the twin, and find out what changed and what the baseline broke. The report should cover four things:
- the settings that changed;
- attack outcomes before and after;
- anything the baseline broke or weakened, such as a proven fix undone, an attack that got worse, or a check that now fails;
- a go / no-go answer.

A baseline can come from CyberDitto's own reviewed fix templates, or from a file the user uploads. The upload is the risk. Microsoft security baselines and GPO backups can carry scripts, administrative templates, security templates with arbitrary sections, user rights and preferences. A naive importer that "applies the file" would turn the lab agent into a way to run whatever the file says. §6.4 already says that only signed, typed work reaches a twin, and that attack tooling runs only inside it. This feature must not weaken either rule.

## Decision

**A baseline is a list of the lab agent's typed settings.** Every source is parsed into `services/lab/protocol` `Setting` operations, the same ones twin builds and fix verification already send. Nothing else is ever applied.
- **Templates** (safest): the user picks reviewed fixes, or a preset (high severity, logging, endpoint, all). The plan is exactly those templates' settings. A template baseline is ready to test straight away.
- **Uploads**: a declarative file, at most 256 KiB, 500 settings and 4,000 raw entries. Three formats are accepted:
  1. **CyberDitto baseline v1**, JSON or YAML (`cyberditto_baseline: 1`, `name`, `description`, `settings[]`). Each entry names exactly one of `registry`, `registry_delete`, `audit`, `defender`, `asr`, `service`, `firewall` or `password_policy`.
     - JSON is decoded strictly: unknown fields are refused, numbers are kept exact, and trailing data is refused.
     - YAML must be a single document with no anchors, aliases or custom tags, and at most 10 levels deep.
  2. **Group Policy `registry.pol`** (PReg v1). Machine registry values (DWORD, QWORD, SZ, EXPAND_SZ, BINARY) and `**del.` deletions are applied. Other `**` directives, MULTI_SZ values and empty value names are listed as not applied.
  3. **`audit.csv`** (auditpol / GPO advanced audit backup). Rows with a subcategory GUID and a setting value from 0 to 3 are applied.
- **Refused outright**, with the reason, before any parsing: executables (MZ, ELF), archives (PK), scripts (`.ps1`, `.bat`, `.cmd`, `.vbs`, `.js` and similar), security templates (`.inf`), unknown file types, empty files and oversized files.
- **Checks on each mapped setting**, in this order:
  1. The setting's op must be on the upload allow-list: `registry_set`, `registry_delete`, `audit_policy`, `defender_set`, `defender_asr`, `service_start`, `firewall_profile`, and `security_policy` in "System Access" only.
  2. `protocol.LabProtected` must not refuse it. This rule keeps the twin from cutting off its own agent.
  3. `Setting.Validate()` must accept it. This is the agent's own validation, so the server rejects exactly what the agent would.
  4. The setting count must stay within the 500 limit.
- **Never accepted from a file**, even though the agent supports them for twin builds: local users and groups, shares, AppLocker, Defender exclusions, firewall rules, optional features, exploit protection and user rights. Each of these could open the twin to the network, add accounts, or exempt test scripts from controls. An entry that fails any check is listed under "not applied" with a plain reason, and is never sent anywhere.
- **Lint.** Settings are mapped to the CyberDitto checks whose reviewed fix touches the same target. Two kinds of warning are raised:
  - a setting that goes against a reviewed fix (for example `RunAsPPL = 0`);
  - a setting that switches a protection off.
  A duplicate target keeps the later entry and adds an info note.

**An approver approves the exact file.** An upload is stored as `pending_approval`. The stored record holds the parsed plan and the SHA-256 of the uploaded bytes; the file itself is not kept.
- Approving needs `CapRunEmulation` and the approver flag. The approval must name the SHA-256 the approver reviewed, and a mismatch is refused (409).
- Proposing a baseline needs `CapManageTwins`.
- Testing a baseline needs `CapRunEmulation`, the same as any attack run.
- Template baselines are `ready` without approval (a database CHECK keeps them so). The service stores every upload as `pending_approval`, and only the approval step moves it on, to `approved`.

**Testing is a fix-verifying run whose fix set is the baseline.** `StartBaseline` calls the normal `Service.Start` with `VerifyFixes` set. So it gets everything an attack run already has:
- preflight: twin built, isolation verified, catalog verified, no destructive test, limits, approver acknowledgement;
- the kill switch, the 90-minute limit, the durable job path and the closing revert.

Only the middle of the run is different:
1. The twin is reverted.
2. The baseline's settings are applied instead of the twin's own failing fixes.
3. The twin is assessed again, and isolation is re-checked.
4. The attacks run a second time.

The attacks are:
- **the regression pack**: every test that an earlier completed verification run, on a twin of the same snapshot, showed improved or newly logged, linked to the fixes that proved it (`LinkFixes`). Earlier baseline tests are left out, and the pack is capped at the per-run test limit;
- any scenarios the user adds.

If the validation record or its baseline cannot be loaded at execution time, the run applies an empty plan. It never falls back to the twin's own fixes.

**The report** (`domain/baseline.Evaluate`) is stored with the run, in `baseline_validations` (migration 0023, row-level security per workspace, no DELETE grant). It holds:
- each check that is targeted or changed: status before and after, the observed values, and whether it carries a proven fix;
- each attack: outcome before and after, whether it is in the regression pack, and which fixes proved it;
- problems, as blockers or warnings:
  - blockers: a proven fix undone or contradicted; a check that passed and now fails; an attack that did better with the baseline;
  - warnings: settings Windows refused; a proven protection the baseline alone leaves out;
- **the verdict**:
  - **pending** while the run is going;
  - **inconclusive** if verification did not complete (refused, aborted, or a provider that can't apply settings), or if no attack gave a clear result in both passes;
  - **no-go** if there is any blocker;
  - **go** otherwise, with warnings and not-applied entries listed as reasons.

**The fake provider stays honest.** It cannot apply settings or assess, so ADR 0014's rule holds: a baseline test on it ends **inconclusive** and makes up no outcomes. Unit tests use a test-local lab that changes the collected snapshot, both to apply fixes and to break one. The web demo and smoke tests use fixtures, labelled as synthetic.

## Consequences

- No new code path runs anything on a twin. The agent receives the same signed, typed setting jobs it already handles, after the same preflight, and every refusal still happens on the agent side too. The upload surface is a parser of data formats, with fixed limits and no evaluation.
- GPO content that does not map to typed settings is covered by the report's "not tested" section, not by the verdict:
  - administrative template preferences, security template sections other than the password policy, user rights, scripts, MULTI_SZ, and HKCU policies;
  - teams must review those separately before rolling out.
  The verdict covers only what the twin measured, and it says so.
- Template baselines and verify-fixes runs share the same settings, so a fix proven in one is a regression test for the other.
- The validation table is keyed by run id, so `emulation_runs` and its generated queries are unchanged.
- Not done here: Intune and MDM JSON, `GptTmpl.inf`, administrative template (ADMX) preferences, a downloadable diff, and a scheduled re-test when a baseline changes.
