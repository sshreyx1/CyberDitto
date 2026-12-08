# Blockers

One open item, below. Format for entries:

```
## <short title>
- **Phase:** N
- **Tried:** what was attempted (commands, approaches)
- **Error:** exact output
- **Next steps:** suggested alternatives, or why this needs the owner (→ move to OWNER_TODO.md instead if so)
- **Status:** open | resolved (date, how)
```

## Collect after a twin reboot is very slow
- **Phase:** 5 (re-test loop) on the real QEMU lab
- **Tried:** real-lab runs on 2026-12-08 and 2026-12-09 with this machine's full snapshot. Before any reboot the twin's full collect takes 2 to 3 minutes. After a reboot (a run booting the sealed disk, or a test reboot added to the build) the same collect ran past 10 and then 20 minutes, with both vCPUs at 100% while Windows sat at the lock screen. Ruled out along the way, each fixed and committed: a stale agent "connected" flag after boot, AppLocker allow rules switching enforcement on, an unbounded collector category, labd capping job waits at 5 minutes, and an in-guest restart crashing the VM (KVM internal error under nested virtualisation).
- **Error:** `collecting the twin's configuration failed: lab daemon: agent did not answer in time: context deadline exceeded`. The run itself is safe: preflight still gates it, the attacks still run and are classified, and the twin is reverted. Only the before/after verification is missing.
- **Next steps:** find what the replicated configuration does at boot. Suspects in order: Defender cloud protection waiting on lookups the isolated twin can never make (try `MAPSReporting=0` as a lab-reserved gap), services whose start mode changes only at boot, and PowerShell logging or transcription policies. Bisect by building twins from snapshots with one category removed, and get the agent to report per-category collect timings.
- **Status:** open
