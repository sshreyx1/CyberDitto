# 0024: Replay pinned SigmaHQ detection rules against the twin's own events

- **Status:** accepted
- **Date:** 2026-12-11

## Context

A test that ends `missed` or `logged` tells the owner that nothing alerted. The obvious next question is "would an ordinary detection rule have caught it?" The SigmaHQ project publishes several thousand community detection rules in the vendor-neutral Sigma format, and the twin already records the events those rules are written for: Security 4688 (process creation), PowerShell 4104 (script blocks) and the Microsoft Defender operational log. Replaying the rules on what the twin recorded answers the question with evidence instead of advice (roadmap item 3 in `docs/research-attack-validation.md`). The owner approved downloading the rule set.

Constraints:
- No network at runtime, nothing from the rule set is executed, and the evaluator must not guess: a rule that can't be evaluated exactly as written must be reported as skipped, not approximated.
- The rule set must be pinned and integrity-checked, like the attack catalog (`docs/adr/0006`).
- The rules have their own licence (§6.7 asks to check it first).

## The licence: Detection Rule License (DRL) 1.1

SigmaHQ's `LICENSE` states that the rules in its repositories are released under the [Detection Rule License 1.1](https://github.com/SigmaHQ/Detection-Rule-License). It grants use, copying, modification and redistribution free of charge, on these conditions:

1. **Sharing the rules** (including modified): keep, where the rule supplies them, the rule's author(s) (the `author` field, in the way the author asks), a link to the rule set or the rule "to the extent reasonably practicable", and a statement that the rules are under the DRL with its text or a link to it.
2. **Using the rules on data**: any message based on a match must keep the rule's author(s).
3. The rules come with no warranty.

What CyberDitto does to comply:
- The rule files are vendored **verbatim** (`services/api/internal/domain/sigma/sigmahq/rules.json`, the original YAML in `text`, each with its SHA-256), and `THIRD_PARTY_NOTICES.md` names the source, the pinned release and commit, the licence and its link.
- Every match the API returns carries the rule's `author`, a link to the rule at the pinned commit, and the licence name and link; the console shows the author and link beside each rule title, and the copyable rule is the author's original text, header included.
- Nothing here changes CyberDitto's own licence; the rules stay under the DRL.

## Decision

**Pinned set.** Release `r2026-07-01` of SigmaHQ/sigma (commit `552f3fee420ef232a8e5790c4fae591847e32347`), asset `sigma_core+.zip` (stable and test rules of level medium and above; SHA-256 `188b56f8f4bf69b26c0201b4f192edbe8fef165c38b7ff9a9eafc3fe4f5f72ae`). Only the Windows rules for log sources the twin records are kept:

| Sigma log source | Twin evidence | Rules |
|---|---|---|
| `category: process_creation` | Security 4688 (`process_events`) | 1,042 |
| `category: ps_script` | PowerShell/Operational 4104 (`script_block_events`) | 139 |
| `service: windefend` | Windows Defender/Operational (`defender_events`) | 14 |

Registry, file, network, image-load and Sysmon-only rules are left out: the twin doesn't record those events (registry auditing needs SACLs the lab can't set reversibly; Sysmon isn't in the golden image, see `docs/outcome-classification.md`).

`services/api/cmd/sigma-import` builds the file from a zip the developer downloaded: it checks the zip's SHA-256, reads (never runs) the rules, and stores each rule's text plus its detection already read from YAML (parsing 1,200 YAML rules at startup took seconds; compiling the stored form takes milliseconds). A test re-reads every stored text and checks it gives the same detection. The file's SHA-256 and the commit are constants in `sigmahq.go`; a file that doesn't match loads as an empty set with an error, and the API reports the error instead of "no rules matched". Changing the pin is a reviewed code change.

**Evaluator** (`services/api/internal/domain/sigma`). The subset those rules use: field modifiers `contains`, `startswith`, `endswith`, `all`, `re` (with `i`, `m`, `s`), `cased`, `windash`, `exists`; value lists; `null`; `*` and `?` wildcards with backslash escapes; conditions with `and`, `or`, `not`, parentheses, `1 of x*`, `all of x*` and `them`. Plain values compare case-insensitively, as the Sigma specification says; `re` is case-sensitive unless `|i`, matches anywhere in the value, and runs on Go's RE2 engine, which is linear-time, so a rule can't cause catastrophic backtracking on a long script block. Anything else (aggregations, `timeframe`, keyword searches, `base64`/`base64offset`, `cidr`, numeric comparisons, `fieldref`, a regex RE2 can't compile, "2 of") makes the rule unsupported: it is skipped and counted with its reason. In the pinned set 4 rules are skipped, all for `base64offset`.

**Field mapping.** Each captured event becomes one Sigma event:
- 4688: `Image` (NewProcessName), `ParentImage` (ParentProcessName), `CommandLine` (only when CD-AUD-002 is on), `ParentCommandLine` (when the parent's 4688 is in the same window), `ProcessId`, `ParentProcessId`.
- 4104: `ScriptBlockText`, `Path`, `ScriptBlockId`.
- Defender: `EventID`, `ThreatName`, `Path`, `ProcessName`, `SourceName`, `ID` (the ASR rule), with the EventData names' spaces removed, as Sigma's Windows mapping does.

The twin agent now sends these fields with each event (`EventRecord.Fields`), so long command lines and script blocks aren't cut at the 512-character summary. Evidence from an older agent has only the summary; the mapper reads the same fields back out of the summary text and says the evidence may be truncated.

**Honesty when evidence is missing.** Fields 4688 never records (`OriginalFileName`, `Hashes`, `IntegrityLevel`, `User`, `CurrentDirectory`, ...) are absent, so a selection that needs one can't match. For each test the API also reports how many rules *could not have fired* on what was captured, and why: no 4688 events (CD-AUD-001 off), 4688 without command lines (CD-AUD-002: "N more rules could have been checked with command lines on"), no 4104 events (CD-LOG-001). It never reports "no rule fired" as proof that nothing would.

## Consequences

- `GET /api/v1/runs/{id}/detections` computes the matches from the stored evidence on request; nothing is stored, so a corrected evaluator or a new pin applies to past runs too.
- A match means "this public rule, as written, fires on what your twin recorded". It doesn't mean your SIEM has the rule, and it isn't a tuned production alert: SigmaHQ marks false-positive notes and levels per rule, and the console shows the level.
- The rule set ages; re-pin it the way the catalog is re-pinned.
- Fields only Sysmon records stay unavailable, so some rules can never fire on a twin without Sysmon. The API counts these per test instead of hiding them.

## Rejected

- **Evaluating with pySigma or a SIEM backend**: a Python or service dependency at runtime for a few hundred lines of matching.
- **Downloading rules at runtime**: breaks pinning and the no-network rule for the lab.
- **Approximating unsupported modifiers** (for example treating `base64offset` as `contains`): a guessed match is worse than a counted skip.
- **The whole rule set**: most of it is for log sources the twin doesn't record; vendoring it would only make the skipped count meaningless.
