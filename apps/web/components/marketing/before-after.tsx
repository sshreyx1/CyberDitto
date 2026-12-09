"use client";

import { useEffect, useId, useState } from "react";
import { ArrowRight, FileCode2 } from "lucide-react";
import { Badge, cn } from "@cyberditto/ui";
import { FindingStatusPill, OutcomePill } from "@/lib/status";
import { useInView, useReducedMotion } from "@/lib/motion";

const STAGE_MS = 5000;

const STAGES = [
  {
    key: "before",
    label: "Before",
    control: { status: "fail" as const, observed: "RunAsPPL = 0", source: "snapshot v3" },
    attack: { outcome: "missed" as const, rule: "missed", why: "The dump completed, every log on the twin was readable, and none recorded it." },
    note: "Top gap: priority 15. A failed control with a technique that worked on the twin outranks everything that was never tested.",
  },
  {
    key: "fix",
    label: "Fix",
    control: { status: "fail" as const, observed: "RunAsPPL = 0", source: "snapshot v3" },
    attack: null,
    note: "Export the bundle and review it. It dry-runs by default; -Apply saves the current values to a rollback file before changing anything. CyberDitto never runs it for you.",
  },
  {
    key: "retest",
    label: "Re-test",
    control: { status: "pass" as const, observed: "RunAsPPL = 1", source: "snapshot v4" },
    attack: { outcome: "blocked" as const, rule: "os_denied", why: "The same test failed with “Access is denied”: a Windows control, not antivirus, stopped it." },
    note: "Re-collect after the fix, rebuild the twin from the new snapshot, re-run the same scenario, and compare the two assessments.",
  },
];

type Stage = (typeof STAGES)[number];

/**
 * A before / fix / re-test view of one gap. Synthetic data. It moves on by
 * itself every few seconds while on screen; hovering or focusing it pauses,
 * and choosing a stage restarts the timer from there. All stages share one
 * grid cell, so the box never changes height.
 */
export function BeforeAfter() {
  const [i, setI] = useState(0);
  const [paused, setPaused] = useState(false);
  const [tick, setTick] = useState(0);
  const reduced = useReducedMotion();
  const [ref, inView] = useInView<HTMLDivElement>();
  const playing = inView && !paused && !reduced;
  const s = STAGES[i]!;
  const sliderId = useId();

  useEffect(() => {
    if (!playing) return;
    const t = window.setTimeout(() => setI((n) => (n + 1) % STAGES.length), STAGE_MS);
    return () => window.clearTimeout(t);
  }, [playing, i, tick]);

  const choose = (n: number) => {
    setI(n);
    setTick((t) => t + 1);
  };

  return (
    <div
      ref={ref}
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
      className="overflow-hidden rounded-lg border border-line-strong bg-bg"
    >
      <div className="flex flex-col gap-3 border-b border-line bg-sidebar px-4 py-3 sm:flex-row sm:items-center sm:justify-between">
        <div className="min-w-0">
          <p className="text-sm font-medium text-fg">CD-LSA-001 · LSA protection (RunAsPPL) is enabled</p>
          <p className="font-mono text-2xs text-subtle">lab-ws-01 · T1003.001 OS Credential Dumping: LSASS Memory</p>
        </div>
        <div className="flex items-center gap-3">
          <label htmlFor={sliderId} className="text-xs text-subtle">
            Stage
          </label>
          <input
            id={sliderId}
            type="range"
            min={0}
            max={STAGES.length - 1}
            step={1}
            value={i}
            onChange={(e) => choose(Number(e.target.value))}
            aria-valuetext={s.label}
            className="h-1.5 w-40 cursor-pointer accent-[var(--cd-fg)]"
          />
        </div>
      </div>
      <ol className="grid grid-cols-3 border-b border-line text-xs" aria-label="Stages">
        {STAGES.map((st, n) => (
          <li key={st.key} className="border-r border-line last:border-r-0">
            <button
              type="button"
              onClick={() => choose(n)}
              aria-pressed={n === i}
              className={cn(
                "relative flex w-full items-center justify-center gap-2 px-3 py-2.5 transition-colors duration-100",
                n === i ? "bg-surface text-fg" : "text-subtle hover:bg-hover hover:text-fg",
              )}
            >
              <span className="font-mono text-2xs text-faint">{String(n + 1).padStart(2, "0")}</span>
              {st.label}
              {n === i && (
                <span aria-hidden className="absolute inset-x-0 bottom-0 h-0.5 bg-line">
                  <span
                    key={`${i}-${tick}`}
                    className="block h-full origin-left bg-accent"
                    style={{
                      animation: playing ? `cd-stage-progress ${STAGE_MS}ms linear forwards` : undefined,
                      transform: playing ? undefined : "scaleX(1)",
                    }}
                  />
                </span>
              )}
            </button>
          </li>
        ))}
      </ol>

      <div className="grid" aria-live="polite">
        {STAGES.map((st, n) => (
          <div
            key={st.key}
            aria-hidden={n !== i}
            inert={n !== i}
            className={cn(
              "col-start-1 row-start-1 flex flex-col transition-opacity duration-500 ease-out",
              n === i ? "opacity-100" : "pointer-events-none opacity-0",
            )}
          >
            <StagePanels s={st} />
          </div>
        ))}
      </div>
    </div>
  );
}

function StagePanels({ s }: { s: Stage }) {
  return (
    <>
      <div className="grid flex-1 gap-px bg-line md:grid-cols-2">
        <div className="bg-bg p-4">
          <p className="text-2xs font-medium uppercase tracking-[0.08em] text-subtle">Control</p>
          <div className="mt-3 flex items-center justify-between gap-3 rounded-md border border-line bg-surface px-3 py-2.5">
            <div>
              <p className="font-mono text-xs text-fg">{s.control.observed}</p>
              <p className="text-2xs text-subtle">observed in {s.control.source}</p>
            </div>
            <FindingStatusPill status={s.control.status} />
          </div>
          {s.key === "fix" && (
            <div className="mt-3 overflow-hidden rounded-md border border-line">
              <p className="flex items-center gap-2 border-b border-line bg-surface px-3 py-2 text-xs text-fg">
                <FileCode2 className="size-3.5 text-subtle" aria-hidden />
                cyberditto-remediation-lab-ws-01.ps1
                <Badge size="sm" className="ml-auto">
                  reboot
                </Badge>
              </p>
              <pre tabIndex={0} aria-label="Remediation script output" data-theme="dark" className="overflow-x-auto bg-inset px-3 py-2.5 font-mono text-2xs leading-5 text-muted">
                <span className="text-faint">PS&gt; </span>
                <span className="text-fg">.\cyberditto-remediation-lab-ws-01.ps1</span>
                {"\n"}
                {"[would fix]  CD-LSA-001: Set RunAsPPL to 1"}
                {"\n"}
                {"Dry run: 1 change(s) would be made. Nothing was changed."}
                {"\n"}
                <span className="text-faint">PS&gt; </span>
                <span className="text-fg">.\cyberditto-remediation-lab-ws-01.ps1 -Apply</span>
                {"\n"}
                {"Saved the previous values to <rollback file>"}
                {"\n"}
                {"[fixed]      CD-LSA-001"}
              </pre>
            </div>
          )}
        </div>
        <div className="bg-bg p-4">
          <p className="text-2xs font-medium uppercase tracking-[0.08em] text-subtle">Attack on the twin</p>
          {s.attack ? (
            <div className="mt-3 rounded-md border border-line bg-surface px-3 py-2.5">
              <div className="flex items-center justify-between gap-3">
                <p className="text-xs text-fg">Dump LSASS with a signed helper</p>
                <OutcomePill outcome={s.attack.outcome} />
              </div>
              <p className="mt-2 text-xs text-muted">{s.attack.why}</p>
              <p className="mt-2 font-mono text-2xs text-subtle">rule={s.attack.rule}</p>
            </div>
          ) : (
            <div className="mt-3 flex items-center gap-2 rounded-md border border-dashed border-line-strong px-3 py-4 text-xs text-subtle">
              Not re-run yet <ArrowRight className="size-3.5" aria-hidden /> re-test after the fix
            </div>
          )}
        </div>
      </div>
      <p className="border-t border-line bg-inset px-4 py-3 text-xs leading-5 text-muted">{s.note}</p>
    </>
  );
}
