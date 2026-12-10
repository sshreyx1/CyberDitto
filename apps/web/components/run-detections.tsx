"use client";

import { useEffect, useId, useState, type ReactNode } from "react";
import { ArrowUpRight, ChevronDown, Info, ScanSearch, Timer, X } from "lucide-react";
import { Badge, Callout, CodeBlock, Panel, PanelHeader, Stat, Tooltip, cn, type BadgeTone } from "@cyberditto/ui";
import {
  getRunDetections,
  type DetectionMatch,
  type DetectionSummary,
  type EmulationRun,
  type ExecutionDetections,
  type RunDetections as Report,
} from "@/lib/api";
import { OutcomePill } from "@/lib/status";

const LEVEL_TONE: Record<string, BadgeTone> = { critical: "missed", high: "missed", medium: "detected", low: "neutral", informational: "outline" };

const SOURCE_NAME: Record<string, string> = {
  process_creation: "process creation (Security 4688)",
  ps_script: "PowerShell script blocks (4104)",
  windefend: "Microsoft Defender log",
};

function seconds(s: number): string {
  if (s < 1) return "under 1 s";
  if (s < 90) return `${Math.round(s * 10) / 10} s`;
  return `${Math.round(s / 6) / 10} min`;
}

function plural(n: number, one: string, many = `${one}s`): string {
  return `${n.toLocaleString()} ${n === 1 ? one : many}`;
}

/** An (i) button that opens a plain explanation below its panel header, as on the efficacy panel. */
function InfoToggle({ open, onToggle, controls, what }: { open: boolean; onToggle: () => void; controls: string; what: string }) {
  return (
    <Tooltip content={open ? "Hide the explanation" : "What this means"}>
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-controls={controls}
        aria-label={`What ${what} means`}
        className={cn(
          "inline-flex size-6 items-center justify-center rounded-md text-faint outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-primary",
          open && "text-fg",
        )}
      >
        <Info className="size-4" aria-hidden />
      </button>
    </Tooltip>
  );
}

function Explain({ id, title, rows, onClose }: { id: string; title: string; rows: [string, ReactNode][]; onClose: () => void }) {
  return (
    <div id={id} className="mx-4 mt-3 rounded-md border border-line bg-sidebar px-4 py-3 text-xs leading-5 text-muted">
      <div className="flex items-start justify-between gap-3">
        <p className="font-medium text-fg">{title}</p>
        <button type="button" onClick={onClose} aria-label="Close the explanation" className="text-faint hover:text-fg">
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
      <dl className="mt-2 grid gap-x-4 gap-y-1.5 sm:grid-cols-[8rem_1fr]">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-subtle">{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

// ---- Time to alert ------------------------------------------------------------

function AlertSummary({ s, label }: { s: DetectionSummary; label?: string }) {
  const untimed = s.alerted - s.timed;
  return (
    <div className="grid gap-4 sm:grid-cols-[minmax(0,12rem)_1fr]">
      <Stat
        label={label ? `Median time to alert, ${label}` : "Median time to alert"}
        icon={<Timer aria-hidden />}
        value={s.median_seconds !== undefined ? seconds(s.median_seconds) : "Not measurable"}
        hint={
          s.timed === 0
            ? "No alert in this run had a timestamp to measure from."
            : `From ${plural(s.timed, "alert")} with timestamps${untimed > 0 ? `; ${untimed} without one ${untimed === 1 ? "is" : "are"} left out` : ""}.`
        }
      />
      <div className="min-w-0">
        <p className="text-xs text-subtle">Caught by</p>
        {s.caught_by.length === 0 ? (
          <p className="mt-1 text-sm text-muted">Nothing raised an alert.</p>
        ) : (
          <ul className="mt-1 space-y-1">
            {s.caught_by.map((c) => (
              <li key={c.source} className="flex items-baseline justify-between gap-3 text-sm">
                <span className="text-fg">{c.label}</span>
                <span className="font-mono text-xs tabular-nums text-subtle">{plural(c.tests, "attack")}</span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  );
}

function TimeToAlertPanel({ report }: { report: Report }) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const sums = report.summaries.filter((s) => s.alerted > 0);
  if (sums.length === 0) return null;
  const alerted = report.executions.filter((x) => x.ran && x.alert);
  return (
    <Panel aria-labelledby={`${panelId}-h`}>
      <PanelHeader
        id={`${panelId}-h`}
        title="How fast the twin raised the alarm"
        description="For attacks that were blocked or raised an alert: what caught them, and how long after the attack started."
        actions={<InfoToggle open={open} onToggle={() => setOpen(!open)} controls={`${panelId}-x`} what="time to alert" />}
      />
      {open && (
        <Explain
          id={`${panelId}-x`}
          title="Time to alert"
          onClose={() => setOpen(false)}
          rows={[
            ["What it means", "How long after the attack started the first alert appeared in the twin's own logs. Faster means less time for an attacker to go unnoticed."],
            ["How it is counted", "From the moment the twin's agent started the test to the first Defender or attack surface reduction event the outcome was based on. The median is the middle value, so one slow alert doesn't skew it."],
            [
              "When it is missing",
              "AMSI refusals and Windows \"access denied\" have no alert event with a time, so they are listed under Caught by but left out of the median. Nothing is estimated.",
            ],
          ]}
        />
      )}
      <div className="space-y-5 px-4 py-4">
        {sums.map((s) => (
          <AlertSummary key={s.phase} s={s} label={report.summaries.length > 1 ? (s.phase === "after" ? "after the fixes" : "before the fixes") : undefined} />
        ))}
      </div>
      {alerted.length > 0 && (
        <ul className="divide-y divide-line border-t border-line">
          {alerted.map((x) => (
            <li key={x.index} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2 text-xs">
              <span className="font-mono text-muted">{x.technique_id}</span>
              <span className="min-w-0 flex-1 text-fg">{x.test_name}</span>
              <OutcomePill outcome={x.outcome} />
              <span className="text-subtle">{x.alert!.label}</span>
              <span className="font-mono tabular-nums text-fg">{x.alert!.seconds !== undefined ? seconds(x.alert!.seconds) : "time unknown"}</span>
              {x.alert!.note && <p className="basis-full text-2xs text-faint">{x.alert!.note}</p>}
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

// ---- Public detection rules -----------------------------------------------------

function RuleItem({ m }: { m: DetectionMatch }) {
  const [show, setShow] = useState(false);
  const bodyId = useId();
  return (
    <li className="rounded-md border border-line bg-bg px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <Badge tone={LEVEL_TONE[m.level] ?? "neutral"} size="sm">
          {m.level || "unrated"}
        </Badge>
        <span className="min-w-0 flex-1 text-sm text-fg">{m.title}</span>
        <button
          type="button"
          onClick={() => setShow(!show)}
          aria-expanded={show}
          aria-controls={bodyId}
          className="inline-flex items-center gap-1 rounded text-xs text-subtle underline-offset-4 outline-none hover:text-fg hover:underline focus-visible:ring-2 focus-visible:ring-primary"
        >
          {show ? "Hide rule" : "Show rule"}
          <ChevronDown aria-hidden className={cn("size-3.5 transition-transform", show && "rotate-180")} />
        </button>
      </div>
      <p className="mt-1 text-2xs text-subtle">
        By {m.author || "an unnamed author"} ·{" "}
        <a href={m.link} target="_blank" rel="noreferrer" className="inline-flex items-center gap-0.5 underline underline-offset-4 hover:text-fg">
          rule on SigmaHQ
          <ArrowUpRight aria-hidden className="size-3" />
          <span className="sr-only"> (opens in a new tab)</span>
        </a>{" "}
        · fired on {plural(m.events, "event")} from {SOURCE_NAME[m.log_source] ?? m.log_source}
      </p>
      {show && (
        <div id={bodyId} className="mt-2 space-y-2">
          {m.description && <p className="text-xs text-muted">{m.description}</p>}
          <p className="break-all font-mono text-2xs text-faint">Matched: {m.example}</p>
          {/* Focusable, so the scrolled rule can be read with the keyboard. */}
          <div tabIndex={0} role="region" aria-label={`Sigma rule: ${m.title}`} className="max-h-80 overflow-y-auto rounded-md outline-none focus-visible:ring-2 focus-visible:ring-primary">
            <CodeBlock caption="Sigma rule (copy into your SIEM's Sigma converter)" wrap>
              {m.rule}
            </CodeBlock>
          </div>
        </div>
      )}
    </li>
  );
}

function ExecutionRules({ x }: { x: ExecutionDetections }) {
  const n = x.matches.length;
  const nothingRecorded = x.process_events + x.script_block_events + x.defender_events === 0;
  return (
    <li className="px-4 py-3">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-xs text-muted">{x.technique_id}</span>
        <span className="text-sm text-fg">{x.test_name}</span>
        <OutcomePill outcome={x.outcome} />
      </div>
      <p className={cn("mt-1 text-sm", n > 0 ? "text-fg" : "text-muted")}>
        {n > 0
          ? `${plural(n, "public detection rule")} would have caught this on your twin.`
          : nothingRecorded
            ? "No rule could check this attack: the twin recorded no events for it."
            : "None of the public rules fired on what the twin recorded."}
      </p>
      {n > 0 && (
        <ul className="mt-2 space-y-1.5" aria-label={`Rules that fire on ${x.test_name}`}>
          {x.matches.map((m) => (
            <RuleItem key={m.id} m={m} />
          ))}
        </ul>
      )}
      {(x.gaps.length > 0 || x.truncated) && (
        <ul className="mt-2 space-y-1 text-xs text-muted">
          {x.gaps.map((g) => (
            <li key={g.control + g.log_source}>
              <span className="font-mono text-fg">{g.control}</span>: {g.detail}
            </li>
          ))}
          {x.truncated && (
            <li>
              These events came from an older twin agent that kept only the first 512 characters of each, so a rule looking further
              into a long command or script could not be checked. Rebuild the golden image to get the full events.
            </li>
          )}
        </ul>
      )}
    </li>
  );
}

function RulesPanel({ report, run }: { report: Report; run: EmulationRun }) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const rs = report.rule_set;
  const ran = report.executions.filter((x) => x.ran);
  if (ran.length === 0) return null;
  const phases = run.verify_fixes && ran.some((x) => x.phase === "after") ? (["before", "after"] as const) : (["before"] as const);
  const before = report.summaries.find((s) => s.phase === "before");
  const describe = before
    ? before.unalerted > 0
      ? `${before.unalerted_with_matches} of ${plural(before.unalerted, "attack")} that raised no alert would have been caught by at least one public rule.`
      : "Every attack that ran was blocked or raised an alert."
    : "";
  return (
    <Panel id="detections" aria-labelledby={`${panelId}-h`} className="scroll-mt-28">
      <PanelHeader
        id={`${panelId}-h`}
        title="Public detection rules on this twin's events"
        description={describe}
        actions={<InfoToggle open={open} onToggle={() => setOpen(!open)} controls={`${panelId}-x`} what="public detection rules" />}
      />
      {open && (
        <Explain
          id={`${panelId}-x`}
          title="What these rules are"
          onClose={() => setOpen(false)}
          rows={[
            [
              "What it means",
              "SigmaHQ publishes free detection rules that security teams load into their SIEM or EDR. CyberDitto ran those rules on the events your twin recorded during each attack. A rule listed here would have raised an alert if your monitoring had it.",
            ],
            [
              "Which rules",
              `${rs.source} release ${rs.release}: ${plural(rs.loaded, "rule")} for Windows process creation, PowerShell and Defender, checked offline. ${rs.skipped} use features CyberDitto can't evaluate exactly and are skipped, never guessed.`,
            ],
            [
              "What it can't see",
              `Windows' own process events don't record file hashes or the original file name, so ${plural(rs.need_sysmon, "rule")} that need those (normally from Sysmon) can never fire here. Registry and network rules aren't checked because the twin doesn't record those events.`,
            ],
            ["What to do", "Copy a rule into your SIEM's Sigma converter (for example sigma-cli) to alert on this attack. Check the rule's level and its false-positive notes first."],
            [
              "Licence",
              <>
                The rules are by their named authors under the{" "}
                <a href={rs.license_url} target="_blank" rel="noreferrer" className="underline underline-offset-4 hover:text-fg">
                  Detection Rule License 1.1
                  <span className="sr-only"> (opens in a new tab)</span>
                </a>
                ; keep the author and link when you share them.
              </>,
            ],
          ]}
        />
      )}
      {rs.error ? (
        <Callout icon={<Info />} className="m-4">
          The pinned detection rules failed their integrity check, so no rule was checked. This is a fault in this CyberDitto build, not a
          result: {rs.error}
        </Callout>
      ) : (
        phases.map((phase) => {
          const xs = ran.filter((x) => x.phase === phase).sort((a, b) => order(a) - order(b));
          return (
            <section key={phase} aria-label={phase === "after" ? "After the fixes" : run.verify_fixes ? "Before the fixes" : "Attacks"}>
              {phases.length > 1 && (
                <h3 className="border-b border-line bg-sidebar px-4 py-1.5 text-2xs font-medium uppercase tracking-[0.04em] text-subtle">
                  {phase === "after" ? "After the fixes" : "Before the fixes"}
                </h3>
              )}
              <ul className="divide-y divide-line">
                {xs.map((x) => (
                  <ExecutionRules key={x.index} x={x} />
                ))}
              </ul>
            </section>
          );
        })
      )}
      <p className="border-t border-line px-4 py-2 text-2xs text-faint">
        {rs.source} {rs.release} · {plural(rs.loaded, "rule")} checked · {rs.skipped} skipped (unsupported) · {rs.need_sysmon} need Sysmon fields
      </p>
    </Panel>
  );
}

/** Missed and logged first: those are the attacks where a rule is the next step. */
function order(x: ExecutionDetections): number {
  return { missed: 0, logged: 1, detected: 2, blocked: 3 }[x.outcome as string] ?? 4;
}

/**
 * Public detection rules replayed on the twin's own events for each attack,
 * and the time to alert for those that were caught (docs/adr/0025).
 */
export function RunDetections({ run }: { run: EmulationRun }) {
  const [report, setReport] = useState<Report | null>(null);
  const [failed, setFailed] = useState(false);
  const done = run.status !== "running";
  const count = run.executions.length;

  useEffect(() => {
    if (!done || count === 0) return;
    let live = true;
    getRunDetections(run.id)
      .then((r) => live && setReport(r))
      .catch(() => live && setFailed(true));
    return () => {
      live = false;
    };
  }, [run.id, done, count]);

  if (failed) {
    return (
      <p className="flex items-center gap-1.5 text-xs text-subtle">
        <ScanSearch aria-hidden className="size-3.5" />
        Couldn&apos;t load the detection-rule check for this run.
      </p>
    );
  }
  if (!report) return null;
  return (
    <>
      <TimeToAlertPanel report={report} />
      <RulesPanel report={report} run={run} />
    </>
  );
}
