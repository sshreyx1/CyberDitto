# 0020: Free hosting at home behind private access; the model stays local

- **Status:** accepted (research; nothing is deployed yet)
- **Date:** 2026-12-09

## Context

The owner wants CyberDitto hosted for free with every feature:
- console,
- API and worker,
- Postgres,
- real twins on QEMU/KVM, with attacks and proven fixes,
- Ditto Copilot with a local model.

It also has to be safe enough for a security product: it holds a map of each user's weaknesses and runs attack tooling.

Free tiers checked in December 2026 (they change; re-check before relying on them):

| Need | Free option | Limit that matters |
|---|---|---|
| Twins: x86, KVM, ~8 GB RAM per twin | None in any free cloud tier | Oracle's Always Free VMs are ARM (no Windows x86 twins) and were reportedly halved to 2 OCPU / 12 GB in 2026; AMD micro is 1 GB. |
| API + worker | Render free web service | Sleeps after 15 min idle; no free background workers or pre-deploy step. |
| Postgres | Render free (expires after 30 days), Neon free (1 GB per project, scales to zero) | Workable for a demo, not for keeping data. |
| Console | Vercel Hobby | Non-commercial only. Must share a site with the API for the session cookie, which needs a domain (paid). |
| Private access to a home machine | Tailscale Personal (6 users, free), Cloudflare Tunnel + Access (50 users, free; needs a domain on Cloudflare) | Free for personal or small-team use. |
| Model for the Copilot | Ollama on your own machine | CPU is slow but works; about 3 GB of RAM while loaded. |

The deciding fact: **the lab can only run on hardware you own.** Every free arrangement that keeps twins therefore has a home machine in it, and that machine needs a safe way in.

## Decision

**Free hosting = run the whole stack on the home machine and expose it privately:**
- The stack runs on `deploy/k8s/overlays/minikube` or `deploy/compose/selfhost.yml`.
- **Default: Tailscale Serve.** Only devices invited to your tailnet can reach the console, over HTTPS on a `*.ts.net` name. No domain, no open router ports, nothing public. Free for up to 6 users.
- **If it must be public: Cloudflare Tunnel plus Cloudflare Access.** The tunnel is outbound-only, so no ports open. Access checks identity (email code or SSO) at Cloudflare's edge before a request reaches CyberDitto, and CyberDitto then asks for its own sign-in as well. This needs a domain on Cloudflare: the only cost, about one domain registration a year.
- **For showing people: `/demo` on Vercel Hobby.** It is the real console on mocked data, fully static, with no backend, no data and no lab.

**The split cloud setup is rejected for free hosting:** console on Vercel, API on free Render, database on Neon, lab at home.
- It needs a paid domain for the cookie.
- Free Render sleeps, which interrupts jobs.
- Free Render Postgres expires.
- The cloud API has to reach the home lab, which means opening a path in to the machine that runs attack tooling.
- Users' weakness data would sit on third-party free tiers.

It stays documented in `docs/deploy.md` for when paid plans are an option.

**The Copilot's model stays local (Ollama), as in ADR 0015.** Free hosted LLM APIs are faster, but they would receive each workspace's findings, and free tiers commonly allow the provider to use inputs to improve its products. That is unacceptable for this data. So:
- Ollama runs on the home machine next to the lab, reached only by the control plane, through a NetworkPolicy allowing one address and port.
- With no model, the Copilot gives cited template answers, so every feature still works.

## Consequences

- Every feature works for free, and no service is reachable from the internet. Access is invite-only (Tailscale) or identity-gated before CyberDitto (Cloudflare Access).
- The home machine must stay on, and capacity is that machine's. Running a twin (about 4 GB), the cluster (about 3 GB) and the model (about 3 GB) together needs Docker given more than WSL's default half of RAM: set `memory=` in `%USERPROFILE%\.wslconfig`.
- Moving to paid hosting later changes only where the control plane runs (`render.yaml`, or a managed cluster with `overlays/production`). The lab connects the same way.
