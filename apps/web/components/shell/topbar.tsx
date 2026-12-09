"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Fragment, type ReactNode } from "react";
import { ChevronRight, CircleQuestionMark, Moon, Sun } from "lucide-react";
import { IconButton, Kbd, Tooltip } from "@cyberditto/ui";
import { useTheme } from "@/lib/theme";
import { SECTION_LABELS } from "./nav";

const SUB_LABELS: Record<string, string> = { runs: "Runs", diff: "Compare" };

interface Crumb {
  label: string;
  href?: string;
  mono?: boolean;
}

function buildCrumbs(pathname: string, labels: Record<string, string>): Crumb[] {
  const segments = pathname.split("/").filter(Boolean);
  const crumbs: Crumb[] = [];
  segments.forEach((seg, i) => {
    const href = `/${segments.slice(0, i + 1).join("/")}`;
    if (i === 0) {
      crumbs.push({ label: SECTION_LABELS[seg] ?? seg, href: SECTION_LABELS[seg] ? href : undefined });
      return;
    }
    if (SUB_LABELS[seg]) {
      // "/emulation/runs" has no page of its own; only link real pages.
      crumbs.push({ label: SUB_LABELS[seg] });
      return;
    }
    const named = labels[seg];
    crumbs.push({ label: named ?? seg.slice(0, 8), href, mono: !named });
  });
  // The last crumb is the current page: not a link.
  const last = crumbs[crumbs.length - 1];
  if (last) last.href = undefined;
  return crumbs;
}

export function Topbar({
  crumbs: labels,
  onOpenShortcuts,
  actions,
}: {
  crumbs: Record<string, string>;
  onOpenShortcuts: () => void;
  /** Slot for extra controls, e.g. a Copilot toggle. */
  actions?: ReactNode;
}) {
  const pathname = usePathname();
  const { resolved, toggle } = useTheme();
  const crumbs = buildCrumbs(pathname, labels);

  return (
    <header className="sticky top-0 z-30 flex h-(--cd-topbar) shrink-0 items-center justify-between gap-4 border-b border-line bg-bg/90 px-4 backdrop-blur-sm lg:px-6">
      <nav aria-label="Breadcrumb" className="min-w-0">
        <ol className="flex min-w-0 items-center gap-1 text-sm">
          {crumbs.map((c, i) => (
            <Fragment key={`${c.label}-${i}`}>
              {i > 0 && (
                <li aria-hidden className="text-faint">
                  <ChevronRight className="size-3.5" />
                </li>
              )}
              <li className="min-w-0">
                {c.href ? (
                  <Link href={c.href} className={`truncate rounded px-1 text-subtle hover:text-fg ${c.mono ? "font-mono text-xs" : ""}`}>
                    {c.label}
                  </Link>
                ) : (
                  <span aria-current="page" className={`truncate px-1 text-fg ${c.mono ? "font-mono text-xs" : "font-medium"}`}>
                    {c.label}
                  </span>
                )}
              </li>
            </Fragment>
          ))}
        </ol>
      </nav>
      <div className="flex shrink-0 items-center gap-1">
        {actions}
        <Tooltip content={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"}>
          <IconButton className="max-sm:hidden" aria-label={resolved === "dark" ? "Switch to light theme" : "Switch to dark theme"} onClick={toggle}>
            {resolved === "dark" ? <Sun /> : <Moon />}
          </IconButton>
        </Tooltip>
        <Tooltip content="Keyboard shortcuts" shortcut={<Kbd>?</Kbd>}>
          <IconButton className="max-sm:hidden" aria-label="Keyboard shortcuts" onClick={onOpenShortcuts}>
            <CircleQuestionMark />
          </IconButton>
        </Tooltip>
      </div>
    </header>
  );
}
