// Threat-group coverage: how much of a MITRE ATT&CK group's published
// technique list the pinned catalog can test, and what the twins showed.
//
// This is technique overlap, not an emulation of the group: the catalog's
// Atomic Red Team tests are generic implementations of a technique, not the
// group's own tools, infrastructure or tradecraft.
//
// Data: lib/data/attack-groups.json, extracted from a pinned ATT&CK release
// by scripts/attack-data/extract_attack_groups.py (docs/adr/0024). MITRE
// ATT&CK® © The MITRE Corporation, reproduced under its terms of use.
import data from "@/lib/data/attack-groups.json";
import type { CatalogTest, Execution, Outcome } from "@/lib/api";
import { OUTCOME_RANK } from "@/lib/status";

export interface ThreatGroup {
  id: string;
  name: string;
  aliases: string[];
  summary: string;
  url: string;
  techniques: string[];
}

export interface GroupTactic {
  id: string;
  shortname: string;
  name: string;
}

export const ATTACK_RELEASE = {
  version: data.attack_version,
  tag: data.tag,
  commit: data.commit,
  sha256: data.sha256,
  modified: data.modified,
  copyright: data.copyright,
  terms: data.terms,
  source: data.source,
};

export const GROUPS: ThreatGroup[] = data.groups;
export const GROUP_TACTICS: GroupTactic[] = data.tactics;
const TECHNIQUES: Record<string, { name: string; tactics: string[] }> = data.techniques;

export function groupById(id: string | null | undefined): ThreatGroup | undefined {
  return id ? GROUPS.find((g) => g.id === id) : undefined;
}

/** Name and tactics from the pinned release; a sub-technique reads "Parent: Sub". */
export function attackTechnique(id: string): { name: string; tactics: string[] } {
  const own = TECHNIQUES[id];
  const parentId = id.split(".")[0] ?? id;
  const parent = id.includes(".") ? TECHNIQUES[parentId] : undefined;
  if (own && parent) return { name: `${parent.name}: ${own.name}`, tactics: own.tactics.length ? own.tactics : parent.tactics };
  if (own) return own;
  return { name: id, tactics: parent?.tactics ?? [] };
}

/**
 * Catalog tests that exercise a group's technique: the same ID, or, when
 * the group is listed against a parent technique, any of its sub-techniques
 * (a sub-technique is one way of doing the parent).
 */
export function testsForTechnique(techniqueId: string, tests: CatalogTest[]): CatalogTest[] {
  const parent = !techniqueId.includes(".");
  return tests.filter((t) => t.technique_id === techniqueId || (parent && t.technique_id.startsWith(`${techniqueId}.`)));
}

const CONCLUSIVE: Outcome[] = ["blocked", "detected", "logged", "missed"];
const rank = (o: Outcome) => OUTCOME_RANK.indexOf(o);

/**
 * The weakest conclusive result per catalog technique: if one test of a
 * technique was blocked and another missed, the technique got through.
 * Errors, skips and not-run tests don't count as a result.
 */
export function weakestOutcomes(executions: Pick<Execution, "technique_id" | "outcome">[]): Map<string, Outcome> {
  const out = new Map<string, Outcome>();
  executions.forEach((e) => {
    if (!CONCLUSIVE.includes(e.outcome)) return;
    const prev = out.get(e.technique_id);
    if (!prev || rank(e.outcome) > rank(prev)) out.set(e.technique_id, e.outcome);
  });
  return out;
}

export interface TechniqueCoverage {
  id: string;
  name: string;
  tactics: string[];
  tests: CatalogTest[];
  /** Weakest result across the catalog techniques that test it, if any ran. */
  outcome: Outcome | null;
}

export interface GroupCoverage {
  group: ThreatGroup;
  techniques: TechniqueCoverage[];
  total: number;
  testable: number;
  tested: number;
  counts: Record<"blocked" | "detected" | "logged" | "missed", number>;
}

export function groupCoverage(group: ThreatGroup, tests: CatalogTest[], outcomes: Map<string, Outcome>): GroupCoverage {
  const counts = { blocked: 0, detected: 0, logged: 0, missed: 0 };
  const techniques = group.techniques.map((id) => {
    const t = attackTechnique(id);
    const own = testsForTechnique(id, tests);
    let outcome: Outcome | null = null;
    const ids = new Set([id, ...own.map((x) => x.technique_id)]);
    ids.forEach((tid) => {
      const o = outcomes.get(tid);
      if (o && (!outcome || rank(o) > rank(outcome))) outcome = o;
    });
    const result = outcome as Outcome | null;
    if (result && result in counts) counts[result as keyof typeof counts]++;
    return { id, name: t.name, tactics: t.tactics, tests: own, outcome: result };
  });
  return {
    group,
    techniques,
    total: techniques.length,
    testable: techniques.filter((t) => t.tests.length > 0).length,
    tested: techniques.filter((t) => t.outcome !== null).length,
    counts,
  };
}

export function percent(part: number, whole: number): number {
  return whole === 0 ? 0 : Math.round((part / whole) * 100);
}

/**
 * The catalog tests to preselect for a group, deterministically: one test
 * per testable technique (benign before intrusive, then by name), untested
 * techniques first, up to the per-run limit. A technique already covered by
 * a test picked for a related one (parent and sub-technique) adds nothing;
 * `left` counts the techniques the limit pushed into another run. The approver still reviews
 * and starts the run on the Attack & verify page.
 */
export function pickGroupTests(cov: GroupCoverage, limit: number): { tests: CatalogTest[]; techniques: number; left: number } {
  const order = (a: CatalogTest, b: CatalogTest) =>
    Number(a.risk_tier !== "benign") - Number(b.risk_tier !== "benign") || a.name.localeCompare(b.name) || a.guid.localeCompare(b.guid);
  const candidates = cov.techniques
    .filter((t) => t.tests.length > 0)
    .sort((a, b) => Number(a.outcome !== null) - Number(b.outcome !== null) || a.id.localeCompare(b.id));
  const picked: CatalogTest[] = [];
  const seen = new Set<string>();
  let left = 0;
  for (const t of candidates) {
    // Already exercised by a test picked for a related technique (a parent and its sub-technique).
    if (t.tests.some((x) => seen.has(x.guid))) continue;
    const first = [...t.tests].sort(order)[0]!;
    if (picked.length >= limit) {
      left++;
      continue;
    }
    picked.push(first);
    seen.add(first.guid);
  }
  return { tests: picked, techniques: candidates.length, left };
}

/** The Attack & verify link that preselects tests (an approver still starts the run). */
export function preselectHref(guids: string[], source: string, twinId?: string): string {
  const q = new URLSearchParams();
  if (twinId) q.set("twin", twinId);
  q.set("tests", guids.join(","));
  q.set("source", source);
  return `/emulation?${q.toString()}`;
}
