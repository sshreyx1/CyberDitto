# Owner TODO

Things only the project owner can do. Each item lists the phase it unblocks.

## Unblocks: Phase 0 / ongoing hygiene

1. **Verify the legacy folder's `.git` is neutralised** (`C:\Users\shreya\Documents\GitHub\legacy\CyberDitto-v1`). Per MASTER_PLAN §0.1.2, run inside that folder (not from this repo, and not by Claude — this is outside the project directory):
   ```
   git remote remove origin
   ```
   and ideally delete that folder's `.git` directory entirely, plus any `.vagrant` folders under `legacy\...\cyberditto-backend\vagrant\`. This repo's automation never reads or touches that path.
2. **Rotate credentials** that were hardcoded in the old `config.ts` (two accounts) and any JWT secret, if reused anywhere else. Assume they were exposed while the old repo was public.
3. **GitHub privacy settings**: Settings → Emails → enable "Keep my email addresses private" and "Block command line pushes that expose my email". Your GitHub no-reply address is `174120481+sshreyx1@users.noreply.github.com` (derived from your account id via `gh api user`) — this repo's local git config now uses it (see commit below); enabling the two settings above makes GitHub itself enforce it too.
4. **Branch protection on `main`**: once CI is green (end of Phase 0), add a branch protection rule requiring the `ci`, `security`, and `commit-hygiene` checks before merge, and disallow force-pushes. This needs your GitHub account/admin access — not something the automation can do with the current `gh` token scopes (`repo`, `read:org`, `project`, `gist` — no `admin:org`/repo-admin branch-protection scope confirmed yet).
5. ~~**Hyper-V**~~: no longer needed. The lab runs on QEMU/KVM in Docker (ADR 0017), which works on Windows 11 Home through WSL2. `task doctor` checks everything it needs.

## Unblocks: Phase 2 (real twin)

6. **Use a current Windows image for the golden build.** The evaluation ISO the lab was verified with (build 26100.ge_release.240331) is past its licence date: the golden VM shows "Windows License is expired" and an expired evaluation shuts itself down about hourly. Twin sessions are short and revert, so the lab works, but for regular use download a current Windows 11 Enterprise evaluation ISO from Microsoft's Evaluation Center (90-day licence; you accept Microsoft's terms there), or use your own licensed image. Then rebuild: `task lab:golden` (docs/lab.md). Changing the VM's clock to dodge the expiry is licence circumvention and is deliberately not done.
7. Decide hardware layout for Wazuh: same host (trimmed) vs. a second box vs. `native`-only lite mode for the MVP (MASTER_PLAN §5.9, §14 item 2). Default assumption until you say otherwise: **lite mode (`native` engine only)** for the MVP, Wazuh as an opt-in compose profile later.

## Unblocks: Phase 6 (AI features)

8. Optional: to get LLM-written Copilot prose instead of the template narrator, run a local model (`docker compose -f deploy/compose/dev.yml --profile ai up -d ollama`, then `ollama pull qwen3:4b-instruct-2507-q4_K_M` inside it) and set `CD_AI_ENABLED=true`. No API key is needed or used (ADR 0015, `docs/copilot.md`). The Copilot also works with no model at all.

## Unblocks: Phase 7 (website)

9. Pick and pay for a domain + hosting (Vercel/Cloudflare Pages) if you want the marketing site live publicly; otherwise it stays buildable/deployable locally. When you deploy, set `NEXT_PUBLIC_SITE_URL` to the public origin (canonical URLs, sitemap and OG images use it). The site needs a Node server (`next start`), not a static export, because the console routes are dynamic.
10. Analytics: none is installed (ADR 0018). If you want one, choose a self-hosted, cookie-free option (Plausible or Umami) and a host for it; the footer line "No analytics and no tracking cookies on this site" must then be updated.

## Unblocks: Phase 8 (launch)

11. **Tag the release.** After the PRs below are merged into `main` and CI is green: `git tag -s v2.0.0 -m "CyberDitto 2.0.0"` and `git push origin v2.0.0`. `.github/workflows/release.yml` builds, signs and publishes; check it with `docs/releases.md`. Then make the three GHCR packages (`cyberditto-api`, `-web`, `-lab`) public in the repository's package settings.
12. **Open the PRs** (the GitHub CLI isn't installed on this host, so the branches are pushed but no PRs exist). In order, each into `main` after the previous one merges (squash), CI green before each:
    1. `phase-2/qemu-lab`
    2. `phase-6.5/console-ui`
    3. `phase-6/copilot-local`
    4. `phase-7/website`
    5. `phase-8/launch`

    Each branch contains the ones before it, so after a squash-merge, the next PR's diff shrinks to its own commits once GitHub recomputes it. Installing `gh` (`winget install GitHub.cli`, then `gh auth login`) lets this be automated next time.
13. **Your `.env`** still has `CD_AI_MODEL_CHAT`/`_FAST`/`_DEEP` lines from the old hosted-model plan. Nothing reads them; delete them. To use the local Copilot, set `CD_AI_ENABLED=true` and keep `CD_AI_LOCAL_URL=http://localhost:21434` (`task doctor -- --fix` set the port).
14. ~~**Try the Kubernetes shape locally.**~~ Done 2026-12-09 with your go-ahead: minikube is installed and CyberDitto runs on it (`task k8s:status`). Optional: raise Docker's memory in `%USERPROFILE%\.wslconfig` (for example `memory=11GB`, then `wsl --shutdown`) so a twin and the Copilot's model can run at the same time.
15. **Host it (optional).** Free route, keeping every feature: your own PC reached through Tailscale, or Cloudflare Tunnel + Access (`docs/deploy.md` → Free hosting, ADR 0020). Paid route: **Render + Vercel.** Needs your accounts, a domain (console and API must share it, for example `app.example.com` and `api.example.com`) and billing. Follow `docs/deploy.md` → Render and Vercel. First check that Render's database user can create roles. Real twins also need a KVM host of your own, connected by Tailscale/WireGuard or mTLS.
16. **Set `CD_SETUP_TOKEN`** in any deployment you expose (`openssl rand -hex 24`). In production the first account can only be created with it.
