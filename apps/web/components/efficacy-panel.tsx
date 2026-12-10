"use client";

import { useId, useState } from "react";
import { Info, X } from "lucide-react";
import { Panel, PanelHeader, Tooltip, cn } from "@cyberditto/ui";
import type { Execution } from "@/lib/api";
import { efficacy, pct } from "@/lib/efficacy";

type Key = "prevented" | "alerted" | "visible";

const EXPLAIN: Record<Key, { label: string; short: string; counts: string; owner: string; low: string; tone: string }> = {
  prevented: {
    label: "Prevented",
    short: "A control on the twin stopped the attack before it finished.",
    counts: "Attacks whose result is Blocked, out of every attack that gave a clear result.",
    owner: "Endpoint hardening: Defender, attack surface reduction rules, LSA protection, UAC and similar settings.",
    low: "Look at the attacks that got through and apply the fixes that target them. Prevention is the strongest result: nothing happened.",
    tone: "bg-blocked",
  },
  alerted: {
    label: "Alerted",
    short: "Someone would have been told: the attack was blocked, or it ran and raised an alert.",
    counts: "Blocked plus Detected, out of every attack that gave a clear result.",
    owner: "Detection: Defender alerts and the alert rules in your SIEM or EDR.",
    low: "An attack that runs with no alert can go unnoticed for weeks. Turn the recorded events into alert rules for those techniques.",
    tone: "bg-detected",
  },
  visible: {
    label: "Visible",
    short: "The attack left a record somewhere, with or without an alert. The rest left no trace at all.",
    counts: "Blocked, Detected and Logged, out of every attack that gave a clear result.",
    owner: "Logging: process creation with command lines, PowerShell script block logging, audit policy.",
    low: "Without a record you can't investigate or write an alert later. Turn on the log sources named under each missed attack first.",
    tone: "bg-logged",
  },
};

function Meter({ k, part, whole, open, onToggle, panelId }: { k: Key; part: number; whole: number; open: boolean; onToggle: () => void; panelId: string }) {
  const p = pct(part, whole);
  const x = EXPLAIN[k];
  return (
    <div className="min-w-0">
      <div className="flex items-baseline justify-between gap-2">
        <span className="inline-flex items-center gap-1 text-xs font-medium text-muted">
          {x.label}
          <Tooltip content={open ? "Hide the explanation" : "What this means"}>
            <button
              type="button"
              onClick={onToggle}
              aria-expanded={open}
              aria-controls={panelId}
              aria-label={`What ${x.label} means`}
              className={cn(
                "inline-flex size-4 items-center justify-center rounded-full text-faint outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-primary",
                open && "text-fg",
              )}
            >
              <Info className="size-3.5" aria-hidden />
            </button>
          </Tooltip>
        </span>
        <span className="font-mono text-sm tabular-nums text-fg">
          {p}%<span className="ml-1 text-2xs text-faint">{part}/{whole}</span>
        </span>
      </div>
      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-line" role="presentation">
        <div className={cn("h-full rounded-full", x.tone)} style={{ width: `${p}%` }} />
      </div>
      <p className="mt-1.5 text-2xs leading-4 text-subtle">{x.short}</p>
    </div>
  );
}

/**
 * Prevention, alerting and visibility as separate rates for one set of
 * attacks. A prevention gap and a visibility gap have different owners and
 * different fixes, so one blended number would hide which one this is.
 * Each rate has an info button that opens a plain explanation.
 */
export function EfficacyPanel({ executions, title, className }: { executions: Execution[]; title: string; className?: string }) {
  const [open, setOpen] = useState<Key | null>(null);
  const panelId = useId();
  const e = efficacy(executions);
  if (e.conclusive === 0) return null;
  const parts: Record<Key, number> = { prevented: e.blocked, alerted: e.alerted, visible: e.visible };
  const x = open ? EXPLAIN[open] : null;
  return (
    <Panel aria-label={title} className={className}>
      <PanelHeader
        title={title}
        description={`Out of ${e.conclusive} attack${e.conclusive === 1 ? "" : "s"} with a clear result${e.inconclusive ? `. ${e.inconclusive} that errored, were skipped or never ran are left out, not counted as a pass or a fail` : ""}.`}
      />
      <div className="grid gap-5 px-4 py-4 sm:grid-cols-3">
        {(Object.keys(EXPLAIN) as Key[]).map((k) => (
          <Meter key={k} k={k} part={parts[k]} whole={e.conclusive} open={open === k} onToggle={() => setOpen(open === k ? null : k)} panelId={panelId} />
        ))}
      </div>
      {x && open && (
        <div id={panelId} className="mx-4 mb-4 rounded-md border border-line bg-sidebar px-4 py-3 text-xs leading-5 text-muted">
          <div className="flex items-start justify-between gap-3">
            <p className="font-medium text-fg">
              {x.label}: {pct(parts[open], e.conclusive)}% ({parts[open]} of {e.conclusive})
            </p>
            <button type="button" onClick={() => setOpen(null)} aria-label="Close the explanation" className="text-faint hover:text-fg">
              <X className="size-3.5" aria-hidden />
            </button>
          </div>
          <dl className="mt-2 grid gap-x-4 gap-y-1.5 sm:grid-cols-[8rem_1fr]">
            <dt className="text-subtle">What it means</dt>
            <dd>{x.short}</dd>
            <dt className="text-subtle">How it is counted</dt>
            <dd>{x.counts}</dd>
            <dt className="text-subtle">Who owns it</dt>
            <dd>{x.owner}</dd>
            <dt className="text-subtle">If it is low</dt>
            <dd>{x.low}</dd>
          </dl>
        </div>
      )}
    </Panel>
  );
}
