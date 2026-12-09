# CyberDitto

**Build a configuration-faithful digital twin of a Windows endpoint. Attack the twin, not production. Prove the fix actually works before it ever touches a real machine.**

[![ci](https://github.com/sshreyx1/CyberDitto/actions/workflows/ci.yml/badge.svg)](https://github.com/sshreyx1/CyberDitto/actions/workflows/ci.yml)
[![security](https://github.com/sshreyx1/CyberDitto/actions/workflows/security.yml/badge.svg)](https://github.com/sshreyx1/CyberDitto/actions/workflows/security.yml)
[![commit-hygiene](https://github.com/sshreyx1/CyberDitto/actions/workflows/commit-hygiene.yml/badge.svg)](https://github.com/sshreyx1/CyberDitto/actions/workflows/commit-hygiene.yml)
![status](https://img.shields.io/badge/status-v2.0%20release%20candidate-blueviolet)
![license](https://img.shields.io/badge/license-all%20rights%20reserved-lightgrey)

> **For authorised use only** — on systems you own or have explicit written permission to test. See [Safety model](#safety-model).

---

## Table of contents

- [What it does](#what-it-does)
- [Why it exists](#why-it-exists)
- [Status](#status)
- [Architecture](#architecture)
- [Security](#security)
- [Safety model](#safety-model)
- [Tech stack](#tech-stack)
- [Repository layout](#repository-layout)
- [Running it locally](#running-it-locally)
- [Roadmap](#roadmap)
- [Documentation](#documentation)
- [License](#license)

---

## What it does

CyberDitto turns one question — *"how exposed is this Windows machine, really?"* — into a closed loop instead of a one-off scan:

```
Collect → Build Twin → Assess (CIS-style) → Attack (ATT&CK) → Correlate → Remediate on Twin → Re-test → Export fix for Prod → Report
```

1. **Collect** — a signed, read-only collector snapshots a real machine's configuration (policy, services, firewall, Defender, patch level — never content or credentials).
2. **Build a twin** — that snapshot becomes an isolated VM that mirrors the real machine's *configuration*, scored with a transparent **Fidelity Score** against what it couldn't replicate.
3. **Assess** — CIS-style controls run against the twin, each failure backed by evidence, not a checkbox.
4. **Attack** — MITRE ATT&CK-mapped techniques run against the twin and are classified **blocked / detected / logged-only / missed**.
5. **Correlate** — failed controls are linked to the techniques that actually exploited them, ranked by evidence-weighted priority — not guesswork.
6. **Remediate, re-test, export** — a fix is applied to the *twin*, the same attack is re-run to prove the fix works, and only then is a reviewed script bundle exported for production. Nothing touches the real machine automatically.

**Ditto**, the assistant, sits on top to explain findings, walk through remediation and answer "why did this technique succeed?". It runs entirely on your machine: a small intent model trained in this repo picks which records to read, a local open-weights model (via Ollama) writes the prose, and every sentence cites the record it came from. It can propose an attack run but never start one; an approver does. No API key, nothing sent to a hosted model ([ADR 0015](docs/adr/0015-local-copilot.md)).

## Why it exists

This is a ground-up rewrite ("v2") of an earlier prototype. The honest audit of that prototype is in [`docs/MASTER_PLAN.md §2`](docs/MASTER_PLAN.md#2-audit-of-the-v1-project-what-is-actually-in-the-zip) — in short, it described CIS benchmarking, ATT&CK emulation, gap analysis and one-click remediation, but shipped a scan script with hardcoded `true` results, a JWT **signed in the browser** with a secret bundled to every visitor, and every API endpoint unauthenticated. Those findings are the reason this rewrite exists, and why §6 below reads the way it does.

| What v1 claimed | What v1 actually had | What v2 does about it |
|---|---|---|
| CIS benchmark automation | Hand-rolled script hardcoding `firewall.enabled = true` | Wazuh SCA / native engine, every result backed by evidence |
| Authenticated API | No-op auth middleware — every endpoint open | Deny-by-default authZ, server-side sessions, authZ-matrix tests |
| A "digital twin" | A stock 2021 Windows box plus a JSON file dropped on `C:\` | Real config replication, measured **Fidelity Score** |
| Attack emulation | Hardcoded arrays + a `setInterval` fake progress bar | Pinned Atomic Red Team catalog + Caldera, run against the twin only |
| Secure secrets | Client-signed JWT, real MACs/IPs committed to the repo | Argon2id, server-side sessions, pseudonymisation, `.gitignore`/CI secret scanning |

Full defect list, severities, and what's actually worth reusing: [`docs/MASTER_PLAN.md §2.3`](docs/MASTER_PLAN.md#23-defects-and-security-findings-all-must-be-designed-out-in-v2).

## Status

**v2.0 release candidate. Every phase of the plan is built, and the full loop has run on real hardware:** a twin of a Windows 11 machine built in QEMU/KVM, assessed, attacked with real Atomic Red Team tests inside the twin, and reverted. The live checklist is [`docs/PROGRESS.md`](docs/PROGRESS.md).

Verified on real hardware (December 2026, Windows 11 host, Docker Desktop on WSL2):

- **Golden image** — unattended Windows 11 Enterprise LTSC Evaluation build with Secure Boot and a software TPM (115 minutes, 10.8 GiB, once).
- **Twin** — built from a pseudonymised snapshot in 5.5 minutes, **Fidelity 97.06 %** (33 of 34 compared settings match; the one mismatch, the OS build, is reported along with 9 known gaps).
- **Attack run** — six discovery tests from the pinned catalog. All seven preflight checks passed, including a live in-twin probe that found every egress target unreachable. Every test really ran inside the twin; its output is kept as evidence and each was classified *missed*, which is right for a stock configuration. The twin was reverted afterwards.
- **Ditto** — grounded, cited answers from a local `qwen3:4b-instruct-2507` model on CPU, with the cited template answer as the fallback; an unsafe request was refused.
- **Self-hosting** — the container stack (Postgres, API, console, Caddy over HTTPS) from an empty volume, first-run setup, backup and restore.

What's in it:

- **Collector** — a read-only, consent-gated Go binary reading 20 Windows configuration categories. Anything it can't read is reported as *unknown* with the reason, never defaulted. Optional pseudonymisation with a local-only reverse map.
- **Twins** — QEMU/KVM lab daemon (`labd`) with a signed-job, mTLS in-guest agent, network isolation enforced outside the guest, and a measured Fidelity Score.
- **Compliance engine** — 28 controls with CyberDitto's own IDs and wording, each verdict backed by observed values, and a weighted posture score that excludes unknowns rather than counting them as passes.
- **Attack emulation** — 26 curated Atomic Red Team tests pinned to one commit and verified by SHA-256; a code-level denylist; a preflight policy engine; an abort switch that reverts the twin. Outcomes come from Defender and the twin's own logs, never invented ([ADR 0014](docs/adr/0014-emulation-without-a-real-lab.md)).
- **Gaps, remediation, reports** — failed controls ranked with the techniques they make easier; PowerShell remediation bundles that dry-run by default and can roll back; JSON, SARIF 2.1.0 and ATT&CK Navigator exports.
- **Ditto and the MCP server** — local only, cited, propose-only ([ADR 0015](docs/adr/0015-local-copilot.md)).
- **Console and website** — a designed console in light and dark, a public site with docs, and an offline demo mode.
- **Platform security** — Postgres row-level security, Argon2id, server-side sessions with idle timeout, RBAC tested route × role, CSRF and security headers, hash-chained audit log; self-assessed against OWASP ASVS L2 in [`docs/security-assessment.md`](docs/security-assessment.md).

Not done yet: passkeys/MFA, Caldera, Wazuh SCA, PDF reports, and the `v2.0.0` tag itself (signed images and binaries are produced by the release workflow when the tag is pushed).

![Console overview](docs/screenshots/overview-dark.png)

## Architecture

![CyberDitto architecture: edge, stateless API replicas, job workers, Postgres, isolated KVM lab, and how each failure is handled](docs/images/architecture.svg)

One Go binary runs as the **API** (stateless, any number of replicas behind a load balancer), the **worker** (claims twin builds and attack runs from a Postgres job queue under renewable leases), or both. Postgres is the single source of truth. The **lab** (labd + QEMU/KVM) is the only place attack tooling runs, and it is reachable only by the control plane, over mutual TLS or a private tunnel, with Ed25519-signed jobs. Full detail: [`docs/architecture.md`](docs/architecture.md), [ADR 0019](docs/adr/0019-durable-jobs-and-scale-out.md), [`docs/MASTER_PLAN.md §5`](docs/MASTER_PLAN.md#5-architecture).

### One PC, start to finish

![Scan, store, enqueue, claim, build the twin, attack it, prove the fix, revert, and safe recovery if a worker dies](docs/images/flow.gif)

### Failures and load

- **Load balancing:** round-robin over API replicas that pass `/readyz`; autoscale on CPU. Workers compete for jobs with `SKIP LOCKED`, so there is no coordinator to fail.
- **A replica dies:** the balancer routes around it, and live streams resume elsewhere from the last event.
- **A worker dies:** its lease runs out. Another worker reverts the twin and aborts the run. An attack is **never re-run** on its own.
- **Kill switch:** works from any replica, through the queue.
- **Deploys:** graceful drain, then jobs finish or are stopped and reverted.

### Deploying

Docker Compose on one machine ([`docs/self-host.md`](docs/self-host.md)), Kubernetes and minikube (`deploy/k8s`), or Render + Vercel (`render.yaml`, `apps/web/vercel.json`). The lab always needs a host with KVM. See [`docs/deploy.md`](docs/deploy.md).

### Control-plane modules

Dependency rule enforced in CI: `domain` imports nothing internal → `app` imports `domain` + `ports` → `adapters` import `ports` + `domain` → `transport` imports `app`. Nothing imports `adapters` except `cmd/*` wiring — so a `fake` adapter can stand in for a hypervisor, a compliance engine, or an LLM anywhere a real one would go, which is what makes CI and demo mode possible without any lab infrastructure.

```mermaid
flowchart TB
  subgraph transport["transport (adapters in)"]
    http["HTTP/JSON + SSE"]
    mcp["MCP server"]
    labgw["Lab gateway (mTLS, lab NIC only)"]
  end
  subgraph app["application (use cases)"]
    assets["assets / snapshots"]
    twins["twins"]
    assess["assessments"]
    emu["emulation"]
    gaps["correlation"]
    rem["remediation"]
    rep["reports"]
    copilot["copilot"]
    iam["iam + audit"]
  end
  subgraph domain["domain (pure Go, no I/O)"]
    ent["entities · state machines · scoring · policy engine"]
  end
  subgraph ports["ports (interfaces)"]
    p1["LabProvider"]
    p2["ComplianceEngine"]
    p3["TelemetrySource"]
    p4["AttackCatalog"]
    p5["LLM"]
    p6["Repository / Queue / BlobStore"]
  end
  subgraph adapters["adapters (out)"]
    a1["qemulab · fake"]
    a2["native · wazuh-sca"]
    a3["wazuh-indexer · fake"]
    a4["atomic-yaml (pinned) · caldera"]
    a5["ollama (local) · template"]
    a6["postgres+sqlc · river · s3 · localfs"]
  end
  transport --> app --> domain
  app --> ports
  adapters --> ports
```

### The scoring model

Every number the product shows is explainable and links back to evidence rows — never a black-box score:

- **Posture score** `100 × (1 − Σ wᵢ·failᵢ / Σ wᵢ)` over compliance controls, weighted by severity.
- **Resilience score** average of `blocked=1.0, detected=0.6, logged=0.25, missed=0` over executed attack techniques.
- **Gap priority** `severity(control) × evidence(success on twin) × prevalence(technique) × exposure(asset)` — a failed control with a *proven working attack* always outranks one that was never tested.

## Security

CyberDitto holds a map of its users' weaknesses and runs attack tooling — it is both a **high-value target** and a **dangerous capability**, and v1's defect list above is a permanent reminder of what happens if that's treated casually. Full STRIDE-per-container breakdown: [`docs/threat-model.md`](docs/threat-model.md); full control detail: [`docs/MASTER_PLAN.md §6`](docs/MASTER_PLAN.md#6-security-the-platform-must-be-as-hardened-as-what-it-assesses).

**Identity & access**
No default credentials: the setup wizard exists only until the first owner is created, and in production it needs a one-time setup code. Argon2id password hashing, server-side sessions (12 h absolute, 30 min idle) with no tokens ever in `localStorage`, sign-in limits per account and address that others cannot use to lock you out, a cap on concurrent password hashing, RBAC (`owner`/`admin`/`analyst`/`viewer` + an `approver` capability) checked through one policy function with authZ-matrix tests across every route × every role, and Postgres RLS on `workspace_id` as defence in depth.

**Application hardening**
Deny-by-default authorisation on every route, strict JSON decoding, a CSP on the console and `default-src 'none'` on the API, HSTS/COOP/frame-ancestors, explicit CORS allow-lists, rate limiting on auth and AI endpoints, no shell-string building (executables allow-listed, arguments strictly typed), and dependency scanning (`govulncheck`, OSV/Trivy, CodeQL, Semgrep, `gitleaks`) wired into CI.

**AI-specific controls**
The model only ever runs locally (the URL must be loopback or a compose service), so workspace data never leaves the host. Tool results it sees are delimited as untrusted data, never instructions; citations are checked against the evidence actually retrieved; and anything that changes state is only a pending approval: Ditto can propose an attack run, it cannot start one. Off by default.

**Supply chain**
GitHub Actions pinned by commit SHA, SBOM (CycloneDX via Syft) per artifact, `cosign` keyless signing, and `commit-hygiene.yml` plus a local `commit-msg` hook that reject any AI-attribution trailer in this repo's own history — a small thing, but auditability starts with the commit log being exactly what it claims to be.

Found something? See [`SECURITY.md`](SECURITY.md) for the disclosure process.

## Safety model

CyberDitto runs real attack tooling. It only ever targets an isolated lab **twin** VM or a `fake` provider in CI/demo mode — **never** the host it runs on, **never** a production asset. These are non-negotiable, each backed by a test that fails the build if violated (full list: [`docs/MASTER_PLAN.md §6.4`](docs/MASTER_PLAN.md#64-lab-safety-invariants-non-negotiable-each-has-a-test-that-fails-the-build-if-violated)):

- The executor has no code path that accepts anything other than a `TWIN` record — not an `ASSET`, not an arbitrary host.
- Lab isolation is verified **before every run** (internal-only network, egress probe), not just configured once and trusted.
- `risk_tier=destructive` tests cannot be scheduled — the denylist is code, not a config flag.
- Every run requires a recorded authorisation acknowledgement from a user with `approver` capability, has hard wall-clock/resource limits, and a kill switch that reverts and powers off the twin.
- The twin agent executes only catalog-signed tests or signed remediation plans — never arbitrary code — against a catalog pinned to a verified commit SHA.
- AI-generated tests or scripts are always `draft` and never auto-executable.

**For authorised use only** — on systems you own or have explicit written permission to test.

## Tech stack

| Layer | Choice |
|---|---|
| Backend | Go 1.26, stdlib `net/http`, `log/slog`, OpenAPI 3.1 as the source of truth |
| Data | PostgreSQL with `pgx` + `sqlc`, `goose` migrations, RLS on every workspace-scoped table |
| Jobs / realtime | River (Postgres-backed queue), Server-Sent Events for live run/build streams |
| Frontend | Next.js (App Router, Turbopack), React 19, TypeScript (strict), Tailwind v4, shadcn/ui + Radix |
| Lab / virtualization | `LabProvider` port: QEMU/KVM with UEFI Secure Boot and a virtual TPM, run by a key-less lab daemon in a container (works on Windows Home via WSL2), plus a `fake` adapter for CI/demo |
| Compliance | `ComplianceEngine` port — a `native` engine plus Wazuh SCA for CIS-style coverage |
| Attack emulation | Atomic Red Team (pinned commit SHA) and MITRE Caldera, both behind one preflight/risk-tier pipeline |
| Telemetry | Sysmon + Wazuh agent/indexer |
| AI | A self-trained intent router (pure Go), a local model through Ollama, and a read-only `cyberditto-mcp` MCP server |
| Monorepo | pnpm workspaces + Turborepo, Go modules via `go.work` |

## Repository layout

```
├── api/              OpenAPI 3.1 spec — source of truth for server + client codegen
├── apps/web/          Next.js console + marketing site
├── services/api/      Go control-plane binary (domain / app / ports / adapters / transport)
├── services/collector/ Read-only Windows configuration collector
├── services/lab/       Lab daemon, twin agent and the signed job protocol
├── packages/ui/        Console design system
├── deploy/compose/     Local dev stack (Postgres, optional local model, the lab)
├── deploy/lab/         Lab image and the unattended Windows golden-image build
├── scripts/            doctor: checks and prepares a machine
├── docs/
│   ├── MASTER_PLAN.md  Full build plan: product, architecture, security, roadmap
│   ├── architecture.md Short orientation pointer into MASTER_PLAN §5
│   ├── threat-model.md STRIDE-per-container threat model
│   ├── adr/             Architecture decision records
│   └── PROGRESS.md      Live phase-by-phase build log
└── SECURITY.md         Vulnerability disclosure process
```

## Running it locally

Requires Go 1.26+, Node 24+, pnpm and Docker. Start with the doctor: it checks everything (CPU virtualisation, WSL2, Docker access to `/dev/kvm`, toolchains, reserved ports, disk, RAM), prints the fix for anything missing, and with `-Fix` does the repo-local setup: `.env` with fresh random secrets, commit hooks, Postgres and migrations.

```powershell
./scripts/doctor.ps1 -Fix            # Linux, macOS, WSL: scripts/doctor.sh --fix
pnpm install
task dev
```

`task dev` runs the Go API (`:8080`) and the Next.js console (`:3000`). Open the console and create the owner account. The home page then walks you through five steps: **Scan this PC** (one Windows approval prompt) or get a one-line command for another machine, build the twin, see what's weak, attack the twin and prove the fixes work, and download the fix script. The collector also runs on its own:

```powershell
cd services/collector
go run ./cmd/collector --dry-run                                   # shows exactly what would be read
go run ./cmd/collector --consent --pseudonymise --output snapshot.json
``` `task lint test` runs the same checks as CI; see [`Taskfile.yml`](Taskfile.yml).

**Real twins** need the lab: a Windows 11 evaluation image (downloaded from Microsoft only when you pass `-AcceptWindowsEvaluation`), about 25 GB of disk and 8 GB of RAM. [`docs/lab.md`](docs/lab.md) walks through it; the short version is `./scripts/doctor.ps1 -Fix -Lab -AcceptWindowsEvaluation`, `task lab:golden`, `task lab:up`, then `CD_LAB_PROVIDER=qemu` in `.env`.

**Ditto**, the assistant, needs nothing extra; it answers from templates with no model. For written answers, `-Fix` also starts a local model server and pulls `qwen3:4b-instruct-2507-q4_K_M`; then set `CD_AI_ENABLED=true` ([`docs/copilot.md`](docs/copilot.md)).

## Roadmap

| Phase | Focus | State |
|---|---|---|
| 0 | Foundations, repo hygiene, CI, ADRs | ✅ done |
| 1 | Walking skeleton — auth, RBAC, audit log, fake lab provider, console shell | ✅ done |
| 2 | Real collector + QEMU/KVM twin provider, Fidelity Score | ✅ done, verified on hardware |
| 3 | Configuration assessment engine | ✅ native engine done; Wazuh SCA deferred |
| 4 | Attack emulation — Atomic Red Team, ATT&CK heatmap | ✅ done, real execution in twins; Caldera deferred |
| 5 | Gap correlation, remediation, re-test loop, reports | ✅ done; PDF reports deferred |
| 6 | Ditto, the local assistant, + MCP server | ✅ done |
| 6.5 | Console UI design system and visual pass | ✅ done |
| 7 | Public website, docs, demo mode | ✅ done |
| 8 | Self pen-test, signed releases, `v2.0.0` | ✅ hardening and release pipeline done; tag pending |

Full acceptance criteria per phase: [`docs/MASTER_PLAN.md §10`](docs/MASTER_PLAN.md#10-roadmap-phases-tasks-acceptance-criteria).

## Documentation

| Doc | What's in it |
|---|---|
| [`docs/MASTER_PLAN.md`](docs/MASTER_PLAN.md) | The whole plan — product, architecture, security, AI layer, roadmap |
| [`docs/architecture.md`](docs/architecture.md) | Short pointer into the plan's architecture section |
| [`docs/threat-model.md`](docs/threat-model.md) | STRIDE threat model per container |
| [`docs/adr/`](docs/adr) | Architecture decision records, indexed in [`docs/DECISIONS.md`](docs/DECISIONS.md) |
| [`docs/self-host.md`](docs/self-host.md) | Running CyberDitto on your own server, with [backup](docs/backup-restore.md) and [upgrade](docs/upgrade.md) guides |
| [`docs/lab.md`](docs/lab.md) | Setting up the QEMU/KVM lab |
| [`docs/security-assessment.md`](docs/security-assessment.md) | ASVS L2 self-assessment, findings and accepted risks |
| [`docs/releases.md`](docs/releases.md) | Verifying signed images and binaries |
| [`docs/PROGRESS.md`](docs/PROGRESS.md) | Live, honest build log — what's verified, what isn't |
| [`SECURITY.md`](SECURITY.md) | Vulnerability disclosure process |

## License

All rights reserved — see [`LICENSE`](LICENSE). This code is published publicly for viewing and portfolio-review purposes only; no permission is granted to use, copy, modify, or redistribute it.
