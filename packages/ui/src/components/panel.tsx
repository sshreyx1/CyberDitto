import type { ComponentProps, ReactNode } from "react";
import { cn } from "../cn";

/** The basic bordered container. Flat: a hairline, no shadow. */
export function Panel({ className, ...props }: ComponentProps<"section">) {
  return <section className={cn("rounded-lg border border-line bg-surface", className)} {...props} />;
}

export function PanelHeader({
  title,
  description,
  actions,
  className,
  id,
}: {
  title: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  className?: string;
  /** Id for the heading, so the panel can be `aria-labelledby` it. */
  id?: string;
}) {
  return (
    <header className={cn("flex min-h-11 items-center justify-between gap-3 border-b border-line px-4 py-2.5", className)}>
      <div className="min-w-0">
        <h2 id={id} className="truncate text-sm font-medium text-fg">
          {title}
        </h2>
        {description && <p className="mt-0.5 text-xs text-subtle">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 items-center gap-1.5">{actions}</div>}
    </header>
  );
}

export function PanelBody({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("p-4", className)} {...props} />;
}

export function PanelFooter({ className, ...props }: ComponentProps<"div">) {
  return <div className={cn("flex items-center gap-2 border-t border-line px-4 py-2.5 text-xs text-subtle", className)} {...props} />;
}

/** A small labelled metric, used in stat strips. */
export function Stat({
  label,
  value,
  hint,
  className,
  icon,
}: {
  label: ReactNode;
  value: ReactNode;
  hint?: ReactNode;
  className?: string;
  icon?: ReactNode;
}) {
  return (
    <div className={cn("min-w-0", className)}>
      <div className="flex items-center gap-1.5 text-xs text-subtle [&_svg]:size-3.5">
        {icon}
        {label}
      </div>
      <div className="mt-1 text-xl font-medium tabular-nums tracking-tight text-fg">{value}</div>
      {hint && <div className="mt-0.5 text-xs text-subtle">{hint}</div>}
    </div>
  );
}
