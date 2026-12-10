// Ranks fixes by how many kill-chains each one would break: a "chain
// breakers" list ("Turning on X breaks 2 of 3 campaigns at step 2"),
// computed from the control -> technique mapping and, when a run has
// verified its fixes, which controls are proven on that twin.
import type { AttackCatalog, EmulationRun } from "@/lib/api";

export interface ChainBreakerExample {
  campaignId: string;
  campaignName: string;
  /** 1-based earliest step the control covers in this campaign. */
  step: number;
  technique: string;
}

export interface ChainBreaker {
  control: string;
  title: string;
  automated: boolean;
  campaignsBroken: number;
  totalCampaigns: number;
  /** The earliest step the control breaks, across the campaigns it closes. */
  earliestStep: number;
  examples: ChainBreakerExample[];
  /** The twin proved this control passes after the fixes (this run's verify). */
  provenOnTwin: boolean;
}

/** T1003 covers T1003.001, and a child covers its parent. */
function related(a: string, b: string): boolean {
  if (!a || !b) return false;
  return a === b || a.startsWith(`${b}.`) || b.startsWith(`${a}.`);
}

export function chainBreakers(catalog: AttackCatalog, run?: EmulationRun | null): ChainBreaker[] {
  const campaigns = catalog.campaigns ?? [];
  const controls = catalog.controls ?? [];
  if (campaigns.length === 0 || controls.length === 0) return [];
  const techByGuid = new Map(catalog.tests.map((t) => [t.guid, t.technique_id]));
  const proven = new Set(
    (run?.verification?.controls ?? []).filter((c) => c.after === "pass").map((c) => c.control_id),
  );

  const out: ChainBreaker[] = [];
  for (const ctrl of controls) {
    const examples: ChainBreakerExample[] = [];
    for (const camp of campaigns) {
      for (let i = 0; i < camp.steps.length; i++) {
        const technique = techByGuid.get(camp.steps[i]!.test_guid) ?? "";
        if (ctrl.techniques.some((t) => related(t, technique))) {
          examples.push({ campaignId: camp.id, campaignName: camp.name, step: i + 1, technique });
          break; // the earliest step the control reaches in this campaign
        }
      }
    }
    if (examples.length === 0) continue;
    out.push({
      control: ctrl.id,
      title: ctrl.title,
      automated: ctrl.automated,
      campaignsBroken: examples.length,
      totalCampaigns: campaigns.length,
      earliestStep: Math.min(...examples.map((e) => e.step)),
      examples,
      provenOnTwin: proven.has(ctrl.id),
    });
  }
  out.sort(
    (a, b) =>
      b.campaignsBroken - a.campaignsBroken ||
      a.earliestStep - b.earliestStep ||
      Number(b.automated) - Number(a.automated) ||
      a.control.localeCompare(b.control),
  );
  return out;
}
