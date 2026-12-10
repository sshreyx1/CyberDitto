import type { EmulationRun, Finding, FindingStatus, FixProof, Outcome, RemediationPlan } from "@/lib/api";
import { LOG_SOURCES } from "@/lib/efficacy";
import { OUTCOME_RANK } from "@/lib/status";

/**
 * The fix plan a run produces: for every attack that got past the twin's
 * defences, the settings that counter it, what state the twin had them in,
 * whether the run applied them and what the same attack did afterwards.
 * This is what ties the attacks to the fix script: a fix earns its place by
 * the attack it targets, and the re-test says whether it worked.
 */

/** Equal, or one is a sub-technique of the other (T1003 and T1003.002). */
export function relatedTechnique(a: string, b: string): boolean {
  const x = a.toUpperCase();
  const y = b.toUpperCase();
  return x === y || x.startsWith(`${y}.`) || y.startsWith(`${x}.`);
}

export type CounterKind = "prevent" | "see";

export interface Counter {
  controlId: string;
  title: string;
  /** prevent: a setting meant to stop or block it. see: a log source that records it. */
  kind: CounterKind;
  before: FindingStatus | "";
  /** Its check after the run's fixes, on a fix-verifying run. */
  after: FindingStatus | "";
  automated: boolean;
  proof: FixProof | null;
}

export type Verdict =
  | "fixed" // the re-test ended better, credited to a fix
  | "improved_unexplained" // better, but no fix in the run targets it
  | "applied_no_change" // its fixes were applied and pass, the attack ended the same
  | "logging_no_trace" // only its log sources were applied, and it still left no record
  | "can_apply" // fixes exist and are off on the twin: re-test with them
  | "manual" // fixes exist but need a manual change
  | "already_on" // the twin already had every fix the catalog has for it
  | "no_fix"; // nothing in the catalog prevents it: detect it instead

export interface AttackRow {
  testGuid: string;
  techniqueId: string;
  testName: string;
  before: Outcome;
  after: Outcome | null;
  counters: Counter[];
  verdict: Verdict;
  /** Controls the run applied that are credited with the change. */
  creditedTo: string[];
}

export interface FixPlan {
  rows: AttackRow[];
  /** Attacks the twin stopped before any fix. */
  blockedAlready: number;
  /** Automated fixes off on the twin that counter at least one attack that got through. */
  toApply: Counter[];
  verified: boolean;
}

const rank = (o: Outcome) => OUTCOME_RANK.indexOf(o);
const GOT_THROUGH: Outcome[] = ["detected", "logged", "missed"];

export function buildFixPlan(run: EmulationRun, findings: Finding[], plan: RemediationPlan | null): FixPlan {
  const v = run.verification && run.verification.status === "completed" ? run.verification : null;
  const vControl = new Map((v?.controls ?? []).map((c) => [c.control_id, c]));
  const proofOf = new Map<string, FixProof>();
  [...(plan?.automated ?? []), ...(plan?.skipped ?? [])].forEach((f) => proofOf.set(f.control_id, f.proof));
  const automatedIds = new Set([...(plan?.automated ?? []), ...(plan?.skipped ?? [])].map((f) => f.control_id));
  const finding = new Map(findings.map((f) => [f.control_id, f]));

  const counter = (f: Finding, kind: CounterKind): Counter => {
    const vc = vControl.get(f.control_id);
    return {
      controlId: f.control_id,
      title: f.title,
      kind,
      before: vc?.before || f.status,
      after: vc?.after ?? "",
      automated: vc?.automated ?? automatedIds.has(f.control_id),
      proof: proofOf.get(f.control_id) ?? null,
    };
  };

  const before = run.executions.filter((e) => e.phase !== "after");
  const afterBy = new Map(run.executions.filter((e) => e.phase === "after").map((e) => [e.test_guid, e]));
  const testBy = new Map((v?.tests ?? []).map((t) => [t.test_guid, t]));

  const rows: AttackRow[] = [];
  let blockedAlready = 0;
  before.forEach((e) => {
    if (e.outcome === "blocked") blockedAlready++;
    if (!GOT_THROUGH.includes(e.outcome)) return;

    const counters: Counter[] = [];
    findings.forEach((f) => {
      if (f.status === "not_applicable") return;
      if ((f.techniques ?? []).some((t) => relatedTechnique(t, e.technique_id))) {
        counters.push(counter(f, f.category === "Logging" ? "see" : "prevent"));
      }
    });
    // Something that left no trace needs a log source before anything else.
    if (e.outcome === "missed") {
      LOG_SOURCES.forEach((s) => {
        const f = finding.get(s.control);
        if (f && !counters.some((c) => c.controlId === s.control)) counters.push(counter(f, "see"));
      });
    }

    const t = testBy.get(e.test_guid);
    const afterOutcome = t?.after ?? afterBy.get(e.test_guid)?.outcome ?? null;
    const better = afterOutcome !== null && rank(afterOutcome) < rank(e.outcome) && rank(afterOutcome) <= rank("missed");
    const creditedTo = t?.fixes ?? [];
    const applied = counters.filter((c) => c.before === "fail" && c.after === "pass");
    const off = counters.filter((c) => c.before === "fail");

    let verdict: Verdict;
    if (better) verdict = creditedTo.length ? "fixed" : "improved_unexplained";
    else if (v && applied.length) verdict = applied.every((c) => c.kind === "see") ? "logging_no_trace" : "applied_no_change";
    else if (counters.length === 0) verdict = "no_fix";
    else if (off.some((c) => c.automated)) verdict = "can_apply";
    else if (off.length) verdict = "manual";
    else verdict = "already_on";

    rows.push({ testGuid: e.test_guid, techniqueId: e.technique_id, testName: e.test_name, before: e.outcome, after: afterOutcome, counters, verdict, creditedTo });
  });

  // Worst first: what still gets through, then what the fixes changed.
  const order: Verdict[] = ["can_apply", "applied_no_change", "logging_no_trace", "manual", "no_fix", "already_on", "improved_unexplained", "fixed"];
  rows.sort((a, b) => order.indexOf(a.verdict) - order.indexOf(b.verdict) || rank(b.before) - rank(a.before));

  const toApply = new Map<string, Counter>();
  rows.forEach((r) => r.counters.forEach((c) => c.before === "fail" && c.automated && c.after !== "pass" && toApply.set(c.controlId, c)));

  return { rows, blockedAlready, toApply: [...toApply.values()], verified: !!v };
}

export const VERDICT_TEXT: Record<Verdict, string> = {
  fixed: "The fixes changed how this attack ends.",
  improved_unexplained: "It ended better after the fixes, but no fix in the run targets it: re-run to rule out chance.",
  applied_no_change: "Its fixes were applied and their checks pass, yet the attack ends the same: they don't stop this variant.",
  logging_no_trace:
    "Its log source was turned on, yet the attack still left nothing it records. It needs a different source (for example registry or Sysmon events) or a setting that stops it.",
  can_apply: "Fixes that target it are off on the twin. Re-test with them applied to see if they stop it.",
  manual: "The fixes that target it need a manual change: apply them on the twin by hand, then re-test.",
  already_on: "The twin already has every fix CyberDitto knows for this technique. Detect it instead.",
  no_fix: "No setting in CyberDitto's catalog prevents this technique. Detect it instead.",
};
