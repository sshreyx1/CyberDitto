# Deploying CyberDitto

![Architecture](images/architecture.svg)

CyberDitto has four parts:

1. **The console**: Next.js.
2. **The control plane**: one Go binary that runs as the API, the job worker, or both.
3. **PostgreSQL**: the source of truth, and the job queue.
4. **The lab**: labd with QEMU/KVM. This is where twins are built and attacked.

The first three run anywhere containers run. **The lab needs hardware virtualisation (`/dev/kvm`)**. Most PaaS hosts, Render and Vercel included, do not offer it. Wherever the rest runs, the lab runs on a machine you control.

Pick a target:

| Target | Good for | Lab |
|---|---|---|
| Docker Compose, one machine ([self-host.md](self-host.md)) | Most installs: simplest, one box | Same machine (`--profile lab`) |
| Kubernetes, minikube ([below](#kubernetes-and-minikube)) | Practising the production shape on a laptop | Fake provider, or the lab component with KVM |
| Kubernetes, a real cluster | Teams already on Kubernetes | A KVM node pool, or a separate lab host |
| **Free: your own machine, reached privately** ([below](#free-hosting)) | Every feature at no cost; nothing public | Same machine |
| Render + Vercel ([below](#render-and-vercel)) | A hosted control plane with little operations work | A separate KVM host, over a private tunnel or mTLS |

## What scales, and how failures are handled

- **API (`CD_ROLE=api`)** is stateless. Run 2 or more behind any load balancer. Each replica answers `/readyz` only while it can reach Postgres, so the balancer routes around a sick replica. Live event streams reconnect to another replica and resume from the last event they saw.
- **Worker (`CD_ROLE=worker`)** claims twin builds and attack runs from the `jobs` table. It uses `FOR UPDATE SKIP LOCKED`, so workers never take the same job and no coordinator is needed. A claim is a 90-second lease that the worker renews every 30 seconds.
  - **If a worker dies**, its lease expires and another worker recovers the job. A recovered attack run is **never re-run**: its twin is reverted and the run is marked aborted. A twin that had started building is marked failed.
- **The kill switch** works from any API replica. It flags the job, and the worker holding it stops at its next renewal and reverts the twin.
- **Deploys** send SIGTERM. The API drains open requests. The worker stops claiming, gives running jobs `CD_WORKER_GRACE_SECONDS` to finish, then stops them and reverts. Give the platform a shutdown timeout longer than that grace period plus a few minutes for the revert. The Kubernetes manifests give jobs 300 s, enough for a run in flight to finish, and the pod 480 s. Render allows at most 300 s, so `render.yaml` keeps 60 s: a deploy there can stop a long run, which is then marked aborted and its twin reverted.
- **Postgres** is the single point of truth. Use a managed one with backups and failover.
- **The lab** is one labd per KVM host. Twins at once are capped by `LABD_MAX_RUNNING`, and each twin needs about 4 GB of RAM. If the lab is down, every run fails preflight and nothing executes.

Background: [ADR 0019](adr/0019-durable-jobs-and-scale-out.md).

## Hosting online: what the service can and cannot reach

A hosted control plane reaches a lab only with the lab owner's say-so. It never reaches anyone's real PC.

**The real PC.** The service cannot connect to it at all. The only link is the collector, which the PC's owner runs by hand. It reads settings (read-only), uploads one snapshot with an upload-only token, and exits. Nothing is installed or left listening.

**The lab host.** The service can reach it only if the host's owner does all of this:
- installs labd,
- gives the service the lab token,
- lets it in: a client certificate (mTLS) or membership of the same private tunnel,
- pins the service's job-signing key (`LABD_JOB_PUBLIC_KEY`).

Each of those is a grant the owner can take back at any time. Rotate the token, revoke the certificate, drop the tunnel member, or stop labd, and access ends at once.

**What a granted service can do on the lab host.** Only what labd's API offers, for twins labd created itself:
- create, start, stop, revert or delete a twin built from the golden image under `/lab`,
- send it Ed25519-signed test jobs, which run inside the twin.

There is no call to run a command on the host, read host files, or touch any other VM. labd runs exactly three programs (`qemu-img`, `swtpm`, `qemu-system-x86_64`), and twin IDs must be UUIDs, so no path can leave the twins folder. Twins have no network route anywhere.

**Who can start an attack.** Inside the app:
- only someone with the approver capability can start a run,
- preflight checks the twin's isolation first and fails closed,
- the same approvers can press the kill switch at any time,
- every action goes into the hash-chained audit log.

**Limit today.** A grant is standing, not per run: once the lab trusts the service, the service's approvers can start runs without asking the lab owner again. That is fine when the same team runs both. If the lab belongs to someone else, add per-run consent on the lab side; it is not built yet.

## Security checklist for any deployment

- **`CD_ENV=prod`.** It is the default when unset. You get `__Host-` Secure cookies, HSTS, and a setup code for the first account.
- **`CD_SNAPSHOT_KEYS`.** Required outside `CD_ENV=dev`/`test`: the API and worker refuse to start without it. See [Snapshot encryption key](#snapshot-encryption-key).
- **`CD_SETUP_TOKEN`.** Set it to a long random value whenever more than one API replica runs. It stops whoever reaches a fresh install first from claiming the owner account. With one replica and no token, a one-time code is printed to the API log.
- **The app connects as `cyberditto_app`, never as the database owner.** The API refuses to start if its role is a superuser, has `BYPASSRLS`, or owns the tables, because row-level security would not apply.
- **Database TLS.** Use `sslmode=verify-full` with a managed Postgres; `require` at the least.
- **`CD_TRUSTED_PROXIES`.** Set it to your load balancer's addresses only. Otherwise clients can forge `X-Forwarded-For`.
- **The lab link.** Use https with a client certificate (`LABD_TLS_CERT`, `LABD_TLS_KEY`, `LABD_TLS_CLIENT_CA` on labd; `CD_LAB_CA_FILE`, `CD_LAB_CLIENT_CERT_FILE`, `CD_LAB_CLIENT_KEY_FILE` on the control plane), or a private tunnel (WireGuard or Tailscale). The control plane refuses plain http to a public address.
- **Pin the job-signing key on labd.** Set `LABD_JOB_PUBLIC_KEY`, so a stolen lab token cannot create twins that trust a different key.
- **Secrets.** Every value marked `CHANGE_ME` must be replaced. The binaries refuse the placeholders.
- **Images.** Pin images by version or digest, and verify releases ([releases.md](releases.md)).

## Snapshot encryption key

Snapshots are encrypted at rest ([ADR 0021](adr/0021-snapshot-encryption-at-rest.md)). Each one has its own data key, wrapped by a key-encryption key that you supply.

- **Make a key:** `echo "k1:$(openssl rand -base64 32)"`. Set it as `CD_SNAPSHOT_KEYS` on the API, the worker and the migrate step. Or put the same text in a file, a mounted secret, and set `CD_SNAPSHOT_KEYS_FILE` to its path. `scripts/k8s-local.sh` generates one for minikube.
- **Format:** comma-separated `id:base64` entries, each 32 random bytes. The **first** entry encrypts new snapshots; every entry can decrypt.
- **Without a key** the API stops at start unless `CD_ENV` is `dev` or `test`. In dev and test, new snapshots are stored unencrypted and a warning is logged once at start.
- **Existing snapshots** are encrypted by `cyberditto-migrate encrypt-snapshots`. `selfhost.yml`, the Kubernetes migrate Job and Render's pre-deploy step run it after every migration. It only touches plaintext rows, in batches (`CD_SNAPSHOT_BATCH`, default 100), so it is safe to run again. During a rolling upgrade from a release without encryption, old pods still running read encrypted rows as empty until they are replaced, so upgrade during a quiet moment.
- **Rotate:**
  1. Put a new key first and keep the old one after it: `CD_SNAPSHOT_KEYS=k2:<new>,k1:<old>`.
  2. Roll out the API and worker. New snapshots now use `k2`.
  3. Run `cyberditto-migrate rewrap-snapshots` with the same keys, as the database owner (`CD_DATABASE_URL`). It re-wraps every data key under `k2`; the documents themselves are not re-encrypted.
  4. Remove `k1` and roll out again.

  If a key may have leaked, rotate at once, and treat old backups as readable by whoever holds it.
- **Back the key up separately from the database.** Keep it in your password manager or secret store, not next to the dumps. A dump without the key cannot be read, which is the point. **If you lose every copy of the key, the encrypted snapshots are gone.** Restoring a backup needs every key id that its rows still use.
- **Migrating down** past migration 0017 refuses while encrypted rows exist. Run `cyberditto-migrate decrypt-snapshots` with the keys first.

## Free hosting

Researched December 2026; nothing is deployed. The full comparison and reasoning are in [ADR 0020](adr/0020-free-hosting-and-local-model.md).

No free cloud tier can run the lab: twins need an x86 machine with KVM and about 8 GB of RAM. The free way to keep **every** feature is to run the whole stack on your own machine and reach it privately:

1. **Run it:** `task k8s:up` (minikube) or the self-host compose file.
2. **Reach it, invite-only (recommended):** install Tailscale (free for 6 users) on the machine and on each device that should get in. Then run `tailscale serve --https=443 https+insecure://localhost:443`. The console is at `https://<machine>.<tailnet>.ts.net`, reachable only from your tailnet: no domain, no router ports, nothing public. Add that name as a host on the Ingress (or as `CD_SITE_ADDRESS` with compose), and its origin to `CD_ALLOWED_ORIGINS`.
3. **Or public, behind an identity check:** use Cloudflare Tunnel (`cloudflared`, outbound-only, so no open ports) plus a Cloudflare Access policy (free for 50 users) that requires an email code or SSO before anything reaches CyberDitto. This needs a domain on Cloudflare (the one cost).
4. **For showing people:** deploy `apps/web` to Vercel Hobby and share `/demo`. It is the real console on mocked data, with no backend, no data and no lab.

Never expose labd, Postgres or Ollama themselves. Only the console goes out, and only through one of the routes above.

**Ditto Copilot:** keep Ollama on the same machine. Free hosted LLM APIs would receive your findings, and free tiers often allow the provider to use them. Without a model the Copilot still answers, from cited templates.

**Memory:** a twin (about 4 GB), minikube (about 3 GB) and a loaded model (about 3 GB) together need more than Docker's default share. Docker Desktop on WSL2 gets half your RAM unless `%USERPROFILE%\.wslconfig` says otherwise, for example:

```ini
[wsl2]
memory=11GB
```

Then run `wsl --shutdown` and restart Docker Desktop.

## Render and Vercel

This is the hosted option. It is not one click, because of the lab and the cookie rules.

### 1. A domain you control (required)

The console and the API must be **the same site**. The session cookie is `__Host-`, `SameSite=Lax`, and browsers will not send it from `your-app.vercel.app` to `your-api.onrender.com`. Use one registrable domain:

- `app.example.com` → Vercel (console)
- `api.example.com` → Render (API)

### 2. Render: API, worker, Postgres

1. Push the repo to GitHub, then in Render choose **New → Blueprint** and select it. `render.yaml` creates:
   - `cyberditto-db`: Postgres, private network only.
   - `cyberditto-api`: two instances, health check `/readyz`. Migrations run as the pre-deploy step.
   - `cyberditto-worker`: a background worker.
2. **Before the first deploy**, check that Render's database user may create roles (`\du` in a Render shell). The migrations create the restricted `cyberditto_app` role. If it cannot, use a Postgres provider that allows it.
3. Set `CD_ALLOWED_ORIGINS=https://app.example.com` on the API.
4. Add the custom domain `api.example.com` to `cyberditto-api`.
5. Read the generated `CD_SETUP_TOKEN` from the API's environment. You will type it once, on the setup page.
   Enter `CD_SNAPSHOT_KEYS` when the Blueprint asks (`k1:` followed by the output of `openssl rand -base64 32`). The worker reads it from the API. Keep a copy outside Render ([snapshot encryption key](#snapshot-encryption-key)).
6. For real twins, see [step 4](#4-the-lab-host).

### 3. Vercel: the console

1. **New Project** → import the repo, and set the root directory to `apps/web`. `apps/web/vercel.json` sets up the pnpm workspace build.
2. Add the environment variable `NEXT_PUBLIC_API_URL=https://api.example.com`. It is baked in at build time.
3. Add the domain `app.example.com`.
4. Open `https://app.example.com/setup` and create the owner account with the setup code.

### 4. The lab host

Use any Linux machine with KVM: a bare-metal or nested-virtualisation cloud VM, or a spare PC. Run the lab compose file there ([lab.md](lab.md)), then connect it:

- **Tunnel (simplest).** Put the lab host and the Render services on one Tailscale or WireGuard network. Set `CD_LAB_URL=http://lab-host.your-tailnet.ts.net:7070`. Tunnel names and 100.64/10 addresses are allowed over http, because the tunnel encrypts.
- **mTLS.** Give labd a server certificate and a client CA (`LABD_TLS_*`). Set `CD_LAB_URL=https://lab.example.com:7070`. Upload the CA, client certificate and key to Render as Secret Files, and point `CD_LAB_CA_FILE`, `CD_LAB_CLIENT_CERT_FILE` and `CD_LAB_CLIENT_KEY_FILE` at them. Allow port 7070 only from Render's outbound IPs.

On both API and worker:
- Set `CD_LAB_PROVIDER=qemu` and `CD_LAB_TOKEN`.
- Upload one `lab-signing.key` as a Secret File (`/etc/secrets/lab-signing.key`). Every instance must sign with the same key.

Put its public key in labd's `LABD_JOB_PUBLIC_KEY`.

**Ditto Copilot's local model** (Ollama) needs a GPU or a large CPU instance, and Render has no GPUs. Leave `CD_AI_ENABLED=false` (the template answers still work), or run Ollama on the lab host and reach it over the tunnel with `CD_AI_ALLOW_REMOTE_LLM=true`.

## Kubernetes and minikube

**Status (2026-12-09):** run end to end on minikube v1.39 (Kubernetes 1.37, Cilium, docker driver on Windows/WSL2) with the real lab and Ollama outside the cluster. Verified there:
- Restricted Pod Security is enforced: a privileged pod is rejected.
- The migrate Job runs, then the setup gate holds: 403 without the setup code, 201 with it, 409 after.
- Sign-in works through the ingress with a `__Host-` session cookie.
- A real twin builds and is attacked through the external lab, with labd pinned to the control plane's job key.
- Deleting an API pod mid-build: 30 of 30 console requests during the replacement succeeded.
- Default-deny holds: an unlabelled pod cannot reach Postgres, the API, the lab, the model or the internet. API and worker pods reach exactly Postgres, the lab and the model.
- The HPA reads live CPU from metrics-server.

Where Kubernetes fits:
- **Locally (minikube):** to practise the multi-replica shape: several API pods, workers, rolling updates, killing pods to watch recovery.
- **Online:** on a managed cluster (GKE, EKS, AKS, DigitalOcean and others) instead of Render. The control plane runs anywhere. The lab needs nodes with `/dev/kvm` (nested-virtualisation or bare-metal node pools), or stays on its own host.
- **Render and Vercel** do not use these files. They have their own configs (`render.yaml`, `apps/web/vercel.json`).

`deploy/k8s/` is a Kustomize tree:

- `base/`: namespace under the `restricted` Pod Security Standard; API (2 replicas, HPA 2-6, PDB); worker (PDB, 480 s termination grace); web; a Postgres StatefulSet; the migrate Job; a single-origin Ingress with buffering off for event streams; default-deny NetworkPolicies.
- `overlays/minikube/`: locally built images, the real lab and Ollama on the host reached through selector-less Services (`lab`, `ollama`), host `cyberditto.localhost`.
- `overlays/production/`: release images, managed Postgres (the in-cluster one is removed), cert-manager TLS, and the lab component.
- `components/lab/`: labd as a StatefulSet in its own `baseline` namespace, on KVM nodes (`devices.kubevirt.io/kvm`), with no egress. Only API and worker pods can reach it.

### On minikube

One-time: install minikube, then

```sh
minikube start --cpus 4 --memory 3200 --cni cilium
minikube addons enable ingress
minikube addons enable metrics-server
task lab:up        # the lab, as for compose (needs the golden image from task lab:golden)
```

Then `task k8s:up` (`scripts/k8s-local.sh up`). It:
1. creates the lab signing key and `deploy/k8s/base/secrets.env` with random passwords and a snapshot encryption key (both gitignored);
2. restarts labd pinned to that key, and attaches labd (192.168.49.50) and Ollama (192.168.49.51) to minikube's network;
3. builds and loads the images, applies the overlay, waits for the migrate Job and the rollouts;
4. port-forwards the ingress to `https://cyberditto.localhost` (self-signed: accept it once) and prints the one-time setup code.
5. starts the scan helper on this PC (`bin/scan-helper.exe`), so **Scan this PC** works in one click: the API runs in a Linux container and can't raise a Windows prompt, so it queues the scan and the helper, which only makes outbound calls to the loopback API with `CD_SCAN_HELPER_KEY`, runs the collector through the elevation prompt and posts the snapshot back. `task k8s:helper` (`scripts/k8s-local.sh helper`) restarts it.

`task k8s:status`, `task k8s:open` (after a reboot), `task k8s:reset` (fresh database) and `task k8s:down` do what they say.

Two workarounds are specific to minikube on WSL2, and both live only in the minikube overlay and script:
- **Probes run inside the containers.** Cilium falls back to legacy host routing on WSL2's kernel and labels the kubelet's probe traffic as "world", which default-deny drops. Real clusters keep the base's HTTP probes.
- **Pod traffic to the lab and model is SNATed on the node.** Cilium finds no egress device there and installs no masquerade rule. The script adds exactly two rules, pod → 192.168.49.50 and pod → 192.168.49.51, and nothing broader.

**Memory:** minikube takes about 3 GB, a twin about 4 GB and a loaded model about 3 GB. With Docker's default WSL share (half of RAM), run twins and the Copilot's model one at a time, or raise `memory=` in `%USERPROFILE%\.wslconfig`. The minikube overlay helps: the model loads only when asked (`CD_AI_WARM=false`) and is released 5 minutes after the last answer (`CD_AI_KEEP_ALIVE_MINUTES=5`).

**Render does not run Kubernetes manifests.** To deploy what you tested on minikube to a real cluster, use `overlays/production`. For Render, use `render.yaml`.
