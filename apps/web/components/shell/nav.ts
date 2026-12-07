import { ClipboardCheck, Crosshair, Grid3x3, LayoutDashboard, Layers, Server, type LucideIcon } from "lucide-react";

export interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  /** Second key of the `g <key>` go-to shortcut. */
  goKey: string;
  /** Extra terms the command palette should match on. */
  keywords?: string[];
}

export interface NavSection {
  label: string | null;
  items: NavItem[];
}

// MASTER_PLAN §8.3. Only routes that exist are linked: Gaps and Reports
// live inside an assessment for now; Copilot and Settings are added by
// their own tracks when their pages land.
export const NAV: NavSection[] = [
  {
    label: null,
    items: [{ href: "/overview", label: "Overview", icon: LayoutDashboard, goKey: "o", keywords: ["home", "dashboard", "posture"] }],
  },
  {
    label: "Inventory",
    items: [
      { href: "/assets", label: "Assets", icon: Server, goKey: "a", keywords: ["machines", "snapshots", "collector"] },
      { href: "/twins", label: "Twins", icon: Layers, goKey: "t", keywords: ["lab", "vm", "build"] },
    ],
  },
  {
    label: "Validate",
    items: [
      { href: "/assessments", label: "Assessments", icon: ClipboardCheck, goKey: "s", keywords: ["compliance", "controls", "findings", "gaps", "reports"] },
      { href: "/emulation", label: "Emulation", icon: Crosshair, goKey: "e", keywords: ["attack", "runs", "atomic", "scenario"] },
      { href: "/attack", label: "ATT&CK", icon: Grid3x3, goKey: "m", keywords: ["matrix", "heatmap", "techniques", "mitre"] },
    ],
  },
];

export const NAV_ITEMS: NavItem[] = NAV.flatMap((s) => s.items);

/** Route segments that are pages of their own (and so link in breadcrumbs). */
export const SECTION_LABELS: Record<string, string> = Object.fromEntries(NAV_ITEMS.map((i) => [i.href.slice(1), i.label]));
