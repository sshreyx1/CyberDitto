# How a test outcome is decided

Every test that runs in a real twin is classified from what the twin itself recorded, by `emulation.Classify` (`services/api/internal/domain/emulation/classify.go`). The rule that fired and all the raw evidence are stored with the execution (`run_executions.evidence`) and shown in the console, so any outcome can be checked by a person.

## What the agent captures

For each test, inside the twin:

| Evidence | Source |
|---|---|
| Exit code, timed-out flag, stdout/stderr (16 KiB each) | the test process |
| Defender events 1015, 1116, 1117, 1121, 1122 | `Microsoft-Windows-Windows Defender/Operational` |
| Process-creation events 4688 from the test's interpreter or with its run marker | `Security` (only if the twin's audit policy records process creation, as on the source machine) |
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
| **detected** | `defender_detect_completed` | Defender detected (1116/1015, or ASR audit 1122), but the command completed |
| **blocked** | `os_denied` | the command failed with "Access is denied", "requires elevation" or a missing privilege: a Windows control, not antivirus, stopped it |
| **error** | `timeout` | the test ran past its limit and was killed, with no sign of a security control |
| **error** | `failed` | non-zero exit with no sign of a security control (a broken test or missing prerequisite) |
| **logged** | `logged` | completed; no alert, but 4688 or 4104 recorded it |
| **error** | `telemetry_incomplete` | completed and nothing was seen, **but** at least one log could not be read, so "missed" cannot be claimed |
| **missed** | `missed` | completed, every log was readable, and none recorded it |

## Limits

- **No Sysmon by default.** Sysmon's licence must be accepted by whoever installs it, so the golden image doesn't include it. Without Sysmon, "logged" relies on Windows' own logs, which reflects what the source machine would actually have recorded. An owner who installs Sysmon in their golden image gets richer "logged" evidence.
- **Child processes.** 4688 events are attributed by creator process (PowerShell or cmd) within the window. Tests run one at a time in an otherwise idle twin, which keeps this attribution reliable, but it is time-based, not a process tree.
- **"Access denied" heuristic.** A test that fails because of a hardening control (for example LSA protection stopping an LSASS dump) is `blocked` by `os_denied`. A test that fails with "access denied" for an unrelated reason would be misclassified the same way. The stored stderr shows which it was.
- These rules were checked against the twin's real event IDs and messages during lab verification (`docs/PROGRESS.md`); they are not assumed.
