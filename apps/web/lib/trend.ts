// A machine's trend: its posture score scan by scan, and how its twins'
// defences did against attacks run by run (prevention, alerting and
// visibility, as lib/efficacy.ts counts them). Composed from what the
// machine page already loads plus the runs and twins lists.
import type { Assessment, EmulationRun, Execution, SnapshotSummary, Twin } from "@/lib/api";
import { efficacy, pct } from "@/lib/efficacy";

export interface ScorePoint {
  at: string;
  score: number;
  assessmentId: string;
}

export interface RatePoint {
  at: string;
  runId: string;
  /** Attacks with a clear result: the denominator of the three rates. */
  conclusive: number;
  prevented: number;
  alerted: number;
  visible: number;
  /** "after": measured once the run applied the fixes it verified. */
  phase: "before" | "after";
}

const byTime = <T extends { at: string }>(a: T, b: T) => new Date(a.at).getTime() - new Date(b.at).getTime();

/** The machine's own scans (twin checks left out), one point per snapshot, oldest first. */
export function scoreTrend(history: readonly Assessment[]): ScorePoint[] {
  const latestPerSnapshot = new Map<string, Assessment>();
  for (const a of history) {
    if (a.twin_id || a.score === null) continue;
    const cur = latestPerSnapshot.get(a.snapshot_id);
    if (!cur || new Date(a.created_at) > new Date(cur.created_at)) latestPerSnapshot.set(a.snapshot_id, a);
  }
  return [...latestPerSnapshot.values()].map((a) => ({ at: a.created_at, score: a.score as number, assessmentId: a.id })).sort(byTime);
}

function point(run: EmulationRun, execs: Execution[], phase: "before" | "after"): RatePoint | null {
  const e = efficacy(execs);
  if (e.conclusive === 0) return null;
  return {
    at: run.finished_at ?? run.created_at,
    runId: run.id,
    conclusive: e.conclusive,
    prevented: pct(e.blocked, e.conclusive),
    alerted: pct(e.alerted, e.conclusive),
    visible: pct(e.visible, e.conclusive),
    phase,
  };
}

/** The twins built from the machine's snapshots. */
export function machineTwinIds(twins: readonly Twin[], snapshots: readonly SnapshotSummary[]): Set<string> {
  const snaps = new Set(snapshots.map((s) => s.id));
  return new Set(twins.filter((t) => snaps.has(t.snapshot_id)).map((t) => t.id));
}

/**
 * One point per finished run on the machine's twins, oldest first. A run
 * that verified fixes contributes its first pass (the twin as built); the
 * second pass, with the fixes applied, is returned separately so the chart
 * never mixes "as found" with "after fixing".
 */
export function rateTrend(runs: readonly EmulationRun[], twinIds: ReadonlySet<string>): { asFound: RatePoint[]; afterFixes: RatePoint[] } {
  const asFound: RatePoint[] = [];
  const afterFixes: RatePoint[] = [];
  for (const run of runs) {
    if (!twinIds.has(run.twin_id) || run.status === "running" || run.status === "preflight_failed") continue;
    const before = point(
      run,
      run.executions.filter((e) => (e.phase ?? "before") === "before"),
      "before",
    );
    if (before) asFound.push(before);
    const after = point(
      run,
      run.executions.filter((e) => e.phase === "after"),
      "after",
    );
    if (after) afterFixes.push(after);
  }
  return { asFound: asFound.sort(byTime), afterFixes: afterFixes.sort(byTime) };
}
