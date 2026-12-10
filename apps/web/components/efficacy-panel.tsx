import { Panel, PanelHeader, cn } from "@cyberditto/ui";
import type { Execution } from "@/lib/api";
import { efficacy, pct } from "@/lib/efficacy";

function Meter({ label, part, whole, hint, tone }: { label: string; part: number; whole: number; hint: string; tone: string }) {
  const p = pct(part, whole);
  return (
    <div className="min-w-0">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-xs font-medium text-muted">{label}</span>
        <span className="font-mono text-sm tabular-nums text-fg">
          {p}%<span className="ml-1 text-2xs text-faint">{part}/{whole}</span>
        </span>
      </div>
      <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-line" role="presentation">
        <div className={cn("h-full rounded-full", tone)} style={{ width: `${p}%` }} />
      </div>
      <p className="mt-1.5 text-2xs leading-4 text-subtle">{hint}</p>
    </div>
  );
}

/**
 * Prevention, alerting and visibility as separate rates for one set of
 * attacks. A prevention gap and a visibility gap have different owners and
 * different fixes, so one blended number would hide which one this is.
 */
export function EfficacyPanel({ executions, title, className }: { executions: Execution[]; title: string; className?: string }) {
  const e = efficacy(executions);
  if (e.conclusive === 0) return null;
  return (
    <Panel aria-label={title} className={className}>
      <PanelHeader
        title={title}
        description={`${e.conclusive} conclusive result${e.conclusive === 1 ? "" : "s"}${e.inconclusive ? `; ${e.inconclusive} error, skipped or not run, left out` : ""}`}
      />
      <div className="grid gap-5 px-4 py-4 sm:grid-cols-3">
        <Meter label="Prevented" part={e.blocked} whole={e.conclusive} tone="bg-blocked" hint="A control stopped the attack." />
        <Meter label="Alerted" part={e.alerted} whole={e.conclusive} tone="bg-detected" hint="Blocked or raised an alert: someone would be told." />
        <Meter label="Visible" part={e.visible} whole={e.conclusive} tone="bg-logged" hint="Recorded somewhere, alert or not. The rest left no trace." />
      </div>
    </Panel>
  );
}
