// "Tests to run next" after a run: fixed rules over the pinned catalog,
// so the same run, catalog and gaps always give the same suggestions.
// The output is catalog test IDs with a one-line reason each; nothing runs
// until an approver starts it on the Attack & verify page.
import type { AttackCatalog, CatalogTest, EmulationRun, Execution, Gap, Outcome } from "@/lib/api";
import { TACTICS, tacticsFor, techniqueName } from "@/lib/attack";

export type SuggestionRule = "variant" | "gap" | "follow_on";

export interface Suggestion {
  guid: string;
  testName: string;
  techniqueId: string;
  riskTier: CatalogTest["risk_tier"];
  rule: SuggestionRule;
  reason: string;
}

/** What an attacker who got this far typically tries next (ATT&CK tactic order, Windows host view). */
export const FOLLOW_ON: Record<string, string[]> = {
  "initial-access": ["execution", "persistence"],
  execution: ["persistence", "privilege-escalation"],
  persistence: ["privilege-escalation", "stealth"],
  "privilege-escalation": ["credential-access", "defense-impairment"],
  stealth: ["credential-access", "discovery"],
  "defense-impairment": ["credential-access", "discovery"],
  "credential-access": ["lateral-movement", "discovery"],
  discovery: ["lateral-movement", "collection"],
  "lateral-movement": ["collection", "credential-access"],
  collection: ["exfiltration", "command-and-control"],
  "command-and-control": ["exfiltration"],
};

const CONCLUSIVE: Outcome[] = ["blocked", "detected", "logged", "missed"];
const GOT_THROUGH: Outcome[] = ["detected", "logged", "missed"];
const PER_TECHNIQUE_VARIANTS = 2;
export const MAX_SUGGESTIONS = 12;

/** Benign first, then technique, name and ID: a stable order with the least disruptive test first. */
function byPreference(a: CatalogTest, b: CatalogTest): number {
  return (
    Number(a.risk_tier !== "benign") - Number(b.risk_tier !== "benign") ||
    a.technique_id.localeCompare(b.technique_id) ||
    a.name.localeCompare(b.name) ||
    a.guid.localeCompare(b.guid)
  );
}

const tacticName = (s: string) => TACTICS.find((t) => t.shortname === s)?.name ?? s;

/** Tests for a technique: the same ID, or its sub-techniques when it is a parent. */
function testsFor(techniqueId: string, tests: CatalogTest[]): CatalogTest[] {
  const parent = !techniqueId.includes(".");
  return tests.filter((t) => t.technique_id === techniqueId || (parent && t.technique_id.startsWith(`${techniqueId}.`)));
}

export interface NextTestsInput {
  run: EmulationRun;
  catalog: AttackCatalog;
  /** Executions from every run on this machine's twins, this run included. */
  history: Pick<Execution, "technique_id" | "outcome">[];
  /** Failed controls from the assessment the twin was built from. */
  gaps: Gap[];
}

export function nextTests({ run, catalog, history, gaps }: NextTestsInput): Suggestion[] {
  const inRun = new Set(run.test_guids);
  const tests = catalog.tests.filter((t) => !inRun.has(t.guid)).sort(byPreference);
  const resulted = new Set(history.filter((e) => CONCLUSIVE.includes(e.outcome)).map((e) => e.technique_id));
  const hasResult = (techniqueId: string) => [...resulted].some((r) => r === techniqueId || r.startsWith(`${techniqueId}.`));
  const out: Suggestion[] = [];
  const taken = new Set<string>();
  const add = (t: CatalogTest, rule: SuggestionRule, reason: string) => {
    if (taken.has(t.guid) || out.length >= MAX_SUGGESTIONS) return false;
    taken.add(t.guid);
    out.push({ guid: t.guid, testName: t.name, techniqueId: t.technique_id, riskTier: t.risk_tier, rule, reason });
    return true;
  };

  // The result that counts per test: after the fixes if the run re-tested, else before.
  const final = new Map<string, Execution>();
  run.executions.forEach((e) => {
    const prev = final.get(e.test_guid);
    if (!prev || e.phase === "after") final.set(e.test_guid, e);
  });
  const results = [...final.values()].sort((a, b) => a.technique_id.localeCompare(b.technique_id) || a.test_guid.localeCompare(b.test_guid));

  // 1. A blocked technique: does another variant of it get past the block?
  const blocked = [...new Map(results.filter((e) => e.outcome === "blocked").map((e) => [e.technique_id, e])).values()];
  blocked.forEach((e) => {
    let n = 0;
    tests
      .filter((t) => t.technique_id === e.technique_id)
      .forEach((t) => {
        if (n >= PER_TECHNIQUE_VARIANTS) return;
        const when = e.phase === "after" ? "after the fixes" : "on the twin";
        if (add(t, "variant", `${e.technique_id} was blocked ${when}. Does this variant get past the same defence?`)) n++;
      });
  });

  // 2. No result yet for a technique a failed control on this machine is meant to stop.
  gaps.forEach((g) =>
    g.techniques.forEach((gt) => {
      // Both the API's evidence for this gap and the runs seen here must show no result.
      if (gt.evidence !== "untested" || hasResult(gt.technique_id)) return;
      const t = testsFor(gt.technique_id, tests)[0];
      if (t) add(t, "gap", `No result yet for ${gt.technique_id}, and ${g.control_id} (${g.title}) failed on this machine. Shows what that gap lets through.`);
    }),
  );

  // 3. Got through: test the tactic an attacker would move to next.
  const through = [...new Map(results.filter((e) => GOT_THROUGH.includes(e.outcome)).map((e) => [e.technique_id, e])).values()];
  const nextTactics = new Map<string, string>();
  through.forEach((e) =>
    tacticsFor(e.technique_id).forEach((tac) => (FOLLOW_ON[tac] ?? []).forEach((n) => !nextTactics.has(n) && nextTactics.set(n, e.technique_id))),
  );
  [...nextTactics.entries()]
    .sort((a, b) => TACTICS.findIndex((t) => t.shortname === a[0]) - TACTICS.findIndex((t) => t.shortname === b[0]))
    .forEach(([tac, from]) => {
      const e = final.get(results.find((r) => r.technique_id === from)!.test_guid)!;
      const t = tests.find((x) => tacticsFor(x.technique_id).includes(tac) && !hasResult(x.technique_id) && !taken.has(x.guid));
      if (t) {
        add(
          t,
          "follow_on",
          `${from} got through (${e.outcome}). ${tacticName(tac)} is a likely next step, and ${techniqueName(t.technique_id, t.technique_name)} has no result yet.`,
        );
      }
    });

  return out;
}

export const RULE_TEXT: Record<SuggestionRule, { title: string; explain: string }> = {
  variant: {
    title: "Variants of a blocked technique",
    explain: "A block can be specific to one tool or command line. Another test of the same technique shows whether the defence holds for the technique or only for that one variant.",
  },
  gap: {
    title: "Untested techniques behind a failed control",
    explain: "A control that failed on this machine is meant to stop these techniques, and no run has a clear result for them yet. Testing them turns a failed check into evidence.",
  },
  follow_on: {
    title: "What an attacker would try next",
    explain: "These attacks got through, so the next tactic in an intrusion (for example lateral movement after credential access) is worth testing. Only techniques with no result yet are picked.",
  },
};
