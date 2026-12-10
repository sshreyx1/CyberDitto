"use client";

import { useId, useState, type ReactNode } from "react";
import { Info, X } from "lucide-react";
import { Tooltip, cn } from "@cyberditto/ui";

/**
 * An info button that opens a short plain-language explanation under the
 * thing it explains (the same pattern as the efficacy rates).
 */
export function Explain({ label, title, children, className }: { label: string; title: string; children: ReactNode; className?: string }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <span className={cn("inline", className)}>
      <Tooltip content={open ? "Hide the explanation" : "What this means"}>
        <button
          type="button"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          aria-controls={id}
          aria-label={label}
          className={cn(
            "inline-flex size-4 translate-y-[2px] items-center justify-center rounded-full text-faint outline-none hover:text-fg focus-visible:ring-2 focus-visible:ring-primary",
            open && "text-fg",
          )}
        >
          <Info className="size-3.5" aria-hidden />
        </button>
      </Tooltip>
      {open && (
        <span id={id} role="note" className="mt-2 block rounded-md border border-line bg-sidebar px-3 py-2.5 text-left text-xs font-normal leading-5 text-muted">
          <span className="flex items-start justify-between gap-3">
            <span className="font-medium text-fg">{title}</span>
            <button type="button" onClick={() => setOpen(false)} aria-label="Close the explanation" className="text-faint hover:text-fg">
              <X className="size-3.5" aria-hidden />
            </button>
          </span>
          <span className="mt-1 block">{children}</span>
        </span>
      )}
    </span>
  );
}
