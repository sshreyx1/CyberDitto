import type { ComponentProps, ReactNode } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "../cn";

export const badgeVariants = cva(
  "inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-[5px] border font-medium leading-none [&_svg]:size-3 [&_svg]:shrink-0",
  {
    variants: {
      tone: {
        neutral: "border-line-strong bg-hover text-muted",
        accent: "border-accent/30 bg-accent-soft text-accent",
        blocked: "border-blocked/30 bg-blocked/10 text-blocked",
        detected: "border-detected/30 bg-detected/10 text-detected",
        logged: "border-logged/30 bg-logged/10 text-logged",
        missed: "border-missed/30 bg-missed/10 text-missed",
        danger: "border-danger/30 bg-danger/10 text-danger",
        outline: "border-line-strong bg-transparent text-muted",
      },
      size: {
        sm: "h-[18px] px-1.5 text-2xs",
        md: "h-5 px-1.5 text-xs",
      },
    },
    defaultVariants: { tone: "neutral", size: "md" },
  },
);

export type BadgeTone = NonNullable<VariantProps<typeof badgeVariants>["tone"]>;

export interface BadgeProps extends ComponentProps<"span">, VariantProps<typeof badgeVariants> {}

export function Badge({ className, tone, size, ...props }: BadgeProps) {
  return <span className={cn(badgeVariants({ tone, size }), className)} {...props} />;
}

const dotTone: Record<BadgeTone, string> = {
  neutral: "text-neutral",
  accent: "text-accent",
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
  danger: "text-danger",
  outline: "text-subtle",
};

export interface StatusPillProps extends Omit<ComponentProps<"span">, "children"> {
  tone: BadgeTone;
  /** An icon is mandatory: status must never be conveyed by colour alone. */
  icon: ReactNode;
  label: ReactNode;
  /** Render without the pill chrome (icon + label inline, e.g. in dense tables). */
  bare?: boolean;
}

/**
 * A status indicator that carries meaning three ways: colour, an icon whose
 * shape differs per status, and a text label.
 */
export function StatusPill({ tone, icon, label, bare, className, ...props }: StatusPillProps) {
  if (bare) {
    return (
      <span className={cn("inline-flex items-center gap-1.5 whitespace-nowrap text-sm text-fg", className)} {...props}>
        <span className={cn("inline-flex [&_svg]:size-3.5", dotTone[tone])} aria-hidden>
          {icon}
        </span>
        {label}
      </span>
    );
  }
  return (
    <Badge tone={tone} className={className} {...props}>
      <span aria-hidden className="inline-flex">
        {icon}
      </span>
      {label}
    </Badge>
  );
}
