import type { ReactNode } from "react";
import { cn } from "@cyberditto/ui";

/** Standard page frame: consistent max width and gutters for every console page. */
export function Page({ children, className, wide }: { children: ReactNode; className?: string; wide?: boolean }) {
  return <div className={cn("animate-rise mx-auto w-full px-4 py-6 lg:px-8", wide ? "max-w-[1600px]" : "max-w-[1240px]", className)}>{children}</div>;
}

export function PageHeader({
  title,
  description,
  actions,
  meta,
  className,
}: {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  meta?: ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("mb-6 flex flex-wrap items-end justify-between gap-x-6 gap-y-3", className)}>
      <div className="min-w-0 max-w-3xl">
        {meta && <div className="mb-2 flex flex-wrap items-center gap-2">{meta}</div>}
        <h1 className="text-2xl font-semibold text-fg">{title}</h1>
        {description && <div className="mt-1 text-sm text-subtle">{description}</div>}
      </div>
      {actions && <div className="flex max-w-full flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

/** Monospace id with a muted prefix label, e.g. "snapshot 1a2b3c4d". */
export function IdText({ label, id, full }: { label?: string; id: string; full?: boolean }) {
  return (
    <span className="inline-flex items-baseline gap-1 text-xs text-subtle" title={id}>
      {label && <span>{label}</span>}
      <span className="font-mono text-muted">{full ? id : id.slice(0, 8)}</span>
    </span>
  );
}
