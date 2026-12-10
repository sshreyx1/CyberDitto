"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowRight, ShieldAlert, TrendingDown } from "lucide-react";
import { cn } from "@cyberditto/ui";
import type { Asset, Assessment } from "@/lib/api";
import { DriftSource, loadMachineDrift, type DriftChange } from "@/lib/drift";
import { plural } from "@/lib/format";
import { CHANGES_ANCHOR } from "@/components/drift-panel";

/** Machines checked for drift on Home; past this, open the machine itself. */
const MAX_MACHINES = 30;

interface Drifted {
  asset: Asset;
  regressed: DriftChange[];
  undone: DriftChange[];
}

/**
 * Home's drift alert: one compact row per machine whose latest scan made a
 * setting worse, linking to that machine's "Changes since the last scan".
 * Renders nothing when no machine drifted.
 */
export function DriftAlert({ assets, assessments }: { assets: Asset[] | null; assessments: Assessment[] | null }) {
  const [drifted, setDrifted] = useState<Drifted[]>([]);
  // Re-check only when a machine or an assessment is added, not on every poll.
  const key = assets && assessments ? `${assets.map((a) => a.id).join(",")}|${assessments.map((a) => a.id).join(",")}` : null;

  useEffect(() => {
    if (key === null || !assets) return;
    let cancelled = false;
    const source = new DriftSource();
    Promise.all(
      assets.slice(0, MAX_MACHINES).map((asset) =>
        loadMachineDrift(asset.id, { source })
          .then((d) => (d.state === "compared" && d.regressed.length > 0 ? { asset, regressed: d.regressed, undone: d.undone } : null))
          .catch(() => null),
      ),
    ).then((rows) => {
      if (cancelled) return;
      const found = rows.filter((r): r is Drifted => r !== null);
      // Undone proven fixes first, then the most settings that got worse.
      found.sort((a, b) => b.undone.length - a.undone.length || b.regressed.length - a.regressed.length);
      setDrifted(found);
    });
    return () => {
      cancelled = true;
    };
    // `key` stands in for the two lists, which the page re-creates on every poll.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  if (drifted.length === 0) return null;
  const anyUndone = drifted.some((d) => d.undone.length > 0);

  return (
    <section
      aria-labelledby="drift-alert-h"
      className={cn("mb-4 rounded-lg border", anyUndone ? "border-danger/40 bg-danger/[0.06]" : "border-logged/30 bg-logged/[0.06]")}
    >
      <h2 id="drift-alert-h" className="sr-only">
        Settings that got worse since the previous scan
      </h2>
      <ul className="divide-y divide-line">
        {drifted.map(({ asset, regressed, undone }) => (
          <li key={asset.id}>
            <Link href={`/assets/${asset.id}#${CHANGES_ANCHOR}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 hover:bg-hover">
              {undone.length > 0 ? (
                <ShieldAlert className="size-4 shrink-0 text-danger" aria-hidden />
              ) : (
                <TrendingDown className="size-4 shrink-0 text-logged" aria-hidden />
              )}
              <span className="min-w-0 flex-1 text-sm">
                <span className="font-medium text-fg">{asset.name}</span>
                <span className="text-muted">
                  {": "}
                  {undone.length > 0
                    ? `${undone.length === 1 ? "a fix the twin proved has" : `${undone.length} fixes the twin proved have`} been undone (${undone
                        .slice(0, 2)
                        .map((c) => c.title)
                        .join("; ")}${undone.length > 2 ? "; …" : ""})`
                    : `${plural(regressed.length, "setting")} got worse in the latest scan`}
                  {undone.length > 0 && regressed.length > undone.length && ` · ${plural(regressed.length, "setting")} got worse in all`}
                </span>
              </span>
              <span className="inline-flex items-center gap-1 text-xs text-subtle">
                See what changed <ArrowRight className="size-3.5" aria-hidden />
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </section>
  );
}
