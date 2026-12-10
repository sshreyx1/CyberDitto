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
3. **Replay detection rules against the twin's own events** (medium). Evaluate pinned SigmaHQ rules (check the Detection Rule License first) on the events captured for each test, to say "this rule would have fired on your twin".
4. **Kill-chain campaigns** (large). Ordered chains in the pinned catalog where each step declares the facts it needs and produces (typed, validated, never free text in a command); the report shows where the chain broke and which control broke it.
5. **Attack-path view and fix ranking by chains closed** (medium, after 4).
6. **Partly done (2026-12-10): drift and undone proven fixes.** The machine page compares each scan with the one before and flags a fix the twin proved that has been undone, naming the attacks it had stopped; Home and a notification raise it. Still to do: scheduled re-collection and an automatic re-run of the fix's proving tests. Read-only re-collection on a schedule, diff against the last snapshot, and re-run a fix's proving tests under an approver-signed standing schedule when its setting regresses.
7. **Done (2026-12-11): validate a proposed baseline in the twin before rollout.** The baseline is either reviewed fix templates or an uploaded declarative file (a CyberDitto JSON or YAML baseline, a GPO `registry.pol`, or an `audit.csv`), parsed into the lab agent's typed settings only. An approver approves uploads by SHA-256. The test is a fix-verifying run whose fix set is the baseline and whose tests are the regression pack plus any chosen scenarios. The report gives each check before and after, each attack before and after, what the baseline broke, and a go / no-go verdict ([ADR 0024](adr/0024-baseline-validation.md)).
8. **Threat-actor coverage views** (small to medium), labelled as technique overlap, not actor emulation, from a pinned ATT&CK release.
9. **"Next best test" from the catalog** (medium), rule-based first; output is test IDs only, started by an approver.
10. **D3FEND labels on fixes; ticket / proof-pack export** (small).
