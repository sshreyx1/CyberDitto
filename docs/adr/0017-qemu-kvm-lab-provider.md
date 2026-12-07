# 0017: The real lab runs on QEMU/KVM, driven by a separate lab daemon

- **Status:** accepted (supersedes the Hyper-V-first choice in ADR 0005 and MASTER_PLAN §5.9 for the primary adapter)
- **Date:** 2026-12-07

## Context

MASTER_PLAN §5.9 named Hyper-V as the primary lab adapter on Windows. The owner's development machine is Windows 11 **Home**, which does not ship Hyper-V (no Hyper-V Manager, no PowerShell module, no virtual switches). It does run WSL2, and Windows 11 enables nested virtualisation for the WSL2 VM, so `/dev/kvm` is available inside WSL2 and to Docker Desktop containers. Linux hosts have KVM natively. Every user can run KVM; not every Windows user can run Hyper-V.

The lab also has to keep three trust levels apart: the control plane decides what runs, the hypervisor host runs VMs, and code inside the twin executes attacks. MASTER_PLAN §5.11 and §6.4 invariants 1, 2, 5 and 6 constrain all three.

## Decision

- **Hypervisor:** QEMU/KVM in a container (`deploy/lab/Dockerfile`), with UEFI Secure Boot (OVMF, Microsoft keys enrolled) and a software TPM 2.0 (swtpm), so the twin matches a modern Windows 11 machine on the hardware-security categories the collector reads.
- **Lab daemon (`services/lab`, `labd`):** owns the VM lifecycle and nothing else. It exposes a bearer-token control API on loopback (`127.0.0.1:7070`) and has **no signing key**, so it cannot create a job.
- **Network isolation:** each twin's only NIC is QEMU user-mode networking with `restrict=on` (the guest cannot reach the host, the LAN or the internet), plus exactly one `guestfwd` that runs `socat` to that twin's own Unix socket. labd verifies the running VM's actual command line before every run (`CheckNetArgs`), and the control plane additionally sends a signed egress probe that must fail to reach every target. Both halves must pass (§6.4 invariant 2).
- **Agent channel (§5.11):** the twin agent dials out, never listens. TLS 1.3, the gateway certificate pinned by fingerprint, and a client certificate issued per twin whose CN must equal the twin that owns the socket.
- **Jobs:** Ed25519-signed by the control plane (`qemulab` adapter, key in `CD_LAB_SIGNING_KEY_FILE`), with a closed set of kinds and typed payloads. The agent rejects unsigned, expired, replayed, unknown-field and wrong-twin jobs. `apply_config` carries typed registry, firewall and Defender settings under an allow-list of policy keys, with no script. `run_test` carries one catalog test whose inputs the control plane already substituted from the pinned catalog (§6.4 invariant 6).
- **Clean state:** twins are qcow2 overlays (`golden ← clean ← run`). Sealing freezes `clean` after configuration; every boot gets a fresh `run` overlay; revert discards it (the kill switch, §6.4 invariant 5). Disk-only, not RAM snapshots, to keep a twin's footprint small.
- **Golden image:** built unattended from a user-supplied Microsoft evaluation ISO (`golden-build`); never redistributed. Hyper-V, libvirt and Proxmox remain possible future adapters behind the same `LabProvider` port.

## Consequences

- Real twins work on Windows Home, Pro and Linux with only Docker (plus WSL2 on Windows) installed. macOS has no KVM; there the lab must run on a separate Linux box (`CD_LAB_URL`).
- VBS/HVCI and Credential Guard need nested virtualisation features the lab doesn't expose, so they are reported as known fidelity gaps rather than replicated.
- Boot after a revert takes a cold start of Windows (tens of seconds).

## Rejected alternatives

- **Hyper-V first:** unavailable on the owner's edition, and it requires host changes (Windows features, virtual switches) that the project avoids (MASTER_PLAN §0.5.3).
- **VirtualBox:** conflicts with the Hyper-V platform WSL2 runs on, and has a weaker headless/QMP story.
- **QEMU RAM snapshots (`savevm`) for revert:** each snapshot stores the guest's RAM (4 GB) in the disk image, too costly on a laptop.
- **A "run this command" agent RPC:** forbidden by §5.11 and §6.4 invariant 6.
