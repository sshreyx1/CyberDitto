import { ClipboardCheck, Crosshair, Grid3x3, LayoutDashboard, Layers, MessagesSquare, Server, Settings, type LucideIcon } from "lucide-react";

export interface NavItem {
  href: string;
  label: string;
  icon: LucideIcon;
  /** Second key of the `g <key>` go-to shortcut. */
  goKey: string;
  /** Extra terms the command palette should match on. */
  keywords?: string[];
  /** Shown only when this optional feature is enabled on the server. */
  feature?: Feature;
}

export type Feature = "copilot";
export type Features = Partial<Record<Feature, boolean>>;

export interface NavSection {
  label: string | null;
  items: NavItem[];
}

// MASTER_PLAN §8.3. Only routes that exist are linked: Gaps and Reports
// live inside an assessment for now. Optional features are hidden until
// the server says they're on.
export const NAV: NavSection[] = [
  {
    label: null,
    items: [{ href: "/overview", label: "Home", icon: LayoutDashboard, goKey: "o", keywords: ["home", "dashboard", "posture"] }],
  },
  {
    label: "Your machines",
    items: [
      { href: "/assets", label: "Machines", icon: Server, goKey: "a", keywords: ["machines", "snapshots", "collector"] },
      { href: "/twins", label: "Twins", icon: Layers, goKey: "t", keywords: ["lab", "vm", "build"] },
    ],
  },
  {
    label: "Test",
    items: [
      { href: "/assessments", label: "Checks", icon: ClipboardCheck, goKey: "s", keywords: ["compliance", "controls", "findings", "gaps", "reports"] },
      { href: "/emulation", label: "Attack & verify", icon: Crosshair, goKey: "e", keywords: ["attack", "runs", "atomic", "scenario"] },
      { href: "/attack", label: "Coverage map", icon: Grid3x3, goKey: "m", keywords: ["matrix", "heatmap", "techniques", "mitre"] },
    ],
  },
  {
    label: "Assist",
    items: [{ href: "/copilot", label: "Ditto", icon: MessagesSquare, goKey: "c", keywords: ["ask", "chat", "assistant", "explain"], feature: "copilot" }],
  },
  {
    label: "Workspace",
    items: [
      {
        href: "/settings",
        label: "Settings",
        icon: Settings,
        goKey: "x",
        keywords: ["account", "password", "members", "team", "invite", "roles", "api tokens", "mcp"],
      },
    ],
  },
];

/** The navigation with disabled optional features left out. */
export function visibleNav(features: Features): NavSection[] {
  return NAV.map((s) => ({ ...s, items: s.items.filter((i) => !i.feature || features[i.feature]) })).filter((s) => s.items.length > 0);
}

export const NAV_ITEMS: NavItem[] = NAV.flatMap((s) => s.items);

/** Route segments that are pages of their own (and so link in breadcrumbs). */
export const SECTION_LABELS: Record<string, string> = Object.fromEntries(NAV_ITEMS.map((i) => [i.href.slice(1), i.label]));
