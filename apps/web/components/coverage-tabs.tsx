"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { Grid3x3, LayoutDashboard, Users } from "lucide-react";
import { cn } from "@cyberditto/ui";

const TABS = [
  { id: "overview", path: "/attack", view: null, label: "Overview", icon: LayoutDashboard },
  { id: "matrix", path: "/attack", view: "matrix", label: "Technique matrix", icon: Grid3x3 },
  { id: "groups", path: "/attack/groups", view: null, label: "Threat groups", icon: Users },
] as const;

/** Switches between the coverage map's views, keeping the chosen machine. */
export function CoverageTabs({ className }: { className?: string }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const machine = params.get("machine");
  const view = params.get("view");
  return (
    <nav aria-label="Coverage views" className={cn("mb-5 flex gap-4 border-b border-line", className)}>
      {TABS.map((t) => {
        const active = pathname === t.path && (t.path !== "/attack" || (view === "matrix") === (t.view === "matrix"));
        const q = new URLSearchParams();
        if (t.view) q.set("view", t.view);
        if (machine) q.set("machine", machine);
        const qs = q.toString();
        const Icon = t.icon;
        return (
          <Link
            key={t.id}
            href={qs ? `${t.path}?${qs}` : t.path}
            aria-current={active ? "page" : undefined}
            className={cn(
              "-mb-px inline-flex h-9 items-center gap-1.5 border-b-2 text-sm transition-colors",
              active ? "border-accent text-fg" : "border-transparent text-subtle hover:text-fg",
            )}
          >
            <Icon aria-hidden className="size-3.5" />
            {t.label}
          </Link>
        );
      })}
    </nav>
  );
}
