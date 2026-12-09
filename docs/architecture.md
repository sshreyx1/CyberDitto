# Architecture overview

![Architecture](images/architecture.svg)

![One PC, start to finish](images/flow.gif)

`docs/MASTER_PLAN.md §5` holds the full design. This page is the current shape.

## Components

| Component | What it is | Scales by |
|---|---|---|
| `apps/web` | Next.js console, public site, docs and `/demo` | Replicas or a CDN (Vercel) |
| `services/api`, `CD_ROLE=api` | HTTP API: auth, RBAC, snapshots, assessments, Ditto, MCP. Stateless | Replicas behind a load balancer |
| `services/api`, `CD_ROLE=worker` | Job worker: twin builds and attack runs from the queue | Replicas; jobs are claimed with `SKIP LOCKED` |
| PostgreSQL | All state: row-level security per workspace, the `jobs` queue, events, audit chain | Managed primary and standby |
| `services/lab` (labd) | QEMU/KVM twins with Secure Boot, vTPM, no network, signed jobs | One per KVM host |
| `services/collector` | Read-only Windows scanner the user runs on their PC | n/a |
| Ollama (optional) | Local model for Ditto Copilot | Off by default |

`CD_ROLE=all` (the default) runs API and worker in one process. That is all a single machine needs.

## Request and job flow

1. The browser calls the API on the same site (cookie: `__Host-`, HttpOnly, Secure, SameSite=Lax).
2. Long work is **enqueued, not run**: `POST /twins` and `POST /emulation/runs` insert a job and return.
3. A worker claims the job under a 90-second lease, renews it every 30 seconds, and drives labd. It sends Ed25519-signed jobs over mTLS or a private tunnel.
4. Progress is written to Postgres. Any API replica streams it to the browser over SSE: it polls every 2 s, and the stream resumes from `Last-Event-ID`.
5. Results (evidence, fix proof) land in Postgres. The twin is reverted after every run.

## Failure handling

| Failure | What happens |
|---|---|
| An API replica dies | `/readyz` fails, so the load balancer stops sending traffic to it. Streams reconnect elsewhere. |
| A worker dies | The lease expires and another worker recovers the job. A run's twin is reverted and the run aborted, never re-run. A half-built twin is marked failed. |
| Kill switch on any replica | `cancel_requested` is set. The worker holding the job stops at its next renewal and reverts. |
| Deploy (SIGTERM) | The API drains. Workers stop claiming, finish within `CD_WORKER_GRACE_SECONDS`, then stop and revert. |
| Database down | Every replica reports not ready. Workers retry renewal; if a lease is lost, the job is recovered later. |
| Lab down or not isolated | Preflight fails closed: the run is recorded as not executed. |

## Code shape

Inside the Go service the design is hexagonal:
- `internal/domain`: pure rules (fidelity, scoring, policy).
- `internal/app`: use cases, plus the job worker in `app/jobs`.
- `internal/ports`: interfaces.
- `internal/adapters`: Postgres, qemulab, fake, local AI.
- `internal/transport/http`: the HTTP API.

`api/openapi.yaml` is the contract.

## Where decisions live

- Why a technology or approach was chosen: `docs/adr/`, indexed in `docs/DECISIONS.md`. Scale-out and jobs are covered in [ADR 0019](adr/0019-durable-jobs-and-scale-out.md).
- Deployment targets (Compose, Kubernetes, Render + Vercel): [deploy.md](deploy.md).
- Safety invariants that attack execution must never violate: `docs/MASTER_PLAN.md §6.4`.
- Threat model: `docs/threat-model.md`. Security review: `docs/security-assessment.md`.
