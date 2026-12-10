import { assessments, assets, diff, runs } from "@/fixtures/demo-data";

export interface TourStep {
  title: string;
  body: string;
  href: string;
  /** Short name of the loop stage, shown above the title. */
  stage: string;
}

const latest = assessments[0]!;
const credentialRun = runs.find((r) => r.scenario_id === "credential-access")!;

// The closed loop, one console page per stage. Everything shown is the
// synthetic fixture data in apps/web/fixtures/demo-data.ts.
export const TOUR: TourStep[] = [
  {
    stage: "Overview",
    title: "One workspace, one loop",
    body: "Posture, attack resilience, the top gaps and recent runs for a synthetic workspace. Every number here comes from a record you can open.",
    href: "/overview",
  },
  {
    stage: "Collect",
    title: "A snapshot of a real machine",
    body: "The read-only collector records a Windows machine's configuration, never its content. Each upload is versioned and hashed, and each new scan is compared with the one before, so a fix that comes undone is flagged.",
    href: `/assets/${assets[0]!.id}`,
  },
  {
    stage: "Twin",
    title: "An isolated copy to attack",
    body: "A twin is a VM configured from a snapshot on a network that reaches nothing. Open Fidelity to see, setting by setting, how closely it matches and what it could not copy.",
    href: "/twins",
  },
  {
    stage: "Assess",
    title: "Controls with evidence",
    body: "Every verdict shows the observed value from the snapshot and the expected one. Filter to Failed and open a finding to see its evidence.",
    href: `/assessments/${latest.id}`,
  },
  {
    stage: "Attack",
    title: "Outcomes decided by evidence",
    body: "Each test is classified blocked, detected, logged or missed from what the twin itself recorded. Open the evidence on a row to see which rule fired.",
    href: `/emulation/runs/${credentialRun.id}`,
  },
  {
    stage: "Fix",
    title: "Gaps ranked by attack evidence",
    body: "Open the Gaps tab: a failed control whose technique worked on the twin outranks one that was never tested. Remediation exports a reversible script; nothing runs on your machine.",
    href: `/assessments/${latest.id}`,
  },
  {
    stage: "Re-test",
    title: "Prove the fix",
    body: "Compare two assessments to see which controls improved or regressed. The ATT&CK map and Ditto (in the sidebar) work on the same data.",
    href: `/assessments/${diff.after.id}/diff?against=${diff.before.id}`,
  },
];
