# 0019: Durable jobs, API/worker split and scale-out

- **Status:** accepted
- **Date:** 2026-12-09
- **Revises:** 0004 (River is not adopted; the queue is a small Postgres table)

## Context

Twin builds and attack runs ran as goroutines inside the API process that received the request. Live twin progress was fanned out from that process's memory. This had four consequences:

- **No scale-out.** A second API replica behind a load balancer saw none of the first replica's live events.
- **Unsafe abort.** The kill switch on replica B found no local run and treated a run still executing on replica A as orphaned. It reverted A's twin mid-test.
- **Lost work.** A restart or crash left builds half-applied and runs stuck in "running" until someone pressed abort.
- **Hard deploys.** No graceful shutdown existed, so every deploy (Render, Kubernetes rolling update) killed work in flight.

ADR 0004 planned River for this, but it was never wired in.

## Decision

**A `jobs` table (migration 0011) is the queue.**
- `twins.Create` and `emulation.Start` enqueue a row in the same request that creates the twin or run.
- Workers claim with `FOR UPDATE SKIP LOCKED` through `SECURITY DEFINER` functions (`cd_claim_job`, `cd_renew_job`, `cd_finish_job`). These functions are the only cross-workspace path. Request paths see jobs only under row-level security.

**Leases.**
- A claim holds a lease (90 s by default) that the worker renews every 30 s with a random per-process owner token. Only that token can renew or finish the lease.
- If a lease runs out, another worker may claim the job, and it is told the job was recovered.

**Recovery never repeats an attack.**
- A recovered run is finished safely: its twin is reverted and the run is marked aborted.
- A recovered build is marked failed if it had started applying the configuration. One still at "requested" is simply built.

**Cancellation goes through the queue.**
- The kill switch sets `cancel_requested`. The worker holding the lease sees it at its next renewal, stops the run, and reverts the twin. The replica that took the abort waits for that.
- With no live lease, the replica that took the abort cleans up itself.

**Roles in one binary.** `CD_ROLE` is `all` (default, one machine), `api` (HTTP only, stateless) or `worker` (jobs only, health probe on `CD_HEALTH_ADDR`).

**Graceful shutdown.**
- On SIGTERM the API drains its requests.
- The worker stops claiming and waits `CD_WORKER_GRACE_SECONDS` for jobs to finish. It then stops them, and each stopped run reverts its twin.
- If the process dies anyway, the lease recovers the job.

**Events across replicas.** A twin event stream also polls the event table every 2 s, so a browser on any replica sees a build running on any worker. Streams end after 15 minutes, and the browser reconnects and resumes from `Last-Event-ID`.

**Readiness.** `/readyz` pings the database, so load balancers and Kubernetes only send traffic to replicas that can serve it. `/healthz` stays a liveness check.

**Sign-in throttling is shared.** Failed sign-ins are counted in Postgres (`auth_failures`, migration 0012), so lockouts hold whatever the replica count. The per-address request ceiling stays in memory: it is coarse flood control, and N replicas multiplying it is acceptable.

## Consequences

- API replicas can be added and removed freely behind any load balancer (Render instances, a Kubernetes Service plus HPA, Caddy). Workers scale independently. Both survive restarts without leaving work half-done.
- The lab is still one labd per KVM host, with `LABD_MAX_RUNNING` twins at a time. More capacity means more lab hosts. The provider talks to one `CD_LAB_URL` today; a lab pool is future work.
- Unit tests that build services without a queue keep the in-process path. The queue path is covered by its own tests: worker execution, cross-replica kill switch, recovery without re-running, and a Postgres integration test of leases, recovery and isolation.

## Rejected alternatives

- **River.** It is a good library, but its schema and dependency would arrive for two job kinds whose lease and recovery rules are safety-specific (never re-run an attack). Those rules are clearer as a few lines of SQL than as library configuration.
- **Redis, NATS or Kafka.** Each adds a service to run and secure, with no measured need.
- **Postgres LISTEN/NOTIFY for events.** It is lower latency, but every replica would need a dedicated connection and reconnect logic. A 2-second poll on an indexed table is simpler and good enough for build progress.
