"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ChevronRight, CircleDashed, ShieldCheck, ShieldX, Target } from "lucide-react";
import { Badge, cn, EmptyState, ErrorNotice, FactorBar, SkeletonRows, StatusPill, type BadgeTone } from "@cyberditto/ui";
import { api, ApiError, type Gap, type GapsResult } from "@/lib/api";
import { techniqueName } from "@/lib/attack";
import { plural } from "@/lib/format";
import { SeverityLabel } from "@/lib/status";

const EVIDENCE: Record<Gap["techniques"][number]["evidence"], { label: string; tone: BadgeTone; icon: React.ReactNode }> = {
  succeeded: { label: "succeeded", tone: "missed", icon: <ShieldX /> },
  blocked: { label: "blocked", tone: "blocked", icon: <ShieldCheck /> },
  untested: { label: "untested", tone: "outline", icon: <CircleDashed /> },
};

function GapRow({ gap, rank, maxPriority }: { gap: Gap; rank: number; maxPriority: number }) {
  const [open, setOpen] = useState(rank === 1);
  const maxFactor = Math.max(1, ...gap.factors.map((f) => f.value));
  return (
    <li className="border-b border-line last:border-0">
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className="grid w-full grid-cols-[2rem_4.5rem_1fr_auto] items-center gap-3 px-4 py-3 text-left hover:bg-hover"
      >
        <span className="font-mono text-xs tabular-nums text-faint">#{rank}</span>
        <span className="flex flex-col gap-1">
          <span className="font-medium tabular-nums text-fg">{gap.priority}</span>
          <span className="h-1 w-12 overflow-hidden rounded-full bg-active" aria-hidden>
            <span className="block h-full bg-fg/70" style={{ width: `${maxPriority > 0 ? (gap.priority / maxPriority) * 100 : 0}%` }} />
          </span>
        </span>
        <span className="min-w-0">
          <span className="flex items-center gap-2">
            <span className="font-mono text-xs text-subtle">{gap.control_id}</span>
            <SeverityLabel severity={gap.severity} />
          </span>
          <span className="mt-0.5 block truncate text-sm text-fg">{gap.problem || gap.title}</span>
          {gap.risk && <span className="block truncate text-xs text-subtle">{gap.risk}</span>}
        </span>
        <ChevronRight className={cn("size-4 text-faint transition-transform duration-100", open && "rotate-90")} aria-hidden />
      </button>
      {open && (
        <div className="grid gap-6 border-t border-line bg-inset px-4 py-4 pl-[3.25rem] lg:grid-cols-2">
          <div className="space-y-4">
            <div>
              <h4 className="mb-1 text-2xs font-medium uppercase tracking-[0.06em] text-subtle">Why it failed</h4>
              {gap.problem && <p className="mb-1 text-sm text-muted">{gap.title}</p>}
              <p className="text-sm text-fg">{gap.reason}</p>
            </div>
            <div>
              <h4 className="mb-2 text-2xs font-medium uppercase tracking-[0.06em] text-subtle">Why it ranks here</h4>
              <div className="space-y-3">
                {gap.factors.map((f) => (
                  <FactorBar key={f.name} name={f.name} value={f.value} max={maxFactor} explanation={f.explanation} />
                ))}
              </div>
            </div>
          </div>
          <div className="space-y-4">
            <div>
              <h4 className="mb-2 text-2xs font-medium uppercase tracking-[0.06em] text-subtle">Techniques this makes easier</h4>
              {gap.techniques.length === 0 ? (
                <p className="text-sm text-subtle">None mapped.</p>
              ) : (
                <ul className="space-y-1.5">
                  {gap.techniques.map((t) => {
                    const ev = EVIDENCE[t.evidence];
                    return (
                      <li key={t.technique_id} className="flex items-center gap-2 text-sm">
                        <Link href={`/attack?technique=${encodeURIComponent(t.technique_id)}`} className="w-20 font-mono text-xs text-muted hover:text-fg hover:underline">
                          {t.technique_id}
                        </Link>
                        <span className="min-w-0 flex-1 truncate text-fg">{techniqueName(t.technique_id)}</span>
                        <StatusPill tone={ev.tone} icon={ev.icon} label={ev.label} />
                      </li>
                    );
                  })}
                </ul>
              )}
            </div>
            <div>
              <h4 className="mb-1 text-2xs font-medium uppercase tracking-[0.06em] text-subtle">Fix</h4>
              <p className="text-sm text-fg">{gap.remediation}</p>
            </div>
          </div>
        </div>
      )}
    </li>
  );
}

export function GapsView({ assessmentId }: { assessmentId: string }) {
  const [data, setData] = useState<GapsResult | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .getGaps(assessmentId)
      .then(setData)
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load gaps."));
  }, [assessmentId]);

  if (error) return <ErrorNotice className="m-4">{error}</ErrorNotice>;
  if (!data) return <SkeletonRows rows={4} />;

  const twins = data.evidence_base.twins?.length ?? 0;
  const maxPriority = Math.max(0, ...data.gaps.map((g) => g.priority));
  return (
    <div>
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b border-line px-4 py-3 text-xs text-subtle">
        <span>
          <span className="font-medium text-fg">{plural(data.gaps.length, "failed control")}</span>, ranked by{" "}
          <span className="font-mono text-muted">{data.formula}</span>
        </span>
        <span className="flex flex-wrap items-center gap-1.5">
          Evidence base:
          <Badge size="sm">{plural(twins, "twin")} of this snapshot</Badge>
          <Badge size="sm">{plural(data.evidence_base.runs, "finished run")}</Badge>
          <Badge size="sm">{plural(data.evidence_base.observations, "test result")}</Badge>
        </span>
        <span className="basis-full text-faint">
          Only real executions count as evidence; a technique nobody has executed is &quot;untested&quot;, not assumed to work.
        </span>
      </div>
      {data.gaps.length === 0 ? (
        <EmptyState compact icon={<Target />} title="No gaps" description="No failed controls, so no gaps." />
      ) : (
        <ol>
          {data.gaps.map((g, i) => (
            <GapRow key={g.control_id} gap={g} rank={i + 1} maxPriority={maxPriority} />
          ))}
        </ol>
      )}
    </div>
  );
}
