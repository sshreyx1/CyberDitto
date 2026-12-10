import { ArrowUpRight, Lightbulb } from "lucide-react";
import type { Execution, VerifiedControl } from "@/lib/api";
import { attackUrl, LOG_SOURCES } from "@/lib/efficacy";

/**
 * The next step for an attack the twin did not stop or alert on, so a
 * "missed" or "logged" result is something a defender can act on:
 * missed means turn on a log source first (and whether the twin had it on,
 * when the run checked), logged means the events are there and an alert
 * rule is what is missing.
 */
export function DetectionHint({ execution, controls }: { execution: Execution; controls?: VerifiedControl[] }) {
  const { outcome, technique_id } = execution;
  if (outcome !== "missed" && outcome !== "logged") return null;
  const state = (id: string) => controls?.find((c) => c.control_id === id)?.before;
  return (
    <div className="mt-2 rounded-md border border-line bg-sidebar px-3 py-2 text-xs leading-5 text-muted">
      <p className="flex items-center gap-1.5 font-medium text-fg">
        <Lightbulb aria-hidden className="size-3.5 text-logged" />
        {outcome === "missed" ? "How to see this next time" : "How to be alerted next time"}
      </p>
      {outcome === "missed" ? (
        <ul className="mt-1 space-y-0.5">
          {LOG_SOURCES.map((s) => {
            const st = state(s.control);
            return (
              <li key={s.control}>
                Turn on <span className="text-fg">{s.name}</span> ({s.event}, control <span className="font-mono">{s.control}</span>): it {s.why}.
                {st === "fail" && <span className="text-missed"> It was off on this twin.</span>}
                {st === "pass" && <span className="text-subtle"> It was on, so this attack left nothing it could see.</span>}
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="mt-1">
          The twin recorded this attack but nothing raised an alert. Use the recorded events (open Evidence) to write a detection rule
          in your SIEM or EDR for this technique.
        </p>
      )}
      <a
        href={attackUrl(technique_id)}
        target="_blank"
        rel="noreferrer"
        className="mt-1 inline-flex items-center gap-1 text-subtle underline underline-offset-4 hover:text-fg"
      >
        Data sources and detections for {technique_id} on MITRE ATT&CK
        <ArrowUpRight aria-hidden className="size-3" />
        <span className="sr-only"> (opens in a new tab)</span>
      </a>
    </div>
  );
}
