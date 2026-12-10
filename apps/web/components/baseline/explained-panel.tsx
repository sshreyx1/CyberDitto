"use client";

import { useId, useState, type ReactNode } from "react";
import { Info, X } from "lucide-react";
import { Panel, PanelHeader, Tooltip, cn } from "@cyberditto/ui";

/** The round "i" button that opens a plain explanation (as on the efficacy panel). */
export function InfoButton({ label, open, onToggle, controls }: { label: string; open: boolean; onToggle: () => void; controls: string }) {
  return (
    <Tooltip content={open ? "Hide the explanation" : "What this means"}>
      <button
        type="button"
        onClick={onToggle}
        aria-expanded={open}
        aria-controls={controls}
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
}

/** The explanation box an InfoButton opens. */
export function Explanation({ id, title, onClose, children }: { id: string; title: ReactNode; onClose: () => void; children: ReactNode }) {
  return (
    <div id={id} className="mx-4 mt-3 rounded-md border border-line bg-sidebar px-4 py-3 text-xs leading-5 text-muted">
      <div className="flex items-start justify-between gap-3">
        <p className="font-medium text-fg">{title}</p>
        <button type="button" onClick={onClose} aria-label="Close the explanation" className="text-faint hover:text-fg">
          <X className="size-3.5" aria-hidden />
        </button>
      </div>
      <div className="mt-1.5 space-y-1.5">{children}</div>
    </div>
  );
}

/**
 * A panel whose header has an info button. The button opens a short,
 * plain explanation of what the panel shows and how it was worked out.
 */
export function ExplainedPanel({
  title,
  description,
  explain,
  actions,
  className,
  children,
}: {
  title: string;
  description?: ReactNode;
  explain: ReactNode;
  actions?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  const [open, setOpen] = useState(false);
  const id = useId();
  const headingId = `${id}-h`;
  const panelId = `${id}-explain`;
  return (
    <Panel aria-labelledby={headingId} className={className}>
      <PanelHeader
        id={headingId}
        title={title}
        description={description}
        actions={
          <>
            {actions}
            <InfoButton label={`What "${title}" shows`} open={open} onToggle={() => setOpen(!open)} controls={panelId} />
          </>
        }
      />
      {open && (
        <Explanation id={panelId} title={title} onClose={() => setOpen(false)}>
          {explain}
        </Explanation>
      )}
      {children}
    </Panel>
  );
}
