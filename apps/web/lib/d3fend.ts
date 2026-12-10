// MITRE D3FEND labels for CyberDitto's controls and the fixes that share
// their IDs. Which D3FEND technique a control implements is CyberDitto's own
// reviewed choice; "counters" holds only the ATT&CK techniques D3FEND's own
// mapping links to that D3FEND technique. Data: lib/data/d3fend.json, built
// by scripts/attack-data/extract_d3fend.py from a pinned D3FEND release
// (docs/adr/0024). D3FEND: MIT licence, © The MITRE Corporation.
import data from "@/lib/data/d3fend.json";
import { relatedTechnique } from "@/lib/fix-plan";

export interface D3fendTechnique {
  id: string;
  name: string;
  tactic: string | null;
  url: string;
}

export interface D3fendLabel {
  techniques: D3fendTechnique[];
  why: string;
  /** ATT&CK techniques (in context) that D3FEND agrees one of the techniques counters, with which ones. */
  counters: { attack: string; d3fend: string[] }[];
  /** The control's ATT&CK links in context that D3FEND's mapping doesn't confirm. */
  unconfirmed: string[];
}

const TECHNIQUES: Record<string, { name: string; tactic: string | null; url: string }> = data.techniques;
const CONTROLS: Record<string, { d3fend: string[]; why: string; attack: string[]; counters: Record<string, string[]> }> = data.controls;
const ATTACK_NAMES: Record<string, string> = data.attack_names;

/** ATT&CK name for a technique a control links to, from the pinned release. */
export function attackName(id: string): string {
  return ATTACK_NAMES[id] ?? id;
}

export const D3FEND_RELEASE = { version: data.d3fend_version, releaseDate: data.release_date, sha256: data.ontology_sha256 };

export function d3fendTechnique(id: string): D3fendTechnique | undefined {
  const t = TECHNIQUES[id];
  return t ? { id, ...t } : undefined;
}

/**
 * The D3FEND label for a control. With `attack`, only the control's ATT&CK
 * links related to that technique (equal, parent or sub-technique) are
 * considered, so the label speaks to the attack on screen.
 */
export function d3fendFor(controlId: string, attack?: string | string[]): D3fendLabel | null {
  const c = CONTROLS[controlId];
  if (!c) return null;
  const ctx = attack === undefined ? null : Array.isArray(attack) ? attack : [attack];
  const links = ctx ? c.attack.filter((a) => ctx.some((x) => relatedTechnique(a, x))) : c.attack;
  return {
    techniques: c.d3fend.map((id) => d3fendTechnique(id)).filter((t): t is D3fendTechnique => !!t),
    why: c.why,
    counters: links.filter((a) => c.counters[a]?.length).map((a) => ({ attack: a, d3fend: c.counters[a]! })),
    unconfirmed: links.filter((a) => !c.counters[a]?.length),
  };
}

/** One line for exports: "Implements D3FEND D3-X (name), which counters ATT&CK T…". */
export function d3fendSentence(controlId: string, attack?: string | string[]): string | null {
  const l = d3fendFor(controlId, attack);
  if (!l || l.techniques.length === 0) return null;
  const what = l.techniques.map((t) => `${t.id} (${t.name})`).join(" and ");
  const counters = l.counters.map((c) => c.attack);
  return `Implements D3FEND ${what}${counters.length ? `, which counters ATT&CK ${counters.join(", ")}` : ""}.`;
}
