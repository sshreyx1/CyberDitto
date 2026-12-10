# Decisions log

Running index of decisions taken autonomously during the build. Full rationale and rejected alternatives live in `docs/adr/`.

| # | Decision | ADR |
|---|---|---|
| 1 | License changed to **All Rights Reserved** (owner instruction, 2026-11-10; repo stays public, code is not open source); repo-local commit identity uses GitHub no-reply address | [0001](adr/0001-license-and-repo-identity.md) |
| 2 | Go 1.26, stdlib routing, modular-monolith/hexagonal layering | [0002](adr/0002-backend-stack.md) |
| 3 | Server-side sessions + Argon2id + passkeys/TOTP, no client-signed tokens | [0003](adr/0003-auth.md) |
| 4 | PostgreSQL for state + queue (River), SSE for realtime | [0004](adr/0004-queue-and-data.md) |
| 5 | `LabProvider` port; `fake` + `hyperv` adapters; no Vagrant | [0005](adr/0005-provider-abstraction.md) |
| 6 | Atomic Red Team catalog pinned to a commit SHA; `destructive` tier hard-blocked in code | [0006](adr/0006-catalog-pinning.md) |
| 7 | LLM orchestration server-side only, config-driven model routing, approval-gated mutating tools | [0007](adr/0007-llm-routing.md) |
| 8 | No CIS text redistribution; Wazuh/Atomic/Caldera/Sigma licensing posture | [0008](adr/0008-licensing-of-dependencies.md) |
| 9 | pnpm + Turborepo + `go.work` monorepo, single `Taskfile.yml` entry point | [0009](adr/0009-monorepo-layout.md) |
| 10 | Design system in `packages/ui` (shadcn/ui + Radix); Fumadocs for docs | [0010](adr/0010-design-system-and-docs-framework.md) |
| 11 | Caldera brought into main v2.0 scope (Phase 4), not deferred to stretch (owner instruction, 2026-11-10) | [0011](adr/0011-caldera-in-scope.md) |
| 12 | Integration tests run against a real Postgres (CI service container), connecting as the non-superuser app role so RLS is actually exercised | [0012](adr/0012-integration-test-strategy.md) |
| 13 | Functionality first: console stays plain through Phase 6; a dedicated UI design phase follows before the marketing site (owner instruction, 2026-11-23) | [0013](adr/0013-functionality-before-visual-design.md) |
| 14 | Build the emulation pipeline before the real lab exists; the fake provider records `not_executed` and never simulates outcomes | [0014](adr/0014-emulation-without-a-real-lab.md) |
| 15 | Ditto Copilot runs entirely locally: self-trained intent router, deterministic read-only tools and evidence, optional local Ollama model; read-only MCP server via scoped API tokens (owner decision, supersedes 0007's provider choice) | [0015](adr/0015-local-copilot.md) |
| 16 | Console visual language: one solid violet accent (no fuchsia or gradients), monochrome primary actions, OKLCH tokens, Geist, hairlines, and an axe gate in both themes | [0016](adr/0016-console-visual-language.md) |
| 17 | Real lab on QEMU/KVM in a container driven by a key-less lab daemon (Secure Boot + vTPM, `restrict=on` networking, signed jobs); works on Windows Home via WSL2 | [0017](adr/0017-qemu-kvm-lab-provider.md) |
| 18 | Website, docs and demo in the web app: marketing route group, plain MDX docs with static search (Fumadocs install needs blocked build scripts), `/demo` as the real console on MSW with per-tab isolation, no hosted docs chatbot, no analytics yet | [0018](adr/0018-website-and-demo.md) |
| 19 | Durable Postgres job queue with leases; API and worker roles of one binary; recovery never re-runs an attack; kill switch and live events across replicas; graceful shutdown (revises 0004: no River) | [0019](adr/0019-durable-jobs-and-scale-out.md) |
| 20 | Free hosting means home hosting behind private access (Tailscale or Cloudflare Tunnel + Access); the Copilot's model stays local | [0020](adr/0020-free-hosting-and-local-model.md) |
| 21 | Snapshots encrypted at rest: AES-256-GCM per-snapshot data keys wrapped by configured KEKs (`CD_SNAPSHOT_KEYS`), row-bound associated data, rotation by re-wrapping; required outside dev/test (closes A2) | [0021](adr/0021-snapshot-encryption-at-rest.md) |
| 22 | Passkeys with go-webauthn v0.18.2 behind a port: discoverable, user-verified, no attestation, usernameless sign-in; relying party id from the console origin (`CD_WEBAUTHN_RP_ID` overrides); single-use ceremony state in Postgres keyed by challenge hash, not a signed cookie | [0022](adr/0022-passkeys.md) |
| 23 | Collector output signing: a per-machine Ed25519 key in an administrators-only ProgramData folder, a signature embedded in the snapshot over its canonical form, verified on upload (bad signature 422), key pinned per asset on first use, and a changed key flagged rather than rejected | [0023](adr/0023-collector-output-signing.md) |
| 24 | Pinned MITRE data in the console: ATT&CK 20.1 groups and D3FEND 1.6.0 labels extracted by reviewed scripts into small committed JSON files with source hashes; D3FEND labels are CyberDitto's review, and "counters ATT&CK" shows only where D3FEND's own mapping agrees; group coverage is labelled technique overlap, never emulation | [0024](adr/0024-pinned-attack-and-d3fend-data.md) |
| 25 | Pinned SigmaHQ Windows rules (r2026-07-01, Detection Rule License 1.1) replayed by a built-in evaluator on each test's own twin events; author, link and licence kept with every match | [0025](adr/0025-sigma-detection-rules.md) |
| 26 | Scheduled read-only scans per machine (same queue as "Scan this PC"); approver-signed standing authorisations, one per machine, scoped to a twin and the server-pinned proving tests of chosen proven fixes, ≤ 10 runs per day or week, ≤ 90 days, password re-checked, audited, revocable; server-started re-tests go through normal preflight and kill switch; no copilot path | [0026](adr/0026-standing-authorisations.md) |
| 27 | Kill-chain campaigns and typed facts: ordered chains of pinned curated tests where each step declares the typed facts it needs and produces; facts are regexp-extracted from the step's own evidence, validated against a strict type pattern (no spaces or shell metacharacters) and passed only as a declared `input_argument` of the next test, never spliced into a command; validated whole at import and on load, gated per step, reported on read (no migration) | [0027](adr/0027-kill-chain-campaigns-and-facts.md) |
| 28 | Baseline validation: a proposed baseline is reviewed fix templates or an uploaded declarative file (CyberDitto JSON/YAML, GPO registry.pol, audit.csv), parsed only into the lab agent's typed settings under an upload allow-list, never executed. An approver approves uploads by SHA-256, and the test is a fix-verifying run with the baseline as its fix set and the regression pack as its tests | [0028](adr/0028-baseline-validation.md) |

Also decided and already in force (not separate ADRs — carried directly from `docs/MASTER_PLAN.md §0.5.2`, §12): compliance engine order (`native` then `wazuh-sca`), Caldera deferred to stretch, analytics = Plausible/Umami, AI off by default, **no AI-attribution lines in any commit or PR for this repository, ever** (owner instruction, 2026-11-10 — see `CLAUDE.md` and `docs/MASTER_PLAN.md §12`).
