# Blockers

No open items. Resolved items stay below for the record. Format for entries:

```
## <short title>
- **Phase:** N
- **Tried:** what was attempted (commands, approaches)
- **Error:** exact output
- **Next steps:** suggested alternatives, or why this needs the owner (→ move to OWNER_TODO.md instead if so)
- **Status:** resolved (2026-12-09). Cause: the full scan copies `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`, and this machine has `EnableVirtualizationBasedSecurity=1`. The twin took it without effect until its next boot, then tried to start Windows' own hypervisor inside the lab VM, which is already nested under KVM and WSL2: full CPU at the lock screen, and the earlier KVM internal error. Settings that turn on virtualization-based security (the DeviceGuard keys, the DeviceGuard policy key, `Lsa\LsaCfgFlags`) are now left out of the twin plan and reported as a gap, and the agent refuses them as a lab protection. Real-lab rerun: build 9 minutes, the "credential-access" run with "Prove the fixes" completed in 10 minutes with a real before/after (score 50.83 to 76.67, 11 of 19 failed controls passing after 11 fixes, none refused). | resolved (date, how)
```

## Collect after a twin reboot is very slow
- **Phase:** 5 (re-test loop) on the real QEMU lab
- **Tried:** real-lab runs on 2026-12-08 and 2026-12-09 with this machine's full snapshot. Before any reboot the twin's full collect takes 2 to 3 minutes. After a reboot (a run booting the sealed disk, or a test reboot added to the build) the same collect ran past 10 and then 20 minutes, with both vCPUs at 100% while Windows sat at the lock screen. Ruled out along the way, each fixed and committed: a stale agent "connected" flag after boot, AppLocker allow rules switching enforcement on, an unbounded collector category, labd capping job waits at 5 minutes, and an in-guest restart crashing the VM (KVM internal error under nested virtualisation).
- **Error:** `collecting the twin's configuration failed: lab daemon: agent did not answer in time: context deadline exceeded`. The run itself is safe: preflight still gates it, the attacks still run and are classified, and the twin is reverted. Only the before/after verification is missing.
- **Next steps:** find what the replicated configuration does at boot. Suspects in order: Defender cloud protection waiting on lookups the isolated twin can never make (try `MAPSReporting=0` as a lab-reserved gap), services whose start mode changes only at boot, and PowerShell logging or transcription policies. Bisect by building twins from snapshots with one category removed, and get the agent to report per-category collect timings.
- **Status:** resolved (2026-12-09). Cause: the full scan copies `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`, and this machine has `EnableVirtualizationBasedSecurity=1`. The twin took it without effect until its next boot, then tried to start Windows' own hypervisor inside the lab VM, which is already nested under KVM and WSL2: full CPU at the lock screen, and the earlier KVM internal error. Settings that turn on virtualization-based security (the DeviceGuard keys, the DeviceGuard policy key, `Lsa\LsaCfgFlags`) are now left out of the twin plan and reported as a gap, and the agent refuses them as a lab protection. Real-lab rerun: build 9 minutes, the "credential-access" run with "Prove the fixes" completed in 10 minutes with a real before/after (score 50.83 to 76.67, 11 of 19 failed controls passing after 11 fixes, none refused).
