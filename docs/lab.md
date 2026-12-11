# The lab: real Windows twins

CyberDitto runs attack tests only inside **twins**: Windows virtual machines configured to match a real machine's snapshot, on a network that cannot reach anything. This page covers setting the lab up, what it costs, and how it keeps attacks contained. The design rationale is in [ADR 0017](adr/0017-qemu-kvm-lab-provider.md).

## Requirements

| | Minimum | Comfortable |
|---|---|---|
| CPU | 4 threads with VT-x / AMD-V | 8 threads |
| RAM | 8 GB (one twin uses 4 GB) | 16 GB |
| Free disk | 25 GB | 40 GB+ |
| OS | Windows 10/11 (any edition) with WSL2, or Linux with KVM | |
| Software | Docker (Docker Desktop on Windows, WSL 2 backend) | |

Windows **Home** is fine: the lab doesn't use Hyper-V. It uses KVM inside the WSL2 VM, which Windows 11 exposes to Docker Desktop. macOS has no KVM; point `CD_LAB_URL` at a Linux machine running the lab, or use the `fake` provider.

`task doctor` (or `scripts/doctor.ps1` / `scripts/doctor.sh`) checks all of this, including whether containers can actually open `/dev/kvm`.

## Disk use

| Item | Size |
|---|---|
| Windows 11 Enterprise LTSC evaluation ISO | 4.8 GB |
| Golden image (installed Windows, compact OS) | ~10–14 GB |
| Each twin (copy-on-write overlay) | ~1–3 GB |
| Lab container image | ~600 MB |

Everything lives in the Docker volume `cyberditto-lab`. Delete a twin from the console to reclaim its overlay; `docker volume rm cyberditto-lab` removes the whole lab.

## Set up

```sh
task doctor -- --fix                      # .env (with a random CD_LAB_TOKEN), hooks, Postgres
task lab:build                            # labd + QEMU + the Windows agent and collector
```

**The Windows image.** CyberDitto never ships Windows. Download the **Windows 11 Enterprise LTSC** 90-day evaluation from Microsoft's Evaluation Center (<https://www.microsoft.com/evalcenter/download-windows-11-enterprise>), which means accepting Microsoft's evaluation terms: no production use, no redistribution, 90 days. Either let the doctor fetch it from Microsoft into the lab volume:

```sh
task doctor -- --fix --lab --accept-windows-evaluation
```

or copy an ISO you already have to `/lab/iso/win11-ltsc-eval.iso` in the `cyberditto-lab` volume. Then build the golden image, which runs unattended and powers off when done (30–60 minutes):

```sh
task lab:golden
```

It installs Windows under UEFI Secure Boot with a virtual TPM 2.0 and **no network at all**, creates a local administrator with a random password (stored only in the lab volume, `/lab/secrets/admin-password`), installs the agent launcher, and changes no security setting. Twins start from stock Windows and get the source machine's configuration applied.

Start the lab daemon and switch the API to it:

```sh
task lab:up
# .env:  CD_LAB_PROVIDER=qemu
task dev
```

## What happens when you build a twin

1. **Imaging:** a copy-on-write disk is created from the golden image and the VM boots with a per-twin guest-tools CD (agent, collector, the twin's certificate and the control plane's public key). With the job key pinned (`LABD_JOB_PUBLIC_KEY`), labd rebuilds that CD from the current agent and collector at every boot, so `scripts/k8s-local.sh up` (which rebuilds the lab image) updates existing twins without rebuilding them; labd also reloads sealed twins from the lab volume when it restarts.
2. **Provisioning:** the agent starts, dials the lab gateway and answers a signed ping.
3. **Applying:** the collector runs inside the twin, the control plane diffs it against the source snapshot and sends signed plans containing only the settings that differ: the security-relevant registry tree (policies, LSA, SMB, RDP, WDigest, name resolution), service start types, firewall profiles and rules, Defender preferences and ASR rules, password, lockout and user-rights policy, audit policy, local users and group membership, shared folders, optional Windows features, exploit protection and AppLocker. Settings are applied in dependency order (accounts before group membership and rights) and in batches. Every plan step Windows refuses is recorded.
4. **Verifying:** the collector runs again (inside a twin it reads its categories four at a time under a 15-minute budget, so a twin still busy after booting returns what it read, with the rest marked unknown, instead of timing out) and the **fidelity score** is measured setting by setting: matched ÷ compared, with unknowns excluded, never guessed, and broken down by area. Categories that can't be replicated (software, hotfixes, BitLocker, VBS, scheduled tasks) are listed as known gaps. The PowerShell execution policy is deliberately not copied: the agent's launcher needs PowerShell.
5. **Ready:** the twin shuts down and its disk is sealed as the clean snapshot.

Every emulation run boots from the clean snapshot and reverts to it afterwards. **Abort** (the kill switch) powers the VM off hard and discards everything since the seal.

## Proving the fixes

A run started with **Prove the fixes** (the default in the console) does more than attack:

1. It runs the chosen attacks against the twin as copied, and records each outcome.
2. It reverts the twin, applies the reviewed fixes for every control the twin failed (the same changes the remediation script makes), collects and assesses the twin again, and re-checks isolation.
3. It runs the same attacks again and compares: the score before and after, each failing control's new status, and each attack's outcome before and after. An attack that got through before and is blocked or detected after is counted as improved; one that does better after the fixes is flagged as a regression.
4. It reverts the twin to its sealed state.

So the fix script has been tried on a copy of the machine, against real techniques, before anyone runs it on the real one. Controls with no automated fix are listed as manual, never hidden. The fake provider can't do this and says so.

## Kill-chain campaigns

A **campaign** runs curated tests as an ordered chain, the way a real intruder
works, instead of a flat set (ADR 0027). Each step is an existing pinned test
that declares the typed **facts** it produces (a dumped hive path, a created
account name) and the facts it needs. A fact is extracted from the step's own
output and evidence by a declared regexp, validated against a strict type
pattern — `path`, `account`, `task`, `service`, `hostname`, none of which may
contain a space or a shell metacharacter — and passed only as a named
`input_argument` of a later test, through that test's own `#{input}`
placeholder. Nothing is ever concatenated into a command, so a fact cannot
inject one.

A step runs only once the facts it needs exist and no earlier step was blocked.
If a step is blocked, fails, or does not produce a fact the next step needs,
the chain stops there; the run page's **attack-path view** shows the steps in
order with their tactic and outcome, the facts passed between them, and the
step where the chain broke with the control credited. It also ranks the fixes
by how many campaigns each one closes ("chain breakers"). A campaign is an
ordinary run: the same preflight (which validates the whole chain), per-step
kill switch, and closing revert; **Prove the fixes** re-runs the chain after
the fixes and reports where it now breaks. Three Windows campaigns ship:
*Credential raid to persistence*, *Rogue account scheduled for return*, and
*Carve out a blind spot, then run*.

**Virtualization-based security is not copied.** VBS (memory integrity, Credential Guard) would make the twin start Windows' own hypervisor inside the lab VM at its next boot, which stalls it for longer than any job may run. Those settings are left out of the twin and reported as a gap, and the agent refuses them if a plan or fix carries them. A fix that turns VBS on therefore stays "manual" in a verification.

## Testing a baseline

**Attack & verify → Test a baseline** answers a question before roll-out: "if we apply this baseline, what breaks?" ([ADR 0028](adr/0028-baseline-validation.md)).

1. **Propose a baseline.** Pick CyberDitto's reviewed fixes (or a preset such as all high-severity fixes), or upload a declarative file:
   - a CyberDitto baseline in JSON or YAML;
   - a Group Policy `registry.pol`;
   - an `audit.csv` audit policy backup.

   The server reads the file and never runs it. Each entry becomes one typed twin setting: a registry value, an audit subcategory, a Defender preference or ASR rule, a service start type, a firewall profile, or a password policy value. Anything else is listed as **not applied**, with the reason, and never sent to a twin. Scripts, programs, archives and security templates are refused.
2. **Approve it** (uploads only). An approver reviews the parsed settings and approves that exact file, identified by its SHA-256.
3. **Test it on a twin.** The test is an attack run with the same preflight, limits and kill switch as any other run:
   1. It attacks the twin as copied.
   2. It reverts the twin, applies the baseline's settings, and assesses the twin again.
   3. It attacks again, then reverts.

   The attacks always include the **regression pack**: the attacks that proved earlier fixes on a twin of the same snapshot. You can add scenarios on top.
4. **Read the result.** The result page shows:
   - every check the baseline touched or changed, before and after;
   - every attack's outcome, before and after;
   - what the baseline broke: a proven fix undone, a passing check that now fails, an attack that did better;
   - a **go / no-go / inconclusive** verdict.

The fake provider can't apply settings, so a test on it is reported as inconclusive and no outcomes are invented.

## Scanning machines

- **Scan this PC** is one click. The scan is queued (`scan_requests`) and runs in the background: leaving the page doesn't stop it, the machine's page shows its progress, and the console notifies you when it finishes or fails. It runs `bin/collector.exe` through Windows' elevation prompt, so the person at the PC has to approve it. When the API runs on Windows the API runs it; when the API runs in a container (minikube), the scan helper on the host does (`scripts/k8s-local.sh helper`), authenticated by `CD_SCAN_HELPER_KEY` and reaching only the loopback API. It is only offered to someone signed in to the console, never to an API token. Turn it off with `CD_LOCAL_SCAN=false`. If it can't run, the console offers the one-command route below for the same PC.
- **Another machine** gets a one-line command with a 24-hour token whose only permission is uploading snapshots. It downloads the collector from `GET /api/v1/collector/download`, scans with `--consent` and uploads with `--upload`.
- Every snapshot is assessed as soon as it arrives.
- **Deleting a machine** deletes its snapshots, checks and results. It is refused while any of its twins still exists, so no VM is left running in the lab.

## How attacks are contained

- **No network:** the twin's only NIC is QEMU user networking with `restrict=on`. Its single forward leads to its own agent socket inside the lab container. Before every run, labd checks the running VM's real command line, and the agent tries to reach public DNS, public IPs, the host and a typical LAN gateway; every attempt must fail, or the run ends as `preflight_failed` with nothing executed. Proving this boots the twin and waits for its agent, which can take minutes from cold, so it is the run's first step rather than part of the start request: the run is recorded at once with every other preflight check decided and the isolation check `pending`, the console shows "Starting the twin and proving it is sealed off", and no test, fix or collection reaches the twin until the check passes.
- **Signed work only:** labd has no signing key. The agent executes only jobs signed by the control plane, addressed to its own twin, unexpired and not replayed, and only of a fixed set of kinds. A test job is one test from the pinned, hash-verified Atomic Red Team catalog, sent after preflight: twin ready, isolation verified, catalog verified, no destructive technique, approver acknowledgement.
- **The twin can't lock its own agent out:** whatever is copied, the agent keeps an outbound firewall rule, ASR and controlled-folder exclusions for its own binary, and AppLocker allow rules for `C:\CyberDitto`. Test scripts get none of these exemptions.
- **Nothing runs on the host:** attack commands exist only inside the twin's disk. The host-side components are labd (Go), QEMU, swtpm and socat.
- **Outcomes need evidence:** see [outcome-classification.md](outcome-classification.md).

## Troubleshooting

- **The doctor says containers can't open `/dev/kvm`:** run `wsl --update`, restart Docker Desktop, and make sure virtualisation is enabled in firmware.
- **Golden build seems stuck:** `docker cp <container>:/lab/golden/screen.png .` shows the VM's screen (it's refreshed every 30 s).
- **"twin agent did not connect":** the first boot of a twin can take a few minutes. Check `docker logs cyberditto-lab-lab-1`.
- **Out of disk:** stop and destroy twins you don't need. Docker's disk image doesn't shrink automatically; Docker Desktop's "Clean / Purge data" or `wsl --manage docker-desktop-data --set-sparse true` reclaims space.
