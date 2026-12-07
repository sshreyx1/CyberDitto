import type { CopilotLoopData } from "@/components/marketing/copilot-loop";
import type { HeroVisualData } from "@/components/marketing/hero-visual";
import { catalog, copilotApprovals, gaps, snapshots, twins } from "@/fixtures/demo-data";

// Only the handful of fixture values the animated (client) sections render
// are passed down, so the fixture set stays out of the landing page's JS.
export const heroData: HeroVisualData = {
  snapshotVersion: snapshots[0]!.version,
  snapshotSha256: snapshots[0]!.sha256,
  twinId: twins[0]!.id,
  fidelity: twins[0]!.fidelity_score,
};
const approval = copilotApprovals[0]!;
export const copilotData: CopilotLoopData = {
  gapControls: [gaps.gaps[0]!.control_id, gaps.gaps[1]!.control_id] as [string, string],
  scenarioName: approval.proposal.scenario_name ?? "",
  twinId: approval.proposal.twin_id,
  authorisationStatement: approval.authorisation_statement,
  tests: catalog.scenarios
    .find((s) => s.id === "credential-access")!
    .test_guids.map((g) => catalog.tests.find((t) => t.guid === g)!)
    .map((t) => ({ guid: t.guid, technique_id: t.technique_id, name: t.name, risk_tier: t.risk_tier })),
};
