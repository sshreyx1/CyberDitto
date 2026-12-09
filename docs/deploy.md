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
| Render + Vercel ([below](#render-and-vercel)) | A hosted control plane with little operations work | A separate KVM host, over a private tunnel or mTLS |

## What scales, and how failures are handled

- **API (`CD_ROLE=api`)** is stateless. Run 2 or more behind any load balancer. Each replica answers `/readyz` only while it can reach Postgres, so the balancer routes around a sick replica. Live event streams reconnect to another replica and resume from the last event they saw.
- **Worker (`CD_ROLE=worker`)** claims twin builds and attack runs from the `jobs` table. It uses `FOR UPDATE SKIP LOCKED`, so workers never take the same job and no coordinator is needed. A claim is a 90-second lease that the worker renews every 30 seconds.
  - **If a worker dies**, its lease expires and another worker recovers the job. A recovered attack run is **never re-run**: its twin is reverted and the run is marked aborted. A twin that had started building is marked failed.
- **The kill switch** works from any API replica. It flags the job, and the worker holding it stops at its next renewal and reverts the twin.
- **Deploys** send SIGTERM. The API drains open requests. The worker stops claiming, gives running jobs `CD_WORKER_GRACE_SECONDS` to finish, then stops them and reverts. Give the platform a shutdown timeout longer than that grace period plus a few minutes for the revert. The Kubernetes manifests use 240 s.
- **Postgres** is the single point of truth. Use a managed one with backups and failover.
- **The lab** is one labd per KVM host. Twins at once are capped by `LABD_MAX_RUNNING`, and each twin needs about 4 GB of RAM. If the lab is down, every run fails preflight and nothing executes.

Background: [ADR 0019](adr/0019-durable-jobs-and-scale-out.md).

## Security checklist for any deployment

- **`CD_ENV=prod`.** It is the default when unset. You get `__Host-` Secure cookies, HSTS, and a setup code for the first account.
- **`CD_SETUP_TOKEN`.** Set it to a long random value whenever more than one API replica runs. It stops whoever reaches a fresh install first from claiming the owner account. With one replica and no token, a one-time code is printed to the API log.
- **The app connects as `cyberditto_app`, never as the database owner.** The API refuses to start if its role is a superuser, has `BYPASSRLS`, or owns the tables, because row-level security would not apply.
- **Database TLS.** Use `sslmode=verify-full` with a managed Postgres; `require` at the least.
- **`CD_TRUSTED_PROXIES`.** Set it to your load balancer's addresses only. Otherwise clients can forge `X-Forwarded-For`.
- **The lab link.** Use https with a client certificate (`LABD_TLS_CERT`, `LABD_TLS_KEY`, `LABD_TLS_CLIENT_CA` on labd; `CD_LAB_CA_FILE`, `CD_LAB_CLIENT_CERT_FILE`, `CD_LAB_CLIENT_KEY_FILE` on the control plane), or a private tunnel (WireGuard or Tailscale). The control plane refuses plain http to a public address.
- **Pin the job-signing key on labd.** Set `LABD_JOB_PUBLIC_KEY`, so a stolen lab token cannot create twins that trust a different key.
- **Secrets.** Every value marked `CHANGE_ME` must be replaced. The binaries refuse the placeholders.
- **Images.** Pin images by version or digest, and verify releases ([releases.md](releases.md)).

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

`deploy/k8s/` is a Kustomize tree:

- `base/`: namespace under the `restricted` Pod Security Standard; API (2 replicas, HPA 2-6, PDB); worker (PDB, 240 s termination grace); web; a Postgres StatefulSet; the migrate Job; a single-origin Ingress with buffering off for event streams; default-deny NetworkPolicies.
- `overlays/minikube/`: locally built images, one replica each, host `cyberditto.local`.
- `overlays/production/`: release images, managed Postgres (the in-cluster one is removed), cert-manager TLS, and the lab component.
- `components/lab/`: labd as a StatefulSet in its own `baseline` namespace, on KVM nodes (`devices.kubevirt.io/kvm`), with no egress. Only API and worker pods can reach it.

On minikube:

```sh
minikube start --cpus 4 --memory 8g
minikube addons enable ingress
minikube image build -t cyberditto-api:dev -f deploy/docker/api.Dockerfile .
minikube image build -t cyberditto-web:dev -f deploy/docker/web.Dockerfile .
cp deploy/k8s/base/secrets.env.example deploy/k8s/base/secrets.env   # replace every CHANGE_ME
kubectl apply -k deploy/k8s/overlays/minikube
kubectl -n cyberditto get pods -w
```

Then:
1. Map `cyberditto.local` to `minikube ip` in your hosts file.
2. Open `https://cyberditto.local/setup` (the ingress addon's certificate is self-signed).
3. Enter `CD_SETUP_TOKEN` from `secrets.env`.

On minikube the lab is the fake provider: twins are recorded, never booted. Real twins on Kubernetes need nodes that expose `/dev/kvm` through a device plugin. On a single developer machine, the compose lab is simpler.

**Render does not run Kubernetes manifests.** minikube is for learning and testing the multi-replica shape locally. To deploy what you tested there to a real cluster, use `overlays/production`. For Render, use `render.yaml`.
