"use client";

import type { ReactNode } from "react";
import { Circle, CircleCheck } from "lucide-react";
import { cn, Panel } from "@cyberditto/ui";

/**
 * The building blocks shared by Attack & verify and Test a baseline:
 * numbered steps, choice cards and a "before you start" checklist, so
 * both flows read the same way.
 */

/** A numbered step: a small round number, a title, one line on what to do. */
export function Step({
  n,
  title,
  description,
  actions,
  children,
  id,
  done,
  className,
}: {
  n: number;
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  id: string;
  done?: boolean;
  className?: string;
}) {
  return (
    <Panel aria-labelledby={`${id}-h`} className={className}>
      <header className="flex items-start justify-between gap-3 px-4 pb-3 pt-4 sm:px-5">
        <div className="flex min-w-0 items-start gap-3">
          <span
            aria-hidden
            className={cn(
              "mt-px inline-flex size-6 shrink-0 items-center justify-center rounded-full border font-mono text-xs tabular-nums",
              done ? "border-blocked/50 bg-blocked/10 text-blocked" : "border-line-strong text-muted",
            )}
          >
            {n}
          </span>
          <div className="min-w-0">
            <h2 id={`${id}-h`} className="text-sm font-medium text-fg">
              <span className="sr-only">Step {n}: </span>
              {title}
            </h2>
            {description && <p className="mt-0.5 text-xs leading-5 text-subtle">{description}</p>}
          </div>
        </div>
        {actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
      </header>
      <div className="px-4 pb-4 sm:px-5">{children}</div>
    </Panel>
  );
}

/** A selectable card. Render inside an element with role radiogroup or group. */
export function ChoiceCard({
  role,
  checked,
  onSelect,
  icon,
  title,
  badge,
  meta,
  children,
  footer,
  className,
}: {
  role: "radio" | "checkbox";
  checked: boolean;
  onSelect: () => void;
  icon?: ReactNode;
  title: string;
  badge?: ReactNode;
  meta?: ReactNode;
  children?: ReactNode;
  footer?: ReactNode;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "group relative flex flex-col rounded-lg border transition-colors duration-100",
        checked ? "border-accent/60 bg-accent-soft" : "border-line bg-surface hover:border-line-strong hover:bg-hover",
        className,
      )}
    >
      <button
        type="button"
        role={role}
        aria-checked={checked}
        onClick={onSelect}
        className="flex flex-1 items-start gap-3 rounded-lg p-3.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-primary"
      >
        {icon && (
          <span
            aria-hidden
            className={cn(
              "mt-0.5 inline-flex size-8 shrink-0 items-center justify-center rounded-md border [&_svg]:size-4",
              checked ? "border-accent/50 text-accent" : "border-line text-subtle group-hover:text-fg",
            )}
          >
            {icon}
          </span>
        )}
        <span className="min-w-0 flex-1">
          <span className="flex flex-wrap items-center gap-x-2 gap-y-1">
            <span className="text-sm font-medium text-fg">{title}</span>
            {badge}
            {meta && <span className="ml-auto text-xs tabular-nums text-subtle">{meta}</span>}
          </span>
          {children && <span className="mt-1 block text-xs leading-5 text-subtle">{children}</span>}
        </span>
      </button>
      {footer && <div className="px-3.5 pb-3.5">{footer}</div>}
    </div>
  );
}

/** One line of the "before you start" checklist. */
export function ReadyItem({ ok, children, pending }: { ok: boolean; pending?: boolean; children: ReactNode }) {
  return (
    <li className="flex items-start gap-2 py-1 text-sm">
      {ok ? (
        <CircleCheck className="mt-0.5 size-4 shrink-0 text-blocked" aria-hidden />
      ) : (
        <Circle className={cn("mt-0.5 size-4 shrink-0", pending ? "text-faint" : "text-missed")} aria-hidden />
      )}
      <span className={ok ? "text-fg" : "text-muted"}>
        {children}
        <span className="sr-only">{ok ? " (done)" : " (not yet)"}</span>
      </span>
    </li>
  );
}

/** A label / value row in a summary list. */
export function SummaryRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-1.5 text-sm">
      <dt className="shrink-0 text-subtle">{label}</dt>
      <dd className="min-w-0 truncate text-right text-fg">{children}</dd>
    </div>
  );
}
