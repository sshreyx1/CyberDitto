# Self-hosting CyberDitto

This guide runs the whole product on one machine with Docker Compose:
Postgres, the API, the console and public site, a TLS reverse proxy, and,
optionally, the real lab and the local Copilot model. It needs nothing from
the source tree except `deploy/`.

If you only want to try it, the offline demo at `/demo` on the public site
needs no install at all.

## What you need

| | Minimum | With real twins (`--profile lab`) |
|---|---|---|
| OS | Any Docker host (Linux recommended) | Linux with `/dev/kvm`, or Windows 11 with Docker Desktop on WSL2 |
| CPU | 2 cores | 4 cores with virtualisation (VT-x / AMD-V) |
| RAM | 2 GB | 8 GB + 4 GB per running twin |
| Disk | 5 GB | 40 GB (Windows ISO, golden image, overlays) |
| Software | Docker Engine 27+ with Compose v2 | same |

Run `task doctor` (or `scripts/doctor.sh` / `scripts/doctor.ps1`) from a
checkout to check all of this, including the ports and KVM.

## 1. Get the deployment files

```sh
git clone https://github.com/sshreyx1/CyberDitto.git
cd CyberDitto
```

Or download `deploy/` from a release. Before using release images, verify
them (see [releases.md](releases.md)).

## 2. Configure

```sh
cp deploy/compose/selfhost.env.example deploy/compose/selfhost.env
```

Edit `deploy/compose/selfhost.env`:

- `CD_SITE_ADDRESS` and `CD_PUBLIC_URL`: the name people will browse to,
  for example `cyberditto.example.org` and `https://cyberditto.example.org`.
  With a public DNS name pointing at this host and ports 80/443 open, Caddy
  gets a Let's Encrypt certificate on its own. For a machine-local install use
  `localhost` and `https://localhost`.
- `CD_DB_ADMIN_PASSWORD`, `CD_APP_DB_PASSWORD`: two different random
  values. The API connects as the non-owner `cyberditto_app` role so
  Postgres row-level security applies; the owner password is used only by
  the one-shot `migrate` service.
- `CD_VERSION`: pin a release tag (for example `2.0.0`). It is required.
- `CD_SETUP_TOKEN`: a random setup code. You enter it once, on the setup
  page, to create the owner account, so nobody who reaches the site
  before you can claim it. If you leave it empty, the API prints a
  one-time code to its log (`docker compose logs api`) until the first
  account exists.
- `CD_SNAPSHOT_KEYS`: the key that encrypts snapshots in the database,
  `k1:` followed by the output of `openssl rand -base64 32`. It is
  required. Keep a copy somewhere other than your backups: without it the
  snapshots cannot be read ([deploy.md](deploy.md#snapshot-encryption-key)).

Generate each secret with `openssl rand -base64 36 | tr -d '/+=' | cut -c1-40`.
The file holds secrets: keep it readable only by the account that runs
Docker (`chmod 600`), and never commit it (it is git-ignored).

## 3. Start

```sh
docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env up -d
docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env ps
```

`migrate` runs first and exits; `api`, `web` and `caddy` then report
healthy. To build the images from source instead of pulling them, add
`--build`.

For a `localhost` install, trust Caddy's local CA once so the browser
accepts the certificate:

```sh
docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env exec caddy caddy trust
```

## 4. First sign-in

Open `CD_PUBLIC_URL`. The first visit offers **Set up**: enter the setup code (`CD_SETUP_TOKEN`) and create the owner
account (a passphrase of 12+ characters). Setup works once only; after that
the owner invites everyone else from **Settings → Members**.

## 5. Optional: real twins

Real twins run Windows under QEMU/KVM inside the `lab` container. You need a
Windows 11 Enterprise evaluation ISO or your own licensed image; see
[lab.md](lab.md) for the golden-image build (unattended, 30 to 120 minutes).

1. Set `CD_LAB_PROVIDER=qemu` and a random `CD_LAB_TOKEN` of 32+
   characters in `selfhost.env`.
2. Build the golden image into the `cyberditto-lab` volume
   ([lab.md](lab.md), "Build the golden image").
3. Start with the profile:

   ```sh
   docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env --profile lab up -d
   ```

The lab has no published port. Twins have no network route except their own
agent socket inside the lab container.

## 6. Optional: Copilot with a local model

```sh
# selfhost.env: CD_AI_ENABLED=true
docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env --profile ai up -d
docker compose -f deploy/compose/selfhost.yml --env-file deploy/compose/selfhost.env exec ollama ollama pull qwen3:4b-instruct-2507-q4_K_M
```

Nothing is sent to a hosted model. With `CD_AI_PROVIDER=off` the Copilot
answers from templates only. See [copilot.md](copilot.md).

## What is exposed

| Port | Service | Notes |
|---|---|---|
| 80 | Caddy | Redirects to HTTPS; ACME challenges |
| 443 | Caddy | The only entry point: `/api/*` → API, everything else → web |

Postgres, the API, the web server, labd and Ollama sit on an internal
Docker network with no route out (Ollama also joins the outbound network so
it can download model weights). Caddy adds HSTS, `X-Frame-Options: DENY`
and related headers (`deploy/caddy/Caddyfile`); the console and the API
each send their own Content-Security-Policy. The security review behind
these settings is in [security-assessment.md](security-assessment.md).

## Operations

- Backups and restores: [backup-restore.md](backup-restore.md)
- Upgrades: [upgrade.md](upgrade.md)
- Logs: `docker compose ... logs -f api` (JSON lines). Security-relevant
  actions are also in the audit log under **Settings → Audit log**.
- Stop: `docker compose ... down` (data stays in the named volumes;
  `down -v` deletes it).
