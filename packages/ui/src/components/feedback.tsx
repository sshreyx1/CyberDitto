"use client";

import type { ComponentProps, ReactNode } from "react";
import { Separator as SeparatorPrimitive } from "radix-ui";
import { Toaster as SonnerToaster, toast } from "sonner";
import { CircleAlert } from "lucide-react";
import { cn } from "../cn";

export { toast };

/** Toasts: bottom-right, flat, token-coloured. Announced politely by sonner. */
export function Toaster({ theme }: { theme: "dark" | "light" }) {
  return (
    <SonnerToaster
      theme={theme}
      position="bottom-right"
      gap={8}
      visibleToasts={4}
      toastOptions={{
        unstyled: true,
        classNames: {
          toast:
            "flex w-[356px] items-start gap-2.5 rounded-lg border border-line-strong bg-raised p-3 text-sm text-fg shadow-pop [&_svg]:size-4",
          title: "font-medium",
          description: "mt-0.5 text-xs text-subtle",
          success: "[&_[data-icon]]:text-blocked",
          error: "[&_[data-icon]]:text-danger",
          actionButton: "ml-auto rounded-md bg-primary px-2 py-1 text-xs text-primary-fg",
        },
      }}
    />
  );
}

export function Skeleton({ className, ...props }: ComponentProps<"div">) {
  return <div aria-hidden className={cn("animate-shimmer rounded-md bg-active", className)} {...props} />;
}

/** Skeleton rows for a table-shaped loading state. */
export function SkeletonRows({ rows = 5, className }: { rows?: number; className?: string }) {
  return (
    <div className={cn("divide-y divide-line", className)} role="status" aria-label="Loading">
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex h-10 items-center gap-4 px-4">
          <Skeleton className="h-3 w-24" />
          <Skeleton className="h-3 flex-1" style={{ maxWidth: `${60 - ((i * 7) % 25)}%` }} />
          <Skeleton className="h-3 w-12" />
        </div>
      ))}
    </div>
  );
}

export function EmptyState({
  icon,
  title,
  description,
  action,
  className,
  compact,
}: {
  icon?: ReactNode;
  title: ReactNode;
  description?: ReactNode;
  action?: ReactNode;
  className?: string;
  compact?: boolean;
}) {
  return (
    <div className={cn("flex flex-col items-start", compact ? "px-4 py-6" : "px-6 py-10", className)}>
      {icon && (
        <div className="mb-3 inline-flex size-8 items-center justify-center rounded-md border border-line-strong bg-inset text-subtle [&_svg]:size-4">
          {icon}
        </div>
      )}
      <p className="text-sm font-medium text-fg">{title}</p>
      {description && <div className="mt-1 max-w-md text-sm text-subtle">{description}</div>}
      {action && <div className="mt-4 flex items-center gap-2">{action}</div>}
    </div>
  );
}

/** Inline error callout. `role="alert"` so it is announced when it appears. */
export function ErrorNotice({ title, children, className, action }: { title?: ReactNode; children?: ReactNode; className?: string; action?: ReactNode }) {
  return (
    <div role="alert" className={cn("flex items-start gap-2.5 rounded-lg border border-danger/30 bg-danger/[0.07] px-3 py-2.5 text-sm", className)}>
      <CircleAlert className="mt-0.5 size-4 shrink-0 text-danger" aria-hidden />
      <div className="min-w-0 flex-1">
        {title && <p className="font-medium text-fg">{title}</p>}
        {children && <div className={cn("text-muted", title && "mt-0.5")}>{children}</div>}
      </div>
      {action}
    </div>
  );
}

/** Neutral or cautionary inline note. */
export function Callout({
  icon,
  children,
  tone = "neutral",
  className,
}: {
  icon?: ReactNode;
  children: ReactNode;
  tone?: "neutral" | "caution";
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex items-start gap-2.5 rounded-lg border px-3 py-2.5 text-sm [&_svg]:mt-0.5 [&_svg]:size-4 [&_svg]:shrink-0",
        tone === "caution" ? "border-logged/30 bg-logged/[0.06] text-muted [&_svg]:text-logged" : "border-line bg-inset text-muted [&_svg]:text-subtle",
        className,
      )}
    >
      {icon}
      <div className="min-w-0">{children}</div>
    </div>
  );
}

export function Kbd({ className, ...props }: ComponentProps<"kbd">) {
  return (
    <kbd
      className={cn(
        "inline-flex h-[18px] min-w-[18px] items-center justify-center rounded-[4px] border border-line-strong bg-inset px-1 font-sans text-2xs font-medium text-subtle",
        className,
      )}
      {...props}
    />
  );
}

export function Separator({ className, orientation = "horizontal", ...props }: ComponentProps<typeof SeparatorPrimitive.Root>) {
  return (
    <SeparatorPrimitive.Root
      orientation={orientation}
      className={cn("shrink-0 bg-line", orientation === "horizontal" ? "h-px w-full" : "h-full w-px", className)}
      {...props}
    />
  );
}

/** Definition list for key/value metadata blocks. */
export function MetaList({ items, className }: { items: { label: ReactNode; value: ReactNode }[]; className?: string }) {
  return (
    <dl className={cn("grid grid-cols-[minmax(7rem,auto)_1fr] gap-x-4 gap-y-2 text-sm", className)}>
      {items.map((item, i) => (
        <div key={i} className="contents">
          <dt className="text-subtle">{item.label}</dt>
          <dd className="min-w-0 break-words text-fg">{item.value}</dd>
        </div>
      ))}
    </dl>
  );
}
