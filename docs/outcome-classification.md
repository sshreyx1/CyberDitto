# How a test outcome is decided

Every test that runs in a real twin is classified from what the twin itself recorded, by `emulation.Classify` (`services/api/internal/domain/emulation/classify.go`). The rule that fired and all the raw evidence are stored with the execution (`run_executions.evidence`) and shown in the console, so any outcome can be checked by a person.

## What the agent captures

For each test, inside the twin:

| Evidence | Source |
|---|---|
| Exit code, timed-out flag, stdout/stderr (16 KiB each) | the test process |
| Defender events 1015, 1116, 1117, 1121, 1122 | `Microsoft-Windows-Windows Defender/Operational` |
| Process-creation events 4688 from the test's interpreter or with its run marker | `Security` (only if the twin's audit policy records process creation, as on the source machine; the command line is included only when "Include command line in process creation events" is on, control CD-AUD-002) |
| Script-block events 4104 | `Microsoft-Windows-PowerShell/Operational` (Windows logs suspicious blocks even without the policy) |
| Any log that could not be read | listed as a telemetry error |

The window starts one second before the test and ends two seconds after it; the agent waits five seconds before reading so the logs have flushed.

**Which Defender events count.** Each test's script is named after a marker unique to that test (`cdrun-<run>-<guid8>`), and Defender's message names the file it acted on. A Defender event in the window that names *another* test's script, typically an earlier test's alert logged late, is set aside: it is kept in the evidence as `foreign_defender_events` and shown in the console, but it does not count, and the reason says how many were set aside. An event that names no script at all still counts, because Defender doesn't always give the path and dropping it could turn a real detection into a "missed". (Found on the real lab: a late `HackTool:PowerShell/Lsassdump.A` alert from T1003 marked the following T1112 test "blocked".)

## Rules (first match wins)

| Outcome | Rule | Meaning |
|---|---|---|
| **blocked** | `amsi` | stdout/stderr contains AMSI's refusal ("This script contains malicious content…") |
| **blocked** | `defender_action` | Defender event 1117 (action taken) or 1121 (ASR rule blocked) in the window |
| **blocked** | `defender_detect_failed` | Defender detected (1116/1015) and the command did not complete |
| **detected** | `defender_detect_completed` | Defender detected (1116/1015), but the command completed |
| **detected** | `asr_audit` | an ASR rule in audit mode matched (1122) and the command completed |
| **blocked** | `os_denied` | the command failed with "Access is denied", "requires elevation" or a missing privilege: a Windows control, not antivirus, stopped it |
| **detected** | `asr_audit` | an ASR rule in audit mode matched (1122) and the command failed for another reason: audit mode never stops anything, so it is not counted as blocked |
| **error** | `timeout` | the test ran past its limit and was killed, with no sign of a security control |
| **error** | `failed` | non-zero exit with no sign of a security control (a broken test or missing prerequisite) |
| **logged** | `logged` | completed; no alert, but 4688 or 4104 recorded it |
| **error** | `telemetry_incomplete` | completed and nothing was seen, **but** at least one log could not be read, so "missed" cannot be claimed |
| **missed** | `missed` | completed, every log was readable, and none recorded it |

## Which fix gets the credit

When a fix-verifying run changes an outcome, `emulation.LinkFixes` names the applied fixes (those whose control passed afterwards) that can explain it: a fix whose control lists the test's ATT&CK technique (for example CD-ASR-002, the PsExec/WMI rule, for T1047), and, for a missed attack that is now `logged`, the fixes that turned on the log that recorded it: 4688 credits CD-AUD-001 and CD-AUD-002, 4104 credits CD-LOG-001.

## Time to alert, and what caught it

For each blocked or detected test, `GET /api/v1/runs/{id}/detections` reports the first alert the outcome was based on (`internal/domain/detection`, computed from the stored evidence on request):

| Source | From |
|---|---|
| Microsoft Defender Antivirus | Defender event 1116 or 1117 |
| Defender behaviour monitoring | Defender event 1015 |
| Attack surface reduction rule (block / audit) | Defender event 1121 / 1122 |
| AMSI | the `amsi` rule: the refusal is in the script's output, which has no timestamp |
| Windows (access denied) | the `os_denied` rule: it stops the attack but raises no alert |

Time to alert is the first such event's timestamp minus the moment the twin's agent started the test (the execution's `started_at`). An event up to a second before the start marker counts as 0 s: the log window opens a second early and the two clocks round differently. When either timestamp is missing, or the source has none (AMSI, Windows), the time is left out with a note, never estimated. The run page shows the median over the timed alerts, how many alerts had no time, and a "caught by" count per source; a fix-verifying run shows before and after separately.

## Public detection rules replayed on the evidence

The same endpoint replays the pinned SigmaHQ rules (`docs/adr/0025-sigma-detection-rules.md`) on each test's own events, so a missed or logged attack says "N public detection rules would have caught this on your twin" with each rule's title, level, author, link and copyable text. The agent sends the event fields the rules need (`EventRecord.fields`: image, parent, command line, script block text, Defender threat and ASR fields, up to 8 KiB each); evidence from an older agent is read back from the 512-character summaries and flagged as possibly truncated.

What it can't say, and says instead:
- No 4688 events: the process-creation rules had nothing to check (CD-AUD-001).
- 4688 without command lines: how many rules look at the command line and could not match (CD-AUD-002).
- No 4104 events: the script-block rules had nothing to check (CD-LOG-001).
- A log the agent couldn't read: none of that log's rules were checked.
- Rules that need fields only Sysmon records (`OriginalFileName`, `Hashes`, ...), and the few rules using Sigma features the evaluator doesn't support, are counted for the whole rule set, not silently dropped.

## Limits

- **No Sysmon by default.** Sysmon's licence must be accepted by whoever installs it, so the golden image doesn't include it. Without Sysmon, "logged" relies on Windows' own logs, which reflects what the source machine would actually have recorded. An owner who installs Sysmon in their golden image gets richer "logged" evidence.
- **Child processes.** 4688 events are attributed by creator process (PowerShell or cmd) within the window. Tests run one at a time in an otherwise idle twin, which keeps this attribution reliable, but it is time-based, not a process tree.
- **"Access denied" heuristic.** A test that fails because of a hardening control (for example LSA protection stopping an LSASS dump) is `blocked` by `os_denied`. A test that fails with "access denied" for an unrelated reason would be misclassified the same way. The stored stderr shows which it was.
- **ASR rules that need the cloud.** "Block execution of potentially obfuscated scripts" (CD-ASR-004) depends on cloud-delivered protection, which an isolated twin doesn't have, so a twin cannot show it working. The other ASR rules in the catalog work on the local engine.
- **Registry auditing is not used.** Security events 4656/4657/4663 for registry keys need both the "Registry" audit subcategory and a SACL on each key watched. The agent has no safe, reversible way to set SACLs, so registry tests (T1112, `reg save HKLM\SAM`) are made visible through 4688 with the command line instead, and those events are not queried.
- These rules were checked against the twin's real event IDs and messages during lab verification (`docs/PROGRESS.md`); they are not assumed. The `asr_audit` rule and the ASR controls added in engine 2026.12.1 have not yet been exercised on a real twin.
- **Kill-chain campaigns** classify each step with exactly these rules; the chain only adds scheduling on top. A step that runs (`detected`, `logged`, `missed`) may produce facts for later steps and the chain continues; a step classified `blocked` or `error` stops the chain, and every step after it is recorded as `skipped` with the reason (docs/lab.md, ADR 0027). `skipped` is a scheduling outcome, not a classification: the step's command never ran.
