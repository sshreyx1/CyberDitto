// In-browser state for the offline demo, seeded from the synthetic
// fixtures and kept in sessionStorage so a reload doesn't lose what the
// visitor did. "Reset demo" clears it. Nothing here leaves the tab.
import * as seed from "@/fixtures/demo-data";
import type {
  Asset,
  CopilotApproval,
  CopilotMessage,
  CopilotThread,
  EmulationRun,
  PreflightCheck,
  SnapshotSummary,
  Twin,
  TwinState,
} from "@/lib/api";
import { DEMO_STORE_KEY } from "./mode";

export interface DemoTwin extends Twin {
  /** Set for twins built during the demo: the build plays out over time. */
  build_started_ms?: number;
}

export interface DemoState {
  version: 1;
  assets: Asset[];
  snapshots: Record<string, SnapshotSummary[]>;
  twins: DemoTwin[];
  runs: EmulationRun[];
  threads: CopilotThread[];
  messages: Record<string, CopilotMessage[]>;
  approvals: Record<string, CopilotApproval[]>;
}

// The demo's Copilot replays scripted answers, so the seeded messages are
// labelled as such rather than as written by a model.
function scripted(m: CopilotMessage): CopilotMessage {
  return m.role === "assistant" ? { ...m, model: "", meta: { ...m.meta, narrator: "scripted demo" } } : m;
}

function initial(): DemoState {
  const firstThread = seed.copilotThreads[0]!.id;
  return {
    version: 1,
    assets: structuredClone(seed.assets),
    snapshots: { [seed.assets[0]!.id]: structuredClone(seed.snapshots) },
    twins: structuredClone(seed.twins),
    runs: structuredClone(seed.runs),
    threads: structuredClone(seed.copilotThreads),
    messages: { [firstThread]: seed.copilotMessages.map(scripted) },
    approvals: { [firstThread]: structuredClone(seed.copilotApprovals) },
  };
}

let state: DemoState | null = null;

export function demoState(): DemoState {
  if (state) return state;
  try {
    const raw = window.sessionStorage.getItem(DEMO_STORE_KEY);
    const parsed = raw ? (JSON.parse(raw) as DemoState) : null;
    state = parsed?.version === 1 ? parsed : initial();
  } catch {
    state = initial();
  }
  return state;
}

export function saveDemoState(): void {
  if (!state) return;
  try {
    window.sessionStorage.setItem(DEMO_STORE_KEY, JSON.stringify(state));
  } catch {
    // Storage full or unavailable: the demo keeps working in memory.
  }
}

export function resetDemoState(): void {
  state = initial();
  saveDemoState();
}

// ---- twins ---------------------------------------------------------------

const BUILD_STEPS: { state: TwinState; at: number; message: string }[] = [
  { state: "requested", at: 0, message: "build requested" },
  { state: "imaging", at: 1200, message: "copy-on-write disk created from the golden image" },
  { state: "provisioning", at: 2800, message: "VM booted; waiting for the twin agent" },
  { state: "applying", at: 4400, message: "applying the snapshot's settings" },
  { state: "verifying", at: 6000, message: "re-collecting inside the twin" },
  { state: "ready", at: 7600, message: "ready (demo: the fake provider records no fidelity)" },
];

/** The twin as it should look now; demo-built twins progress with time. */
export function currentTwin(t: DemoTwin): Twin {
  if (t.build_started_ms === undefined || !BUILD_STEPS.some((s) => s.state === t.state)) return t;
  const elapsed = Date.now() - t.build_started_ms;
  const step = [...BUILD_STEPS].reverse().find((s) => elapsed >= s.at) ?? BUILD_STEPS[0]!;
  return { ...t, state: step.state };
}

export function buildEvents(t: DemoTwin): { sequence: number; state: string; message: string }[] {
  if (t.build_started_ms === undefined) return seed.twinEvents;
  const elapsed = Date.now() - t.build_started_ms;
  return BUILD_STEPS.filter((s) => elapsed >= s.at).map((s, i) => ({ sequence: i + 1, state: s.state, message: s.message }));
}

// ---- runs ----------------------------------------------------------------

/**
 * Starts a run the way the API does with the `fake` lab provider: the same
 * preflight, then every test recorded as not executed. The demo never makes
 * up an outcome (docs/adr/0014).
 */
export function startDemoRun(body: {
  twin_id: string;
  scenario_id?: string;
  scenario_ids?: string[];
  campaign_id?: string;
  test_guids?: string[];
  authorisation_acknowledged: boolean;
}): EmulationRun {
  const s = demoState();
  const twin = s.twins.find((t) => t.id === body.twin_id);
  const current = twin ? currentTwin(twin) : null;

  // A kill-chain campaign: the demo replays the scripted campaign run for
  // that chain (its pre-baked attack-path), on the chosen twin.
  if (body.campaign_id) {
    const seedRun = seed.runs.find((r) => r.scenario_id === body.campaign_id);
    if (seedRun) {
      const now = new Date();
      const run: EmulationRun = {
        ...structuredClone(seedRun),
        id: crypto.randomUUID(),
        twin_id: body.twin_id,
        authorisation_statement: body.authorisation_acknowledged ? seed.catalog.authorisation_statement : "",
        created_at: now.toISOString(),
        finished_at: now.toISOString(),
      };
      s.runs.unshift(run);
      saveDemoState();
      return run;
    }
  }
  // Several scenarios run as one run, their tests joined (as the API does).
  const scenarioIds = [...new Set([...(body.scenario_ids ?? []), ...(body.scenario_id ? [body.scenario_id] : [])])];
  const fromScenarios = scenarioIds.flatMap((id) => seed.catalog.scenarios.find((x) => x.id === id)?.test_guids ?? []);
  const guids = [...new Set([...fromScenarios, ...(body.test_guids ?? [])])];
  const tests = guids.map((g) => seed.catalog.tests.find((t) => t.guid === g)).filter((t) => t !== undefined);
  const built = !!current && ["ready", "running", "stopped"].includes(current.state);

  const preflight: PreflightCheck[] = [
    { id: "twin", name: "Target is a built twin", passed: built, detail: built ? `twin is ${current!.state}` : "the target is not a built twin" },
    { id: "isolation", name: "Lab is isolated", passed: built, detail: built ? "fake provider: no VM and no network exist" : "no twin to check" },
    { id: "catalog", name: "Catalog verified", passed: true, detail: "hash manifest matches (synthetic catalog)" },
    { id: "tiers", name: "No destructive tests", passed: true, detail: "" },
    {
      id: "limits",
      name: "Within run limits",
      passed: tests.length > 0 && tests.length <= seed.catalog.limits.max_tests_per_run,
      detail: tests.length === 0 ? "no tests selected" : "",
    },
    {
      id: "approver",
      name: "Approver acknowledged authorisation",
      passed: body.authorisation_acknowledged,
      detail: body.authorisation_acknowledged ? "" : "authorisation was not acknowledged",
    },
  ];
  const ok = preflight.every((c) => c.passed);
  const now = new Date();
  const run: EmulationRun = {
    id: crypto.randomUUID(),
    twin_id: body.twin_id,
    scenario_id: scenarioIds.join("+"),
    test_guids: guids,
    status: ok ? "completed" : "preflight_failed",
    detail: ok ? "All tests recorded." : `Preflight refused the run: ${preflight.find((c) => !c.passed)?.detail ?? ""}`,
    preflight,
    catalog_source: seed.catalog.source,
    catalog_commit: seed.catalog.commit,
    provider: "fake",
    authorised_by: seed.me.email,
    authorisation_statement: body.authorisation_acknowledged ? seed.catalog.authorisation_statement : "",
    executions: ok
      ? tests.map((t, i) => ({
          test_guid: t.guid,
          technique_id: t.technique_id,
          test_name: t.name,
          risk_tier: t.risk_tier,
          outcome: "not_executed" as const,
          detail: "fake provider: nothing executed",
          evidence: null,
          started_at: new Date(now.getTime() + i * 1000).toISOString(),
          finished_at: new Date(now.getTime() + i * 1000 + 500).toISOString(),
        }))
      : [],
    created_at: now.toISOString(),
    finished_at: now.toISOString(),
  };
  s.runs.unshift(run);
  saveDemoState();
  return run;
}
