// Drift: settings on a machine that changed between its last two scans,
// and in particular hardening a twin proved that has since been undone
// (an update, a group policy change or an admin exception put it back).
// Composed from existing endpoints: the machine's assessments, their diff,
// the fix-verifying runs on its twins and the remediation plan's proof.
import {
  api,
  ApiError,
  type Assessment,
  type AssessmentChange,
  type EmulationRun,
  type Outcome,
  type RemediationPlan,
  type Severity,
  type SnapshotSummary,
  type Twin,
} from "@/lib/api";
import { newestFirst } from "@/lib/format";

/** An attack a fix was shown to stop, catch or get recorded, in a twin. */
export interface StoppedAttack {
  test_name: string;
  technique_id: string;
  /** The attack's outcome once the fix was in place. */
  after: Outcome;
}

/** What a twin proved about the fix for one setting. */
export interface ProvenFix {
  /** "attack": an attack was stopped, caught or recorded after the fix;
   * "twin": the twin's own check passed after the fix. */
  proof: "attack" | "twin";
  attacks: StoppedAttack[];
  /** The fix-verifying run the proof comes from, when known. */
  runId: string | null;
}

export interface DriftChange extends AssessmentChange {
  /** Set when a twin proved the fix for this setting. */
  proven: ProvenFix | null;
}

export type MachineDrift =
  | { state: "none" }
  | { state: "one"; latest: Assessment }
  /** Checked by different rule versions, so a side-by-side would mislead. */
  | { state: "incomparable"; latest: Assessment; previous: Assessment }
  | {
      state: "compared";
      latest: Assessment;
      previous: Assessment;
      /** Passed before, fails now (undone proven fixes first). */
      regressed: DriftChange[];
      /** Failed before, passes now. */
      improved: DriftChange[];
      /** Any other change, such as a setting the scan could no longer read. */
      other: DriftChange[];
      /** The regressed settings whose fix a twin had proved. */
      undone: DriftChange[];
    };

/**
 * The machine's two most recent scans, newest first: assessments of its own
 * snapshots (not of a twin), one per snapshot.
 */
export function lastTwoScans(history: readonly Assessment[]): Assessment[] {
  const seen = new Set<string>();
  const out: Assessment[] = [];
  for (const a of newestFirst(history)) {
    if (a.twin_id || seen.has(a.snapshot_id)) continue;
    seen.add(a.snapshot_id);
    out.push(a);
    if (out.length === 2) break;
  }
  return out;
}

const STOPPED: Outcome[] = ["blocked", "detected", "logged"];

function add(into: Map<string, ProvenFix>, control: string, p: ProvenFix) {
  const cur = into.get(control);
  if (!cur) {
    into.set(control, { ...p, attacks: [...p.attacks] });
    return;
  }
  if (cur.proof === "twin" && p.proof === "attack") {
    cur.proof = "attack";
    cur.runId = p.runId ?? cur.runId;
  }
  for (const a of p.attacks) {
    if (!cur.attacks.some((x) => x.test_name === a.test_name && x.technique_id === a.technique_id)) cur.attacks.push(a);
  }
}

/** Fixes proved by completed fix-verifying runs on the given twins. */
export function proofFromRuns(runs: readonly EmulationRun[], twinIds: ReadonlySet<string>): Map<string, ProvenFix> {
  const out = new Map<string, ProvenFix>();
  for (const run of newestFirst(runs)) {
    const v = run.verification;
    if (!twinIds.has(run.twin_id) || v?.status !== "completed") continue;
    for (const t of v.tests ?? []) {
      if (!(t.improved || t.now_logged) || !STOPPED.includes(t.after)) continue;
      for (const control of t.fixes ?? []) {
        add(out, control, { proof: "attack", runId: run.id, attacks: [{ test_name: t.test_name, technique_id: t.technique_id, after: t.after }] });
      }
    }
    for (const c of v.controls ?? []) {
      if (c.automated && c.before === "fail" && c.after === "pass") add(out, c.control_id, { proof: "twin", runId: run.id, attacks: [] });
    }
  }
  return out;
}

/** Fixes the remediation plan marks as proven in a twin. */
export function proofFromPlan(plan: RemediationPlan | null): Map<string, ProvenFix> {
  const out = new Map<string, ProvenFix>();
  for (const f of plan?.automated ?? []) {
    if (f.proof !== "attack" && f.proof !== "twin") continue;
    const attacks = (f.attacks ?? []).filter((a) => STOPPED.includes(a.after)).map((a) => ({ test_name: a.test_name, technique_id: a.technique_id, after: a.after }));
    add(out, f.control_id, { proof: f.proof, attacks, runId: plan?.verified?.run_id || null });
  }
  return out;
}

const SEVERITY_RANK: Record<Severity, number> = { high: 0, medium: 1, low: 2 };
const bySeverity = (a: DriftChange, b: DriftChange) => SEVERITY_RANK[a.severity] - SEVERITY_RANK[b.severity] || a.title.localeCompare(b.title);

/**
 * Loads data once per caller and shares it between machines (Home checks
 * every machine; each needs the same runs and twins).
 */
export class DriftSource {
  private runs?: Promise<EmulationRun[]>;
  private twins?: Promise<Twin[]>;

  constructor(seed: { runs?: EmulationRun[] | null; twins?: Twin[] | null } = {}) {
    if (seed.runs) this.runs = Promise.resolve(seed.runs);
    if (seed.twins) this.twins = Promise.resolve(seed.twins);
  }

  listRuns() {
    return (this.runs ??= api.listRuns().then((r) => r.runs));
  }

  listTwins() {
    return (this.twins ??= api.listTwins().then((t) => t.twins));
  }
}

/**
 * What changed between the machine's last two scans. Pass what the caller
 * already has (its assessment history and snapshots) to skip those requests.
 */
export async function loadMachineDrift(
  assetId: string,
  opts: { history?: Assessment[]; snapshots?: SnapshotSummary[]; source?: DriftSource } = {},
): Promise<MachineDrift> {
  const history = opts.history ?? (await api.listAssetAssessments(assetId)).assessments;
  const [latest, previous] = lastTwoScans(history);
  if (!latest) return { state: "none" };
  if (!previous) return { state: "one", latest };
  if (latest.engine_version !== previous.engine_version) return { state: "incomparable", latest, previous };

  let changes: AssessmentChange[];
  try {
    changes = (await api.diffAssessments(latest.id, previous.id)).changes ?? [];
  } catch (err) {
    if (err instanceof ApiError && err.status === 409) return { state: "incomparable", latest, previous };
    throw err;
  }

  // Proof is only looked up when something got worse.
  let proof = new Map<string, ProvenFix>();
  if (changes.some((c) => c.direction === "regressed")) {
    const source = opts.source ?? new DriftSource();
    const [snapshots, twins, runs, plan] = await Promise.all([
      opts.snapshots ? Promise.resolve(opts.snapshots) : api.listSnapshots(assetId).then((s) => s.snapshots),
      source.listTwins().catch(() => [] as Twin[]),
      source.listRuns().catch(() => [] as EmulationRun[]),
      api.getRemediationPlan(latest.id).catch(() => null),
    ]);
    const snapIds = new Set(snapshots.map((s) => s.id));
    const twinIds = new Set(twins.filter((t) => snapIds.has(t.snapshot_id)).map((t) => t.id));
    proof = proofFromRuns(runs, twinIds);
    for (const [control, p] of proofFromPlan(plan)) add(proof, control, p);
  }

  const all: DriftChange[] = changes.map((c) => ({ ...c, proven: c.direction === "regressed" ? (proof.get(c.control_id) ?? null) : null }));
  const regressed = all
    .filter((c) => c.direction === "regressed")
    .sort((a, b) => Number(!!b.proven) - Number(!!a.proven) || bySeverity(a, b));
  return {
    state: "compared",
    latest,
    previous,
    regressed,
    improved: all.filter((c) => c.direction === "improved").sort(bySeverity),
    other: all.filter((c) => c.direction === "changed").sort(bySeverity),
    undone: regressed.filter((c) => c.proven),
  };
}

/** What the fix did to an attack, as a verb phrase ("stopped" the attack ...). */
export function stoppedVerb(after: Outcome): string {
  return after === "blocked" ? "stopped" : after === "detected" ? "raised an alert for" : "made Windows log";
}
