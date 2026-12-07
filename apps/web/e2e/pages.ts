import { assessments, assets, runs } from "./fixtures/data";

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
  { name: "emulation", path: "/emulation", ready: "3 · Authorise and run" },
  { name: "run-detail", path: `/emulation/runs/${runs[1]!.id}`, ready: "Run console" },
  { name: "run-live", path: `/emulation/runs/${runs[0]!.id}`, ready: "waiting for results" },
  { name: "attack", path: "/attack", ready: "Credential Access" },
];
