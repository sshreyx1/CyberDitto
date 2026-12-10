# 0027. Kill-chain campaigns and typed facts

Date: 2026-12-11
Status: accepted

## Context

CyberDitto runs curated Atomic Red Team tests against a twin, one technique
at a time. The competitor research (`docs/research-attack-validation.md`,
roadmap item 4) shows the field runs *chains*, Caldera-style: an operation
is a sequence of abilities where each ability consumes the facts earlier
ones produced (a created file, a new account, a dumped hive), and an ability
runs only when the facts it needs exist. A chain tells a defender something a
flat list cannot: not just "which techniques got through" but "how far an
intruder gets before a control stops them, and which control it is".

The risk in chaining attacks is obvious: if a later step's command is built
from an earlier step's *output*, that output is attacker-influenced data, and
splicing it into a command is a command-injection primitive — exactly the
shell-string building §6.4 and MASTER_PLAN §0.4.6 forbid. Caldera itself has
had fact-injection issues. So the question is how to pass facts between steps
without ever letting free text reach a command.

## Decision

A **campaign** is an ordered chain of steps in the pinned, reviewed catalog
(`curation.json` → `catalog.json`, hash-pinned per ADR 0006). Each step is an
existing curated Atomic test. A step declares:

- the **facts it produces**: a name, a strict **type** (`path`, `account`,
  `task`, `service`, `hostname`), and a **regexp with exactly one capture
  group** that lifts the value out of the step's own stdout, stderr and
  process-event command lines;
- the **facts it needs**: a binding from a fact name to a named
  **`input_argument`** of this step's test.

Facts flow through three gates:

1. **Extraction** runs the declared regexp over the step's recorded output
   and evidence. The captured value is **validated against the type's strict
   pattern** — anchored, no whitespace and none of the shell metacharacters
   (`& | ; < > " ' \` ( )` or spaces). A value that fails is not a fact: the
   step did not produce it.
2. **Binding** only ever sets the *default of a declared `input_argument`* of
   the next curated test (`BuildStepTest`). The value reaches the command
   solely through that test's own `#{input}` placeholder, substituted by the
   same `ResolveCommand` every run uses. There is no code path that
   concatenates a fact into a command string.
3. **Compile-time validation** (`CompileCampaign`) runs in the importer *and*
   on catalog load: every step is a curated test, every produce pattern
   compiles with one capture group and a known type, every needed fact is
   produced by an earlier step and bound to an input the test actually has
   and uses. An invalid campaign makes the catalog unverified, which
   preflight refuses to run — the same gate that already protects the tests.

**Gating.** A step runs only if the facts it needs exist and no earlier step
was blocked. If a step is blocked, errors, or fails to produce a fact the
next step needs, the chain stops there; the remaining steps are recorded as
`skipped`, and the report names the step and credits the control (by
technique → control mapping, and in a verify run, the control that passed).

**Integration.** A campaign is a kind of run: the same `Run` record,
preflight, provider, per-step timeout, kill switch (per step, via the run
context) and closing twin revert. Verify-fixes re-runs the whole chain after
the fixes and reports the step where it now breaks. The attack-path report is
**computed on read** from the campaign definition and the stored executions
(like `backfillFixes`), never persisted — so no migration, and the report can
never drift from the evidence.

**Fake provider / demo.** The production fake provider still reports
`not_executed` and never guesses an outcome (ADR 0014); a campaign on it
lists every step as not executed. The `/demo` experience uses synthetic
fixtures (`fixtures/demo-data.ts`), clearly labelled, to show the full
attack-path. Go tests drive the chain with a scripted test provider.

## Safety argument (§6.4)

- **No new attack surface.** Every step is a catalog test that already passed
  the denylist, the Windows/automatable/no-network import rules and the hash
  pin. A campaign only changes *input-argument defaults*, and only to
  type-validated values — it cannot introduce a new command, technique or
  destructive test (invariants 1, 3, 6, 7, 8).
- **No command injection.** Facts are matched against a strict type pattern
  that excludes whitespace and shell metacharacters, then placed only in a
  declared `#{input}` via `ResolveCommand`. Defence in depth: the strict
  validation runs again at `BuildStepTest`, so even a catalog that slipped a
  bad value past review cannot splice free text.
- **Preflight unchanged.** The whole chain is validated before it runs; a
  blocked step stops the chain; the kill switch and the final revert are the
  run machinery's, unchanged.

## Consequences

- Three realistic Windows campaigns ship in the catalog (discovery →
  credential access → persistence → defense evasion flows). The catalog hash
  and `CatalogSHA256` are re-pinned; the importer and loader carry and
  validate campaigns.
- The run page gains an attack-path view and a "chain breakers" ranking; the
  Attack & verify picker offers campaigns.
- A new fact type or a new campaign is a reviewed catalog change, exactly like
  adding a test.

## Alternatives rejected

- **Free-text fact passing (Caldera's default).** Rejected: it is the
  injection primitive §6.4 forbids.
- **Persisting the chain report in a new column.** Rejected: the report is a
  pure function of the campaign definition and the stored executions, so
  computing it on read avoids a migration and cannot drift.
- **Letting the fake provider simulate outcomes** so the Go demo looks rich.
  Rejected: it breaks ADR 0014 (no guessed outcomes). The web demo's labelled
  synthetic fixtures fill that role instead.
