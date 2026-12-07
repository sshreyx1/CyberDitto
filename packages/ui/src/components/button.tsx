import type { ComponentProps, ReactNode } from "react";
import { Slot } from "radix-ui";
import { cva, type VariantProps } from "class-variance-authority";
import { LoaderCircle } from "lucide-react";
import { cn } from "../cn";

export const buttonVariants = cva(
  [
    "inline-flex shrink-0 select-none items-center justify-center gap-1.5 whitespace-nowrap rounded-md font-medium",
    "transition-colors duration-100 disabled:pointer-events-none disabled:opacity-45",
    "[&_svg]:size-3.5 [&_svg]:shrink-0",
  ],
  {
    variants: {
      variant: {
        primary: "bg-primary text-primary-fg hover:bg-primary-hover",
        secondary: "border border-line-strong bg-surface text-fg hover:bg-raised",
        ghost: "text-muted hover:bg-hover hover:text-fg",
        danger: "bg-danger-solid text-danger-fg hover:bg-danger-hover",
        "danger-outline": "border border-danger/40 text-danger hover:bg-danger/10",
      },
      size: {
        sm: "h-7 px-2.5 text-xs",
        md: "h-8 px-3 text-sm",
        lg: "h-9 px-3.5 text-sm",
      },
    },
    defaultVariants: { variant: "secondary", size: "md" },
  },
);

export interface ButtonProps extends ComponentProps<"button">, VariantProps<typeof buttonVariants> {
  asChild?: boolean;
  loading?: boolean;
  leadingIcon?: ReactNode;
}

export function Button({
  className,
  variant,
  size,
  asChild,
  loading,
  leadingIcon,
  children,
  disabled,
  type,
  ...props
}: ButtonProps) {
  if (asChild) {
    return (
      <Slot.Root className={cn(buttonVariants({ variant, size }), className)} {...props}>
        {children}
      </Slot.Root>
    );
  }
  return (
    <button
      type={type ?? "button"}
      className={cn(buttonVariants({ variant, size }), className)}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      {...props}
    >
      {loading ? <LoaderCircle className="animate-spin" aria-hidden /> : leadingIcon}
      {children}
    </button>
  );
}

const iconButtonSizes = { sm: "size-7", md: "size-8" } as const;

export interface IconButtonProps extends ComponentProps<"button"> {
  /** Required: an icon-only button has no other accessible name. */
  "aria-label": string;
  size?: keyof typeof iconButtonSizes;
  variant?: "ghost" | "secondary";
}

export function IconButton({ className, size = "md", variant = "ghost", type, ...props }: IconButtonProps) {
  return (
    <button
      type={type ?? "button"}
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-md transition-colors duration-100 disabled:pointer-events-none disabled:opacity-45 [&_svg]:size-4",
        variant === "ghost" ? "text-subtle hover:bg-hover hover:text-fg" : "border border-line-strong bg-surface text-muted hover:text-fg",
        iconButtonSizes[size],
        className,
      )}
      {...props}
    />
  );
}
