"use client";

import { useId, useState, type ReactNode } from "react";
import { Info, X } from "lucide-react";
import { Tooltip, cn } from "@cyberditto/ui";

/**
 * An info button that opens a plain-English explanation under its panel's
 * header, the same pattern as the efficacy panel's rate explanations.
 * Returns the button and the explanation separately so each can go where
 * it reads best.
 */
export function useInfoToggle(label: string, body: ReactNode) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const button = (
    <Tooltip content={open ? "Hide the explanation" : "How this works"}>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        aria-controls={id}
        aria-label={label}
        className={cn(
          "inline-flex size-6 items-center justify-center rounded-full text-faint outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-primary",
          open && "text-fg",
        )}
      >
        <Info className="size-4" aria-hidden />
      </button>
    </Tooltip>
  );
  const panel = open ? (
    <div id={id} className="mx-4 mt-3 rounded-md border border-line bg-sidebar px-4 py-3 text-xs leading-5 text-muted">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0 space-y-1.5">{body}</div>
        <button type="button" onClick={() => setOpen(false)} aria-label="Close the explanation" className="text-faint hover:text-fg">
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
    </div>
  ) : null;
  return { button, panel };
}
