"use client";

import { Badge, CodeBlock, MetaList, Sheet, SheetContent, SheetSection } from "@cyberditto/ui";
import type { Execution, LabEvent } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { OutcomePill } from "@/lib/status";

/** Plain-language meaning of each classification rule (docs/outcome-classification.md). */
const RULES: Record<string, string> = {
  amsi: "AMSI refused to run the script.",
  defender_action: "Defender took action on it, or an attack surface reduction rule blocked it.",
  defender_detect_failed: "Defender detected it and the command did not complete.",
  defender_detect_completed: "Defender raised an alert, but the command still completed.",
  os_denied: "Windows denied the operation (access denied, elevation or a missing privilege).",
  timeout: "The test ran past its time limit and was stopped; no security control was seen.",
  failed: "The test failed without any sign of a security control (a broken test or a missing prerequisite).",
  logged: "It completed without an alert, but Windows logs recorded it.",
  telemetry_incomplete: "It completed and nothing was seen, but at least one log could not be read, so it cannot be called missed.",
  missed: "It completed, every log was readable, and nothing recorded it.",
};

function Events({ events }: { events: LabEvent[] }) {
  return (
    <ol className="space-y-2">
      {events.map((e, i) => (
        <li key={i} className="rounded-md border border-line bg-inset p-2.5">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <Badge tone="outline" size="sm">
              <span className="font-mono">{e.event_id}</span>
            </Badge>
            <span className="text-muted">{e.log}</span>
            <span className="ml-auto font-mono text-faint">{formatDateTime(e.time)}</span>
          </div>
          {e.summary && <p className="mt-1.5 whitespace-pre-wrap break-words font-mono text-xs text-fg">{e.summary}</p>}
        </li>
      ))}
    </ol>
  );
}

/** Everything the twin recorded for one test, and the rule that decided its outcome. */
export function ExecutionEvidenceSheet({ execution, onClose }: { execution: Execution | null; onClose: () => void }) {
  const ev = execution?.evidence ?? null;
  return (
    <Sheet open={execution !== null} onOpenChange={(o) => !o && onClose()}>
      {execution && (
        <SheetContent
          size="lg"
          title={execution.test_name}
          meta={
            <>
              <OutcomePill outcome={execution.outcome} />
              <Badge tone="outline">
                <span className="font-mono">{execution.technique_id}</span>
              </Badge>
            </>
          }
          description={`${execution.risk_tier} test · ${execution.test_guid}`}
        >
          {!ev ? (
            <SheetSection title="No evidence">
              <p className="text-sm text-muted">{execution.detail || "Nothing executed, so the twin recorded nothing."}</p>
            </SheetSection>
          ) : (
            <>
              <SheetSection title="Why this outcome">
                <p className="text-sm text-fg">{RULES[ev.rule] ?? ev.rule}</p>
                <p className="mt-1 font-mono text-2xs text-faint">rule: {ev.rule}</p>
              </SheetSection>
              <SheetSection title="Process">
                <MetaList
                  items={[
                    { label: "Exit code", value: <span className="font-mono">{ev.exit_code}</span> },
                    { label: "Timed out", value: ev.timed_out ? "yes" : "no" },
                    { label: "Cleanup exit", value: ev.cleanup_exit === undefined ? "no cleanup" : <span className="font-mono">{ev.cleanup_exit}</span> },
                    { label: "Started", value: formatDateTime(execution.started_at) },
                  ]}
                />
              </SheetSection>
              {(ev.telemetry_errors?.length ?? 0) > 0 && (
                <SheetSection title="Logs that could not be read">
                  <ul className="list-disc space-y-1 pl-4 text-sm text-missed">
                    {ev.telemetry_errors!.map((t) => (
                      <li key={t}>{t}</li>
                    ))}
                  </ul>
                </SheetSection>
              )}
              {(ev.defender_events?.length ?? 0) > 0 && (
                <SheetSection title={`Defender events (${ev.defender_events!.length})`}>
                  <Events events={ev.defender_events!} />
                </SheetSection>
              )}
              {(ev.foreign_defender_events?.length ?? 0) > 0 && (
                <SheetSection title={`Set aside: another test's alerts (${ev.foreign_defender_events!.length})`}>
                  <p className="mb-2 text-xs text-subtle">
                    These Defender events fell inside this test&apos;s time window but name another test&apos;s script, usually an earlier test&apos;s alert logged late. They
                    did not count towards this outcome.
                  </p>
                  <Events events={ev.foreign_defender_events!} />
                </SheetSection>
              )}
              {(ev.script_block_events?.length ?? 0) > 0 && (
                <SheetSection title={`PowerShell script blocks (${ev.script_block_events!.length})`}>
                  <Events events={ev.script_block_events!} />
                </SheetSection>
              )}
              {(ev.process_events?.length ?? 0) > 0 && (
                <SheetSection title={`Process creation (${ev.process_events!.length})`}>
                  <Events events={ev.process_events!} />
                </SheetSection>
              )}
              {ev.stdout && (
                <SheetSection title="Output">
                  <CodeBlock wrap>{ev.stdout}</CodeBlock>
                </SheetSection>
              )}
              {ev.stderr && (
                <SheetSection title="Errors">
                  <CodeBlock wrap>{ev.stderr}</CodeBlock>
                </SheetSection>
              )}
            </>
          )}
        </SheetContent>
      )}
    </Sheet>
  );
}
