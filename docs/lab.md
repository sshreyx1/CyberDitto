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

1. **Imaging:** a copy-on-write disk is created from the golden image and the VM boots with a per-twin guest-tools CD (agent, collector, the twin's certificate and the control plane's public key).
2. **Provisioning:** the agent starts, dials the lab gateway and answers a signed ping.
3. **Applying:** the collector runs inside the twin, the control plane diffs it against the source snapshot and sends a signed plan containing only the settings that differ. These are registry policy values under an allow-list, firewall profiles, and Defender preferences.
4. **Verifying:** the collector runs again and the **fidelity score** is measured setting by setting: matched ÷ compared, with unknowns excluded, never guessed. Categories that can't be replicated (software, accounts, hotfixes, BitLocker, VBS) are listed as known gaps.
5. **Ready:** the twin shuts down and its disk is sealed as the clean snapshot.

Every emulation run boots from the clean snapshot and reverts to it afterwards. **Abort** (the kill switch) powers the VM off hard and discards everything since the seal.

## How attacks are contained

- **No network:** the twin's only NIC is QEMU user networking with `restrict=on`. Its single forward leads to its own agent socket inside the lab container. Before every run, labd checks the running VM's real command line, and the agent tries to reach public DNS, public IPs, the host and a typical LAN gateway; every attempt must fail, or preflight refuses the run.
- **Signed work only:** labd has no signing key. The agent executes only jobs signed by the control plane, addressed to its own twin, unexpired and not replayed, and only of a fixed set of kinds. A test job is one test from the pinned, hash-verified Atomic Red Team catalog, sent after preflight: twin ready, isolation verified, catalog verified, no destructive technique, approver acknowledgement.
- **Nothing runs on the host:** attack commands exist only inside the twin's disk. The host-side components are labd (Go), QEMU, swtpm and socat.
- **Outcomes need evidence:** see [outcome-classification.md](outcome-classification.md).

## Troubleshooting

- **The doctor says containers can't open `/dev/kvm`:** run `wsl --update`, restart Docker Desktop, and make sure virtualisation is enabled in firmware.
- **Golden build seems stuck:** `docker cp <container>:/lab/golden/screen.png .` shows the VM's screen (it's refreshed every 30 s).
- **"twin agent did not connect":** the first boot of a twin can take a few minutes. Check `docker logs cyberditto-lab-lab-1`.
- **Out of disk:** stop and destroy twins you don't need. Docker's disk image doesn't shrink automatically; Docker Desktop's "Clean / Purge data" or `wsl --manage docker-desktop-data --set-sparse true` reclaims space.
