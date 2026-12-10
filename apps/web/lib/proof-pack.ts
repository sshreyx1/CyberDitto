// Export-only evidence bundles. A proof pack is a JSON file with a run's
// before/after outcomes, the evidence rows, the fixes with their proof and
// rollback, and SHA-256 hashes so a reviewer can tell if it was edited.
// Issue text is Markdown or CSV ready to paste into Jira or GitHub Issues.
// Everything is built in the browser and saved as a download: nothing is
// sent anywhere.
import type { Assessment, EmulationRun, Execution, RemediationFix, RemediationPlan } from "@/lib/api";
import type { FixPlan } from "@/lib/fix-plan";
import { VERDICT_TEXT } from "@/lib/fix-plan";
import { d3fendFor, d3fendSentence, D3FEND_RELEASE } from "@/lib/d3fend";
import { saveBlob } from "@/lib/format";

export const PROOF_PACK_FORMAT = "cyberditto.proof-pack/v1";

/** JSON with object keys sorted at every level: the same data always gives the same bytes. */
export function canonicalJson(value: unknown): string {
  if (value === null || typeof value !== "object") return JSON.stringify(value) ?? "null";
  if (Array.isArray(value)) return `[${value.map((v) => canonicalJson(v === undefined ? null : v)).join(",")}]`;
  const obj = value as Record<string, unknown>;
  const keys = Object.keys(obj)
    .filter((k) => obj[k] !== undefined)
    .sort();
  return `{${keys.map((k) => `${JSON.stringify(k)}:${canonicalJson(obj[k])}`).join(",")}}`;
}

export async function sha256Hex(data: string | ArrayBuffer): Promise<string> {
  const bytes = typeof data === "string" ? new TextEncoder().encode(data) : new Uint8Array(data);
  const digest = await crypto.subtle.digest("SHA-256", bytes);
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
}

export const ROLLBACK_TEXT =
  "The fix script dry-runs by default. With -Apply it first saves each setting's previous value to a rollback file next to the script, then applies and verifies each fix. Run the same script with -Rollback <rollback file> to put the saved values back. CyberDitto never runs it on a machine.";

export interface ProofPackInput {
  run: EmulationRun;
  assessment: Pick<Assessment, "id" | "snapshot_id" | "created_at"> | null;
  plan: RemediationPlan | null;
  /** The fix script exactly as downloaded, so its hash can be recorded. */
  script?: { filename: string; text: string; onlyProven: boolean } | null;
  /** Limit the pack to one fix and the attacks it targets. */
  controlId?: string;
}

function fixEntry(f: RemediationFix) {
  const d = d3fendFor(f.control_id);
  return {
    control_id: f.control_id,
    summary: f.summary,
    proof: f.proof,
    reboot_required: f.reboot_required,
    risk: f.risk,
    attacks: f.attacks,
    d3fend: d
      ? {
          version: D3FEND_RELEASE.version,
          techniques: d.techniques.map((t) => ({ id: t.id, name: t.name, tactic: t.tactic })),
          counters_attack: d.counters.map((c) => c.attack),
          statement: d3fendSentence(f.control_id),
        }
      : null,
  };
}

/** Builds the pack and fills in its hashes. */
export async function buildProofPack(input: ProofPackInput) {
  const { run, assessment, plan, script, controlId } = input;
  const fixes = [...(plan?.automated ?? []), ...(plan?.skipped ?? [])].filter((f) => !controlId || f.control_id === controlId);
  const scope = controlId ? new Set(fixes.flatMap((f) => f.attacks.map((a) => a.technique_id))) : null;
  const tests = run.verification?.tests ?? [];
  const keep = (e: Pick<Execution, "technique_id">) => !scope || scope.has(e.technique_id);

  const before = new Map(run.executions.filter((e) => e.phase !== "after").map((e) => [e.test_guid, e]));
  const after = new Map(run.executions.filter((e) => e.phase === "after").map((e) => [e.test_guid, e]));
  const outcomes = [...before.values()].filter(keep).map((e) => {
    const t = tests.find((x) => x.test_guid === e.test_guid);
    return {
      test_guid: e.test_guid,
      technique_id: e.technique_id,
      test_name: e.test_name,
      before: e.outcome,
      after: t?.after ?? after.get(e.test_guid)?.outcome ?? null,
      improved: t?.improved ?? null,
      credited_fixes: t?.fixes ?? [],
    };
  });

  const evidence = await Promise.all(
    run.executions.filter(keep).map(async (e) => {
      const row = {
        test_guid: e.test_guid,
        technique_id: e.technique_id,
        test_name: e.test_name,
        risk_tier: e.risk_tier,
        phase: e.phase ?? "before",
        outcome: e.outcome,
        detail: e.detail,
        started_at: e.started_at,
        finished_at: e.finished_at,
        evidence: e.evidence,
      };
      return { ...row, sha256: await sha256Hex(canonicalJson(row)) };
    }),
  );

  const pack = {
    format: PROOF_PACK_FORMAT,
    generated_at: new Date().toISOString(),
    note: "Exported from the CyberDitto console. Built in the browser and saved locally; nothing was sent anywhere. Results come from a lab twin, not the real machine.",
    scope: controlId ? { fix: controlId } : { run: run.id },
    run: {
      id: run.id,
      twin_id: run.twin_id,
      scenario: run.scenario_id || "custom",
      status: run.status,
      provider: run.provider,
      catalog: `${run.catalog_source}@${run.catalog_commit}`,
      authorised_by: run.authorised_by,
      authorisation_statement: run.authorisation_statement,
      verify_fixes: !!run.verify_fixes,
      created_at: run.created_at,
      finished_at: run.finished_at,
      preflight: run.preflight.map((c) => ({ id: c.id, passed: c.passed, detail: c.detail })),
    },
    assessment: assessment ? { id: assessment.id, snapshot_id: assessment.snapshot_id, created_at: assessment.created_at } : null,
    verification: run.verification
      ? {
          status: run.verification.status,
          score_before: run.verification.score_before,
          score_after: run.verification.score_after,
          fixes_applied: run.verification.fixes_applied,
          fixes_failed: run.verification.fixes_failed,
          controls: run.verification.controls.filter((c) => !controlId || c.control_id === controlId),
        }
      : null,
    outcomes,
    evidence,
    fixes: fixes.map(fixEntry),
    rollback: {
      how: ROLLBACK_TEXT,
      script: script ? { filename: script.filename, only_proven: script.onlyProven, sha256: await sha256Hex(script.text) } : null,
    },
    hashes: {
      algorithm: "SHA-256",
      canonical_form: "JSON with keys sorted, no whitespace",
      evidence_rows: "each evidence row's sha256 covers the row without its sha256 field",
      pack: "pack_sha256 covers this whole document with hashes.pack_sha256 set to an empty string",
      pack_sha256: "",
    },
  };
  pack.hashes.pack_sha256 = await sha256Hex(canonicalJson(pack));
  return pack;
}

export type ProofPack = Awaited<ReturnType<typeof buildProofPack>>;

// --- Issue text ---

export interface Issue {
  kind: "proven_fix" | "gap";
  title: string;
  body: string;
  labels: string[];
  control: string;
  attack: string[];
  d3fend: string[];
}

export interface IssueContext {
  plan: RemediationPlan | null;
  /** Console links point here (the page's own origin). */
  origin: string;
  assessmentId?: string;
  run?: EmulationRun | null;
  fixPlan?: FixPlan | null;
}

const proven = (f: RemediationFix) => f.proof === "attack" || f.proof === "twin";
const PROOF_TEXT: Record<RemediationFix["proof"], string> = {
  attack: "Proven against an attack in a twin",
  twin: "Confirmed in a twin (its check passed after the fix)",
  not_effective: "Applied in a twin, but its check still failed",
  untested: "Not tried in a twin yet",
};

function attackLines(f: RemediationFix): string[] {
  return f.attacks.map((a) => `- ${a.technique_id} ${a.test_name}: ${a.before} before the fix, ${a.after} after`);
}

/** One issue per proven fix, and one per gap (a failed control without a proven fix, or an attack that still gets through). */
export function buildIssues(ctx: IssueContext): Issue[] {
  const { plan, origin, assessmentId, run, fixPlan } = ctx;
  const link = (path: string) => `${origin}${path}`;
  const where = [
    assessmentId ? `Assessment: ${link(`/assessments/${assessmentId}#remediation`)}` : null,
    plan?.verified ? `Proving run: ${link(`/emulation/runs/${plan.verified.run_id}`)}` : run ? `Run: ${link(`/emulation/runs/${run.id}`)}` : null,
  ].filter((x): x is string => !!x);
  const issues: Issue[] = [];
  const all = [...(plan?.automated ?? []), ...(plan?.skipped ?? [])];

  all.filter(proven).forEach((f) => {
    const d = d3fendFor(f.control_id);
    const body = [
      `**Fix:** ${f.summary} (${f.control_id})`,
      `**Proof:** ${PROOF_TEXT[f.proof]}.`,
      ...(f.attacks.length ? ["**Attacks it changed in the twin:**", ...attackLines(f)] : []),
      ...(d3fendSentence(f.control_id) ? [`**D3FEND:** ${d3fendSentence(f.control_id)}`] : []),
      `**Reboot required:** ${f.reboot_required ? "yes" : "no"}`,
      ...(f.risk ? [`**Risk:** ${f.risk}`] : []),
      `**Rollback:** ${ROLLBACK_TEXT}`,
      ...where,
    ].join("\n\n");
    issues.push({
      kind: "proven_fix",
      title: `Apply proven fix ${f.control_id}: ${f.summary}`,
      body,
      labels: ["security", "cyberditto", "proven-fix"],
      control: f.control_id,
      attack: [...new Set(f.attacks.map((a) => a.technique_id))],
      d3fend: d?.techniques.map((t) => t.id) ?? [],
    });
  });

  all.filter((f) => !proven(f)).forEach((f) => {
    const d = d3fendFor(f.control_id);
    issues.push({
      kind: "gap",
      title: `Gap ${f.control_id}: ${f.summary} (fix not proven yet)`,
      body: [
        `**Failed control:** ${f.control_id}. Reviewed fix: ${f.summary}.`,
        `**Status:** ${PROOF_TEXT[f.proof]}. Re-test it in a twin with "Prove the fixes" on before rolling it out.`,
        ...(d3fendSentence(f.control_id) ? [`**D3FEND:** ${d3fendSentence(f.control_id)}`] : []),
        ...(f.risk ? [`**Risk:** ${f.risk}`] : []),
        ...where,
      ].join("\n\n"),
      labels: ["security", "cyberditto", "gap"],
      control: f.control_id,
      attack: [...new Set(f.attacks.map((a) => a.technique_id))],
      d3fend: d?.techniques.map((t) => t.id) ?? [],
    });
  });

  (plan?.manual ?? []).forEach((m) => {
    const d = d3fendFor(m.control_id);
    issues.push({
      kind: "gap",
      title: `Gap ${m.control_id}: ${m.title}`,
      body: [
        `**Failed control:** ${m.control_id}, ${m.title}.`,
        `**Manual fix:** ${m.remediation}`,
        ...(d3fendSentence(m.control_id) ? [`**D3FEND:** ${d3fendSentence(m.control_id)}`] : []),
        ...where,
      ].join("\n\n"),
      labels: ["security", "cyberditto", "gap", "manual"],
      control: m.control_id,
      attack: [],
      d3fend: d?.techniques.map((t) => t.id) ?? [],
    });
  });

  // Attacks this run saw get through that no setting in the catalog stops.
  (fixPlan?.rows ?? [])
    .filter((r) => r.verdict !== "fixed" && r.verdict !== "improved_unexplained" && r.verdict !== "can_apply" && r.verdict !== "manual")
    .forEach((r) => {
      issues.push({
        kind: "gap",
        title: `Gap ${r.techniqueId}: "${r.testName}" got through (${r.after ?? r.before})`,
        body: [
          `**Attack:** ${r.techniqueId} ${r.testName}, ${r.before}${r.after ? ` before the fixes, ${r.after} after` : ""}.`,
          `**What it means:** ${VERDICT_TEXT[r.verdict]}`,
          ...(r.counters.length ? [`**Related settings:** ${r.counters.map((c) => `${c.controlId} ${c.title}`).join("; ")}`] : []),
          ...where,
        ].join("\n\n"),
        labels: ["security", "cyberditto", "gap", "detection"],
        control: "",
        attack: [r.techniqueId],
        d3fend: [],
      });
    });
  return issues;
}

export function issuesMarkdown(issues: Issue[], heading: string): string {
  const parts = [
    `# ${heading}`,
    "",
    `${issues.length} issue${issues.length === 1 ? "" : "s"}, exported from CyberDitto. Paste each section into a new Jira or GitHub issue. Results come from a lab twin, not the real machine.`,
  ];
  issues.forEach((i) => {
    parts.push("", "---", "", `## ${i.title}`, "", `Labels: ${i.labels.join(", ")}`, "", i.body);
  });
  return `${parts.join("\n")}\n`;
}

/** A CSV cell, quoted, with spreadsheet formula prefixes neutralised. */
function cell(v: string): string {
  const safe = /^[=+\-@\t\r]/.test(v) ? `'${v}` : v;
  return `"${safe.replace(/"/g, '""')}"`;
}

/** Jira's CSV import maps Summary, Description and Labels; the other columns are for reference. */
export function issuesCsv(issues: Issue[]): string {
  const rows = [["Summary", "Description", "Labels", "Issue Type", "Control", "ATT&CK", "D3FEND"]];
  issues.forEach((i) => rows.push([i.title, i.body, i.labels.join(" "), "Task", i.control, i.attack.join(" "), i.d3fend.join(" ")]));
  return `${rows.map((r) => r.map(cell).join(",")).join("\r\n")}\r\n`;
}

export function downloadText(text: string, filename: string, type: string): void {
  saveBlob(new Blob([text], { type }), filename);
}
