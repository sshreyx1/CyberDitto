"use client";

import { useState, type ReactNode } from "react";
import { ClipboardCheck, Crosshair, Layers, RefreshCw, Upload, Wrench } from "lucide-react";
import { Tabs as TabsPrimitive } from "radix-ui";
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

/** The six-stage loop as a vertical tab list with a product preview per stage. */
export function LoopStepper({ steps }: { steps: LoopStep[] }) {
  const [value, setValue] = useState(steps[0]!.id);
  return (
    <TabsPrimitive.Root value={value} onValueChange={setValue} orientation="vertical" className="grid gap-8 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.15fr)] lg:gap-12">
      <TabsPrimitive.List aria-label="The CyberDitto loop" className="relative flex flex-col">
        {steps.map((s, i) => (
          <TabsPrimitive.Trigger
            key={s.id}
            value={s.id}
            className={cn(
              "group relative flex gap-4 rounded-md px-3 py-3 text-left transition-colors duration-100",
              "hover:bg-hover data-[state=active]:bg-surface data-[state=active]:shadow-[inset_0_0_0_1px_var(--cd-line)]",
            )}
          >
            <span
              className={cn(
                "relative z-10 inline-flex size-8 shrink-0 items-center justify-center rounded-md border border-line-strong bg-bg text-subtle [&_svg]:size-4",
                "group-data-[state=active]:border-fg/40 group-data-[state=active]:text-fg",
              )}
              aria-hidden
            >
              {ICONS[s.id]}
            </span>
            {i < steps.length - 1 && <span aria-hidden className="absolute left-[27px] top-11 h-[calc(100%-1.75rem)] w-px bg-line" />}
            <span className="min-w-0 pt-0.5">
              <span className="flex items-baseline gap-2">
                <span className="font-mono text-2xs text-faint">{String(i + 1).padStart(2, "0")}</span>
                <span className="text-[15px] font-medium text-fg">{s.title}</span>
              </span>
              <span className="mt-0.5 block text-[13px] leading-5 text-subtle">{s.summary}</span>
            </span>
          </TabsPrimitive.Trigger>
        ))}
      </TabsPrimitive.List>
      {steps.map((s) => (
        <TabsPrimitive.Content key={s.id} value={s.id} className="animate-fade-in focus-visible:outline-none">
          <p className="mb-4 max-w-prose text-[15px] leading-7 text-muted">{s.detail}</p>
          {s.preview}
        </TabsPrimitive.Content>
      ))}
    </TabsPrimitive.Root>
  );
}
