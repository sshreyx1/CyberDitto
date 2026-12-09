"use client";

import { useState, type ReactNode } from "react";
import { ClipboardCheck, Crosshair, Layers, RefreshCw, Upload, Wrench } from "lucide-react";
import { cn } from "@cyberditto/ui";

export interface LoopStep {
  id: string;
  title: string;
  summary: string;
  detail: string;
  preview: ReactNode;
}

const ICONS: Record<string, ReactNode> = {
  collect: <Upload />,
  twin: <Layers />,
  assess: <ClipboardCheck />,
  attack: <Crosshair />,
  fix: <Wrench />,
  retest: <RefreshCw />,
};

/**
 * The six-stage loop as an accordion: the chosen step opens to explain
 * itself, and on wide screens its product preview sits beside the list,
 * top-aligned with it. One step is open at a time.
 */
export function LoopStepper({ steps }: { steps: LoopStep[] }) {
  const [value, setValue] = useState(steps[0]!.id);
  const index = Math.max(0, steps.findIndex((s) => s.id === value));
  const current = steps[index]!;
  const fill = index / Math.max(steps.length - 1, 1);
  return (
    <div className="grid items-start gap-8 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)] lg:gap-12">
      <div className="relative">
        {/* The rail behind the icons, filled up to the chosen step. */}
        <span aria-hidden className="absolute bottom-7 left-[27px] top-7 w-px bg-line" />
        <span
          aria-hidden
          className="absolute left-[27px] top-7 w-px bg-accent transition-[height] duration-500 ease-out"
          style={{ height: `calc((100% - 3.5rem) * ${fill})` }}
        />
        <ol aria-label="The CyberDitto loop" className="relative space-y-1">
          {steps.map((s, i) => {
            const active = i === index;
            const panelId = `loop-step-${s.id}`;
            return (
              <li key={s.id} className={cn("rounded-lg transition-colors duration-200", active && "bg-surface shadow-[inset_0_0_0_1px_var(--cd-line)]")}>
                <h3>
                  <button
                    type="button"
                    aria-expanded={active}
                    aria-controls={panelId}
                    onClick={() => setValue(s.id)}
                    className={cn("flex w-full gap-4 rounded-lg px-3 py-3 text-left transition-colors duration-150", !active && "hover:bg-hover")}
                  >
                    <span
                      className={cn(
                        "relative z-10 inline-flex size-8 shrink-0 items-center justify-center rounded-md border bg-bg transition-colors duration-200 [&_svg]:size-4",
                        active ? "border-accent/60 text-accent" : i < index ? "border-line-strong text-muted" : "border-line-strong text-subtle",
                      )}
                      aria-hidden
                    >
                      {ICONS[s.id]}
                    </span>
                    <span className="min-w-0 pt-0.5">
                      <span className="flex items-baseline gap-2">
                        <span className="font-mono text-2xs text-faint">{String(i + 1).padStart(2, "0")}</span>
                        <span className="text-[15px] font-medium text-fg">{s.title}</span>
                      </span>
                      <span className="mt-0.5 block text-[13px] leading-5 text-subtle">{s.summary}</span>
                    </span>
                  </button>
                </h3>
                {/* The explanation opens under its own step. */}
                <div
                  id={panelId}
                  role="region"
                  aria-label={s.title}
                  hidden={!active}
                  className="grid animate-rise"
                >
                  <p className="pb-4 pl-[60px] pr-4 text-[13.5px] leading-6 text-muted">{s.detail}</p>
                  <div className="px-3 pb-3 lg:hidden">{s.preview}</div>
                </div>
              </li>
            );
          })}
        </ol>
      </div>
      <div key={current.id} role="region" aria-label={`${current.title} preview`} className="animate-rise max-lg:hidden lg:sticky lg:top-24">
        <p className="mb-3 flex items-center gap-2 font-mono text-2xs uppercase tracking-wider text-faint">
          <span className="text-accent">{String(index + 1).padStart(2, "0")}</span>
          <span aria-hidden className="h-px w-6 bg-line-strong" />
          {current.title}
        </p>
        {current.preview}
      </div>
    </div>
  );
}
