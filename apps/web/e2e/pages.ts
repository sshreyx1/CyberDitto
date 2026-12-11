import { assessments, assets, baselineValidations, runs } from "./fixtures/data";

export interface PageCase {
  name: string;
  path: string;
  /** Accessible heading (or other text) that proves the page rendered with data. */
  ready: string | RegExp;
  /** Pages outside the console shell. */
  standalone?: boolean;
}

export const PAGES: PageCase[] = [
  { name: "login", path: "/login", ready: "Sign in", standalone: true },
  { name: "setup", path: "/setup", ready: "Create the owner account", standalone: true },
  { name: "overview", path: "/overview", ready: "Top gaps" },
  { name: "assets", path: "/assets", ready: "lab-ws-01" },
  { name: "asset-detail", path: `/assets/${assets[0]!.id}`, ready: "Assessment history" },
  { name: "twins", path: "/twins", ready: "Build log" },
  { name: "assessments", path: "/assessments", ready: "native 1.4.0" },
  { name: "assessment-detail", path: `/assessments/${assessments[0]!.id}`, ready: "CD-LSA-001" },
  { name: "assessment-diff", path: `/assessments/${assessments[0]!.id}/diff?against=${assessments[1]!.id}`, ready: "Controls that changed status" },
  { name: "emulation", path: "/emulation", ready: "4 · Review and start" },
  { name: "emulation-history", path: "/emulation?view=history", ready: "Run history" },
  { name: "run-detail", path: `/emulation/runs/${runs[1]!.id}`, ready: "How the twin's defences held up" },
  { name: "run-live", path: `/emulation/runs/${runs[0]!.id}`, ready: "waiting for results" },
  { name: "attack", path: "/attack", ready: "Where attacks got through" },
  { name: "attack-matrix", path: "/attack?view=matrix", ready: "Credential Access" },
  { name: "threat-groups", path: "/attack/groups", ready: "APT28" },
  { name: "threat-group-detail", path: "/attack/groups?group=G0007", ready: "Run the tests for this group's techniques" },
  { name: "baselines", path: "/emulation/baselines", ready: "1 · Propose a baseline" },
  { name: "baselines-past", path: "/emulation/baselines?view=past", ready: "Workstation baseline v4" },
  { name: "baseline-result", path: `/emulation/baselines/${baselineValidations[0]!.run_id}`, ready: "Roll-out verdict" },
  { name: "settings-members", path: "/settings?tab=members", ready: "analyst@example.test" },
  { name: "invite", path: "/invite", ready: "This invite can't be used", standalone: true },
];

/** Public site pages: path and the text of their h1. */
export const SITE_PAGES: { name: string; path: string; h1: string | RegExp }[] = [
  { name: "home", path: "/", h1: "Attack your twin, not your production." },
  { name: "product", path: "/product", h1: "A security assessment you can rerun on a copy." },
  { name: "how-it-works", path: "/how-it-works", h1: "Six steps, one machine, zero attacks on production." },
  { name: "security", path: "/security", h1: /stricter than the machines it tests/ },
  { name: "changelog", path: "/changelog", h1: "What changed, and when." },
  { name: "about", path: "/about", h1: "Proof over guesses." },
  { name: "blog", path: "/blog", h1: "Notes from the build." },
  { name: "blog-post", path: "/blog/closing-the-loop", h1: /./ },
  { name: "docs", path: "/docs", h1: "Quickstart" },
  { name: "docs-outcomes", path: "/docs/outcome-classification", h1: "Outcome classification" },
];
