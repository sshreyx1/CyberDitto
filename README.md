<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/images/banner-light.svg">
    <img src="docs/images/banner-dark.svg" alt="CyberDitto: attack your twin, not your production" width="760">
  </picture>
</p>

<p align="center">
  <b>Scan a real Windows PC. Rebuild it as an isolated twin. Attack the twin, prove the fix, then fix the real machine.</b>
</p>

<p align="center">
  <a href="https://github.com/sshreyx1/CyberDitto/actions/workflows/ci.yml"><img alt="ci" src="https://img.shields.io/github/actions/workflow/status/sshreyx1/CyberDitto/ci.yml?branch=main&label=ci&labelColor=0d1117&color=b3ee55&logo=githubactions&logoColor=b3ee55"></a>
  <a href="https://github.com/sshreyx1/CyberDitto/actions/workflows/security.yml"><img alt="security" src="https://img.shields.io/github/actions/workflow/status/sshreyx1/CyberDitto/security.yml?branch=main&label=security&labelColor=0d1117&color=b3ee55&logo=githubactions&logoColor=b3ee55"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/sshreyx1/CyberDitto"><img alt="openssf scorecard" src="https://img.shields.io/ossf-scorecard/github.com/sshreyx1/CyberDitto?label=openssf%20scorecard&labelColor=0d1117&color=b3ee55"></a>
  <img alt="status" src="https://img.shields.io/badge/status-v2.0_release_candidate-b3ee55?labelColor=0d1117">
  <img alt="go" src="https://img.shields.io/badge/Go-1.26-b3ee55?labelColor=0d1117&logo=go&logoColor=b3ee55">
  <img alt="next" src="https://img.shields.io/badge/Next.js-16-b3ee55?labelColor=0d1117&logo=nextdotjs&logoColor=b3ee55">
  <img alt="license" src="https://img.shields.io/badge/license-all_rights_reserved-b3ee55?labelColor=0d1117">
</p>

<p align="center">
  <a href="#how-it-works">How it works</a> ·
  <a href="#architecture">Architecture</a> ·
  <a href="#safety-model">Safety</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#documentation">Docs</a>
</p>

> [!IMPORTANT]
> **Authorised use only:** on systems you own or have written permission to test. Attack tooling only ever runs inside an isolated twin, never on the machine you scanned and never on the host. See the [safety model](#safety-model).

<p align="center"><img src="docs/screenshots/overview-dark.png" alt="The CyberDitto console: five guided steps from scanning a PC to proving its fixes" width="900"></p>

## How it works

Scanners tell you what is misconfigured. CyberDitto shows what an attacker can actually do with it, on a copy of the machine, and proves each fix before it reaches the real one.

| | Step | What happens |
|:-:|---|---|
| **1** | **Collect** | A read-only collector reads about 950 security settings: policy, services, firewall, Defender, patches. Never file content or credentials. |
| **2** | **Twin** | The lab boots a copy-on-write Windows 11 VM, applies the settings that differ, re-reads them inside the VM and reports a **Fidelity Score**: matched ÷ compared. |
| **3** | **Assess** | 44 controls, each verdict backed by the observed value. Unknown is reported as unknown, never as a pass. |
| **4** | **Attack** | 549 MITRE ATT&CK tests across 127 techniques, in 13 scenarios, from a pinned Atomic Red Team catalog, run inside the twin. Pick several scenarios for one run. Each is classified **blocked**, **detected**, **logged** or **missed** from the twin's own logs. |
| **5** | **Fix** | Gaps are ranked by how the attacks used them, and the fixes are applied to the twin, never to the real machine. |
| **6** | **Re-test** | The same attacks run again on the fixed twin. Only the fixes that proved themselves go into a reversible PowerShell script for the real machine. |

**Ditto**, the assistant, explains findings and walks through fixes. It runs entirely on your machine: a small intent model trained in this repo picks the records to read, a local model through Ollama writes the answer, and every sentence cites its record. It can propose an attack run but never start one: an approver does ([ADR 0015](docs/adr/0015-local-copilot.md)).

## Architecture

<p align="center"><img src="docs/images/architecture.svg" alt="CyberDitto architecture, animated: a scan flows from the PC through the load balancer and stateless API replicas into Postgres, a worker claims the job and sends a signed job to labd, the twin is attacked inside an isolated network and reverted, while an API replica fails and traffic is routed around it" width="100%"></p>

One Go binary runs as the **API** (stateless, any number of replicas), the **worker** (claims twin builds and attack runs from a Postgres job queue under renewable leases), or both. Postgres is the single source of truth. The **lab** (labd plus QEMU/KVM) is the only place attack tooling runs, reachable only by the control plane over mutual TLS with Ed25519-signed jobs.

<details>
<summary><b>One PC, start to finish</b> (animated walkthrough)</summary>
<br>
<p align="center"><img src="docs/images/flow.gif" alt="Scan, store, enqueue, claim, build the twin, attack it, prove the fix, revert, and safe recovery if a worker dies" width="820"></p>
</details>

<details>
<summary><b>Failures, load and deployment</b></summary>
<br>

| Event | What happens |
|---|---|
| An API replica dies | The balancer stops routing to it (`/readyz`); live streams reconnect elsewhere and resume from the last event. |
| A worker dies mid-run | Its lease runs out. Another worker reverts the twin and marks the run aborted. An attack is **never re-run on its own**. |
| A deploy (SIGTERM) | The API drains. Workers stop claiming and give running jobs time to finish, then stop and revert. |
| The lab isn't isolated | Preflight fails closed: the run is recorded with the failed check, and nothing executes. |
| Load | Round-robin over healthy API replicas, autoscaled 2–6 on CPU. Workers compete for jobs with `SKIP LOCKED`, so there is no coordinator to fail. |

Run it with Docker Compose on one machine ([self-host](docs/self-host.md)), on Kubernetes or minikube (`task k8s:up`), or with the console on Vercel and the API on Render. The lab always needs a host with KVM. Free hosting that keeps every feature: your own machine reached through Tailscale or Cloudflare Tunnel + Access ([deploy guide](docs/deploy.md), [ADR 0020](docs/adr/0020-free-hosting-and-local-model.md)).
</details>

<details>
<summary><b>Control-plane modules</b></summary>
<br>

The dependency rule is enforced in CI: `domain` imports nothing internal, `app` imports `domain` and `ports`, `adapters` implement `ports`, and only `cmd/*` wires adapters in. A `fake` adapter can stand in for the hypervisor or the model anywhere, which is what makes CI and the demo possible without a lab.

```mermaid
flowchart LR
  transport["transport<br/>HTTP + SSE · MCP (read-only)"] --> app["application<br/>assets · twins · assessments · emulation<br/>gaps · remediation · reports · copilot · jobs · iam"]
  app --> domain["domain (pure Go)<br/>state machines · fidelity · scoring · policy"]
  app --> ports["ports<br/>LabProvider · AttackCatalog · LLM<br/>repositories · JobQueue"]
  adapters["adapters<br/>qemulab · fake · atomic · ollama<br/>postgres · argon2 · token"] --> ports
```
</details>

<details>
<summary><b>The scoring model</b></summary>
<br>

Every number links back to evidence:

- **Posture score:** `100 × (1 − Σ wᵢ·failᵢ / Σ wᵢ)` over controls, weighted by severity. Unknowns are excluded, not counted as passes.
- **Resilience score:** the average of `blocked = 1.0, detected = 0.6, logged = 0.25, missed = 0` over executed techniques.
- **Gap priority:** `severity × evidence × prevalence × exposure`. A failed control with a proven working attack always outranks one that was never tested.
</details>

## Safety model

CyberDitto runs real attack tooling, so these rules are code with tests that fail the build ([MASTER_PLAN §6.4](docs/MASTER_PLAN.md#64-lab-safety-invariants-non-negotiable-each-has-a-test-that-fails-the-build-if-violated)):

- The executor accepts only a **twin**: there is no code path that targets an asset or an arbitrary host.
- Isolation is **checked before every run** (internal-only network and a live egress probe), not configured once and trusted.
- `destructive` tests cannot be scheduled. The denylist is code, not a setting. Tests that reach the network or another host are never imported.
- One twin runs one attack run at a time, enforced by the database, so a run's revert can never land in the middle of another run.
- Every run needs an acknowledgement from a user with the **approver** capability, has hard time and resource limits, and has a kill switch that reverts and powers off the twin.
- The in-twin agent runs only catalog tests pinned to a verified commit and signed jobs; nothing AI-written is ever executable.

## Security

CyberDitto holds a map of its users' weaknesses, so it is built to the standard it checks for. In short:

- **Identity:** no default credentials (the first owner needs a one-time setup code), Argon2id, server-side sessions in `__Host-` HttpOnly cookies, RBAC with an `approver` capability tested route × role, sign-in limits that others cannot use to lock you out.
- **Data:** Postgres row-level security per workspace, with an app role that cannot bypass it; a hash-chained audit log.
- **Application:** deny-by-default authorisation, strict JSON, CSP, HSTS, CSRF origin checks, rate limits, no shell-string building.
- **AI:** the model is local only; tool results are treated as untrusted data; citations are checked; anything that changes state waits for a human.
- **Supply chain:** pinned Actions, SBOMs, keyless signing, `govulncheck`, CodeQL, Semgrep, gitleaks and dependency audits in CI.

Details: [threat model](docs/threat-model.md), [ASVS L2 self-assessment](docs/security-assessment.md), [disclosure policy](SECURITY.md).

## Quick start

Needs Go 1.26+, Node 24+, pnpm and Docker. The doctor checks the machine (virtualisation, WSL2, `/dev/kvm`, toolchains, ports, disk, RAM), prints a fix for anything missing, and with `-Fix` sets up the repo: `.env` with fresh random secrets, commit hooks, Postgres and migrations.

```powershell
./scripts/doctor.ps1 -Fix        # Linux, macOS, WSL: scripts/doctor.sh --fix
pnpm install
task dev                         # API on :8080, console on :3000
```

Open the console and create the owner account. Home then walks you through the five steps.

> [!NOTE]
> **The one-time setup code.** Until an owner exists, anyone who reaches a new install could claim it. So on any install that isn't `localhost`, creating the first account needs a setup code: the value of `CD_SETUP_TOKEN`, or, if that's unset, a random code the API writes to its log at start. It works once; after the owner exists, setup is closed for good. Locally (`task dev`) no code is asked for. `task k8s:status` prints the minikube install's code.

The collector also runs on its own:

```powershell
cd services/collector
go run ./cmd/collector --dry-run                                   # shows exactly what would be read
go run ./cmd/collector --consent --pseudonymise --output snapshot.json
```

| Want | Do |
|---|---|
| Real twins | A Windows 11 evaluation image (downloaded only with `-AcceptWindowsEvaluation`), about 25 GB of disk and 8 GB of RAM: `./scripts/doctor.ps1 -Fix -Lab -AcceptWindowsEvaluation`, `task lab:golden`, `task lab:up`. See [docs/lab.md](docs/lab.md). |
| Written answers from Ditto | `-Fix` pulls `qwen3:4b-instruct-2507-q4_K_M` into a local Ollama; set `CD_AI_ENABLED=true` ([docs/copilot.md](docs/copilot.md)). Without it, Ditto answers from cited templates. |
| Kubernetes | `task k8s:up` runs the whole stack on minikube against the real lab ([docs/deploy.md](docs/deploy.md)). |
| The same checks as CI | `task lint test` |

## Tech stack

| Layer | Choice |
|---|---|
| Control plane | Go 1.26, `net/http`, `log/slog`, OpenAPI 3.1 |
| Data and jobs | PostgreSQL 18 with `pgx`, `sqlc` and `goose`; row-level security; a `SKIP LOCKED` job queue with leases; server-sent events |
| Console and site | Next.js 16 (App Router, Turbopack), React 19, TypeScript, Tailwind v4, Radix |
| Lab | QEMU/KVM with Secure Boot and a virtual TPM, run by a key-less lab daemon in a container (works on Windows Home through WSL2) |
| Attacks | Atomic Red Team (549 Windows tests, 127 techniques), pinned to a commit and verified by SHA-256 |
| AI | A self-trained intent router in pure Go, a local model through Ollama, and a read-only MCP server |
| Deploy | Docker Compose, Kubernetes (Kustomize), Render and Vercel configs |

## Repository layout

```text
apps/web/             Next.js console, website and offline demo
services/api/         Go control plane: domain, app, ports, adapters, transport
services/collector/   Read-only Windows configuration collector
services/lab/         Lab daemon, in-twin agent and the signed job protocol
packages/ui/          Console design system
api/                  OpenAPI 3.1 spec
deploy/               Dockerfiles, Compose stacks, Kubernetes manifests, lab image
scripts/              doctor, minikube helper, README media
docs/                 Plan, architecture, ADRs, threat model, guides, progress log
```

## Roadmap

Every phase of the plan is built, and the full loop has run on real hardware: a twin of a Windows 11 machine built in QEMU/KVM (fidelity 92.8 %), attacked with real Atomic Red Team tests inside the twin, and reverted. Next: passkeys and MFA, more compliance coverage, PDF reports, and the `v2.0.0` tag. The live log is [docs/PROGRESS.md](docs/PROGRESS.md).

<details>
<summary><b>Why a v2 exists</b></summary>
<br>

This is a ground-up rewrite of an earlier prototype that claimed CIS benchmarking, attack emulation and remediation, but shipped a scan script with hard-coded results, a JWT signed in the browser, and unauthenticated endpoints. The audit is in [MASTER_PLAN §2](docs/MASTER_PLAN.md#2-audit-of-the-v1-project-what-is-actually-in-the-zip), and it is why the security and safety sections above read the way they do.
</details>

## Documentation

| Doc | What's in it |
|---|---|
| [MASTER_PLAN](docs/MASTER_PLAN.md) | Product, architecture, security, AI and roadmap |
| [Architecture](docs/architecture.md) · [ADRs](docs/DECISIONS.md) | How it fits together and why |
| [Deploy](docs/deploy.md) · [Self-host](docs/self-host.md) · [Lab](docs/lab.md) | Running it anywhere, from one PC to Kubernetes |
| [Threat model](docs/threat-model.md) · [Security assessment](docs/security-assessment.md) | STRIDE per container, ASVS L2 findings |
| [Progress](docs/PROGRESS.md) | What is verified and what isn't |

## License

All rights reserved; see [LICENSE](LICENSE). The code is public for viewing and portfolio review only. No permission is granted to use, copy, modify or redistribute it.
