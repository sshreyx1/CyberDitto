# How attack-validation products work, and what CyberDitto takes from them

Researched 2026-12-10 from vendors' public pages, blogs and docs. Feature and accuracy claims are the vendors' own, not tested facts.

## What the field does

| Product | How it attacks | How it reports |
| --- | --- | --- |
| PurpleSwarm | LLM agents in set roles (recon, attack-path reasoning, validation, a "judge" that rejects false positives) call real tools against web apps and external surfaces; re-runs on deploys and pull requests | Plain-language findings with proof and reproduction steps; ATT&CK and CVSS for experts |
| Horizon3 NodeZero | Autonomous internal pentest that chains credentials, misconfigurations and CVEs | Attack-path diagrams; fixes ranked by how many paths each one closes; one-click re-verify |
| Pentera | Automated exploitation of the live network, lateral movement, ransomware emulation | Root-cause prioritisation, re-validation after fixes |
| AttackIQ, Cymulate, SafeBreach, Picus | Packaged scenarios and chained attack flows run by agents inside the network | Prevention and detection scored separately per control; Sigma / vendor rules and log-source advice for each gap |
| Prelude Detect | Compiled, production-safe tests run continuously | Catches controls that silently stop working |
| MITRE Caldera | Planners choose among pre-written abilities; an ability runs only when the facts it needs exist | Operation reports per ability |
| VECTR | Purple-team tracking | Outcome, time to detect and the tool that detected it, trended over campaigns |
| XBOW | LLM agent finds candidates; programmatic validators must confirm each one | Only validated findings count |

The common pattern: proof per finding, chains rather than single techniques, prevention and detection scored apart, detection content for every gap, and fixes re-checked continuously. CyberDitto already has the closed fix-and-re-test loop that NodeZero and PurpleSwarm headline. Its gaps were efficacy split by owner, next steps for gaps, chains and continuous regression.

## What CyberDitto does not copy

LLM agents that write and run free-form commands, credential brute force, external surface discovery and live-network exploitation all break §6.4: attacks run only on a twin or the fake provider, from a pinned, reviewed catalog. The safe form is "the model proposes, the catalog constrains, an approver starts, the twin executes".

## Roadmap, ranked

1. **Done (2026-12-10): prevention / alerting / visibility rates.** Run page and coverage map; errors, skips and not-run tests are left out of the denominator.
2. **Done (2026-12-10): a fix plan driven by the run's attacks.** Each attack that got through lists the settings that aim to stop it and the log sources that record it, their state on the twin, what the re-test showed and which fix gets the credit; the script offered there holds only proven fixes, and "Re-test with these fixes" starts the same scenarios with verification.
2a. **Done (2026-12-10): counters for the attacks the scenarios run.** Eight new controls with reversible twin fixes: command lines in process events (CD-AUD-002), Defender behaviour/script/download scanning (CD-AV-003) and six attack surface reduction rules (CD-ASR-002 to 007). Registry auditing is left out: it needs a SACL the lab can't yet set reversibly.
2b. **Done (2026-12-10): next step for every missed or logged attack.** Missed: the log source and control that would record it, and whether the twin had it on. Logged: write an alert from the recorded events. Links the technique's ATT&CK data sources.
3. **Done (2026-12-11): replay detection rules against the twin's own events.** 1,195 SigmaHQ rules (release r2026-07-01, Windows process creation, PowerShell script blocks and Defender; Detection Rule License 1.1, terms in `docs/adr/0025`) are vendored verbatim and evaluated offline by a Go Sigma evaluator on each test's recorded events. Missed and logged attacks list the public rules that would have caught them, with author, link, level and the copyable rule; where the needed events weren't recorded the run says which control to turn on (CD-AUD-001, CD-AUD-002, CD-LOG-001). Unsupported rules (4, all `base64offset`) and rules needing Sysmon-only fields are counted, never guessed.
3a. **Done (2026-12-11): time to detect and what detected it** (from VECTR). Blocked and detected attacks show the first alert's source (Defender antivirus, behaviour monitoring, ASR block or audit, AMSI, Windows) and the seconds from the test's start; the run page shows the median and a "caught by" count. Missing timestamps are reported, not estimated.
4. **Done (2026-12-11): kill-chain campaigns.** Ordered chains in the pinned catalog where each step is an existing curated test that declares the typed facts it needs and produces. Facts are extracted from the step's output/evidence by a declared regexp, validated against a strict type pattern (path, account, task, service, hostname: no spaces or shell metacharacters), and passed only as a declared `input_argument` of the next test — never spliced into a command. A step runs only if its prerequisite facts exist and no earlier step was blocked; otherwise the chain stops and the report names the step and the control that broke it. Preflight validates the whole chain, the kill switch applies per step, and verify-fixes re-runs the chain. Three Windows campaigns ship (discovery → credential access → persistence → defense evasion flows). See ADR 0027.
5. **Done (2026-12-11): attack-path view and chain-breaker ranking.** The run page draws the chain in order (tactic labels, per-step outcome, the facts passed between steps, where it broke and the control credited) and ranks fixes by how many campaigns/steps each one closes ("Turning on X breaks N of M campaigns at step K"), from the control → technique mapping and this run's verify results. Campaigns are on the Attack & verify picker with a plain explanation.
6. **Done (2026-12-11): drift, scheduled scans and standing re-tests** (ADR 0026).
   - **Drift (2026-12-10).** The machine page compares each scan with the one before and flags a fix the twin proved that has been undone, naming the attacks it had stopped. Home and a notification raise it too.
   - **Scheduled scans.** A machine scanned with "Scan this PC" can be re-scanned daily or weekly. The read-only collector runs and the person at the PC approves its prompt. A machine whose scans were uploaded says it can't be scheduled.
   - **Standing authorisations.** An approver can sign one per machine: one twin, the proving tests of chosen proven fixes (pinned by the server), at most 10 runs a day or week, at most 90 days, password re-checked, audited and revocable. Under it, when a scheduled scan undoes a covered fix, the server re-runs exactly those tests on the twin through the normal preflight and kill switch. It can also re-run them on a timer ("keep validating").
   - **Without one,** an undone fix is flagged and an approver gets "Re-test now".
   - **Trend.** The machine page charts posture score and prevention, alerting and visibility rates across runs, with a "last validated" time per proven fix.
7. **Validate a proposed baseline in the twin before rollout** (medium).
8. **Done (2026-12-11): threat-actor coverage views.** Coverage map → Threat groups: every ATT&CK 20.1 group with the share of its techniques the catalog can test, the share tested on the chosen machine's twins and the weakest result per technique; a group page shows its techniques on the matrix and preselects one catalog test per technique on Attack & verify. Labelled everywhere as technique overlap, not an emulation of the group (ADR 0024).
9. **Done (2026-12-11): "Tests to run next".** After a run, three fixed rules pick catalog test IDs with a one-line reason each: other tests of a blocked technique, untested techniques behind a failed control, and an untested technique from the tactic that follows an attack that got through. One click preselects them on Attack & verify; an approver starts the run. No model ranks them yet.
10. **Done (2026-12-11): D3FEND labels and exports.** Each control and fix is labelled with the D3FEND 1.6.0 technique it implements, with "counters ATT&CK Y" only where D3FEND's own mapping agrees. The run fix plan and the assessment's remediation view export a hashed JSON proof pack (per run or per proven fix) and issue text as Markdown or Jira CSV, one per proven fix or gap; download only.
