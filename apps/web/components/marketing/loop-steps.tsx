import type { LoopStep } from "./loop-stepper";
import { AssessPreview, AttackPreview, CollectPreview, FixPreview, RetestPreview, TwinPreview } from "./previews";

// The loop, described from docs/lab.md, docs/outcome-classification.md and
// the Phase 2-5 notes in docs/PROGRESS.md.
export const LOOP_STEPS: LoopStep[] = [
  {
    id: "collect",
    title: "Collect",
    summary: "Snapshot a machine's configuration, read-only.",
    detail:
      "A Go collector reads 20 configuration categories (UAC, LSA, firewall, Defender, SMB, RDP, Secure Boot, BitLocker, patches and more) only after explicit consent. Anything it cannot read is reported as unknown with the reason, never defaulted. Host and account names can be pseudonymised before the file leaves the machine.",
    preview: <CollectPreview />,
  },
  {
    id: "twin",
    title: "Twin",
    summary: "Build an isolated VM that matches it.",
    detail:
      "The lab boots a copy-on-write Windows VM, applies only the settings that differ from the snapshot, re-collects inside the twin and scores fidelity as matched ÷ compared. The clean disk is sealed, so every run starts from the same state.",
    preview: <TwinPreview />,
  },
  {
    id: "assess",
    title: "Assess",
    summary: "Check 28 controls, each with evidence.",
    detail:
      "The native engine judges controls against the observed values, with unset policies compared to Windows' documented defaults. The posture score weights controls by severity and excludes unknowns rather than counting them as passes.",
    preview: <AssessPreview />,
  },
  {
    id: "attack",
    title: "Attack",
    summary: "Run ATT&CK techniques against the twin only.",
    detail:
      "549 pinned Atomic Red Team tests across 127 techniques run after a preflight that checks the twin, its isolation, the pinned catalog, run limits and an approver's acknowledgement. Each outcome is classified blocked, detected, logged or missed from what the twin itself recorded.",
    preview: <AttackPreview />,
  },
  {
    id: "fix",
    title: "Fix",
    summary: "Rank gaps by proof, export a reversible fix.",
    detail:
      "Failed controls are joined with the techniques they make easier and ranked by severity × attack evidence. The remediation bundle is a PowerShell script that dry-runs by default, writes a rollback file before applying, and verifies each change.",
    preview: <FixPreview />,
  },
  {
    id: "retest",
    title: "Re-test",
    summary: "Prove the fix with the same attack.",
    detail:
      "Collect again after the fix, rebuild the twin, re-run the scenario and compare the two assessments control by control. Applying a fix directly to the twin before production is the next step on the roadmap.",
    preview: <RetestPreview />,
  },
];
