import { Tooltip } from "@cyberditto/ui";
import type { Execution, Outcome } from "@/lib/api";
import { OUTCOME, OUTCOME_RANK } from "@/lib/status";

export function countOutcomes(executions: Execution[]): Partial<Record<Outcome, number>> {
  const counts: Partial<Record<Outcome, number>> = {};
  executions.forEach((e) => (counts[e.outcome] = (counts[e.outcome] ?? 0) + 1));
  return counts;
}

/** Compact per-outcome counts: icon + number, with the label in a tooltip and for screen readers. */
export function OutcomeSummary({ executions }: { executions: Execution[] }) {
  const counts = countOutcomes(executions);
  const present = OUTCOME_RANK.filter((o) => (counts[o] ?? 0) > 0);
  if (present.length === 0) return <span className="text-xs text-faint">no results</span>;
  return (
    <span className="inline-flex flex-wrap items-center gap-2.5">
      {present.map((o) => {
        const meta = OUTCOME[o];
        return (
          <Tooltip key={o} content={meta.label}>
            <span className="inline-flex items-center gap-1 text-xs tabular-nums text-muted" tabIndex={0}>
              <span aria-hidden className={`inline-flex [&_svg]:size-3.5 ${TONE_TEXT[meta.tone] ?? ""}`}>
                {meta.icon}
              </span>
              {counts[o]}
              <span className="sr-only"> {meta.label}</span>
            </span>
          </Tooltip>
        );
      })}
    </span>
  );
}

const TONE_TEXT: Record<string, string> = {
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
  neutral: "text-neutral",
  danger: "text-danger",
  outline: "text-subtle",
};
