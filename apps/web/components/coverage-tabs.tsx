"use client";

import Link from "next/link";
import { usePathname, useSearchParams } from "next/navigation";
import { cn } from "@cyberditto/ui";

const TABS = [
  { href: "/attack", label: "Technique matrix" },
  { href: "/attack/groups", label: "Threat groups" },
];

/** Switches between the coverage map's two views, keeping the chosen machine. */
export function CoverageTabs({ className }: { className?: string }) {
  const pathname = usePathname();
  const params = useSearchParams();
  const machine = params.get("machine");
  return (
    <nav aria-label="Coverage views" className={cn("mb-4 flex gap-1 border-b border-line", className)}>
      {TABS.map((t) => {
        const active = pathname === t.href;
        return (
          <Link
            key={t.href}
            href={machine ? `${t.href}?machine=${encodeURIComponent(machine)}` : t.href}
            aria-current={active ? "page" : undefined}
            className={cn(
              "-mb-px border-b-2 px-3 py-2 text-sm transition-colors",
              active ? "border-fg font-medium text-fg" : "border-transparent text-subtle hover:text-fg",
            )}
          >
            {t.label}
          </Link>
        );
      })}
    </nav>
  );
}
