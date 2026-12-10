import Link from "next/link";
import type { ComponentProps, ReactNode } from "react";
import { ArrowRight, ArrowUpRight } from "lucide-react";
import { buttonVariants, cn } from "@cyberditto/ui";

/**
 * The site's frame: a fixed-width column bounded by hairlines, with every
 * section separated by a hairline and a small cross where lines meet.
 */
export function Section({
  children,
  className,
  inner,
  id,
  bleed,
  ...props
}: ComponentProps<"section"> & { inner?: string; bleed?: boolean }) {
  return (
    // Below-the-fold sections skip layout and paint until they near the
    // viewport (content-visibility), which keeps the first render cheap. It
    // clips at the section's box, so 6px of padding keeps the corner marks.
    <section id={id} className={cn("relative -mt-[6px] pt-[6px] [contain-intrinsic-size:auto_900px] [content-visibility:auto]", className)} {...props}>
      <div className={cn("relative mx-auto max-w-[1200px] border-x border-t border-line", !bleed && "px-6 py-20 sm:px-10 lg:py-24", inner)}>
        <Cross className="-left-[5px] -top-[5px]" />
        <Cross className="-right-[5px] -top-[5px]" />
        {children}
      </div>
    </section>
  );
}

function Cross({ className }: { className?: string }) {
  return (
    <svg aria-hidden viewBox="0 0 9 9" className={cn("absolute z-10 size-[9px] text-line-strong", className)}>
      <path d="M4.5 0v9M0 4.5h9" stroke="currentColor" strokeWidth="1" />
    </svg>
  );
}

export function Eyebrow({ children, className }: { children: ReactNode; className?: string }) {
  return <p className={cn("font-mono text-2xs uppercase tracking-[0.14em] text-subtle", className)}>{children}</p>;
}

export function SectionHeading({
  eyebrow,
  title,
  lede,
  className,
  as: As = "h2",
}: {
  eyebrow?: ReactNode;
  title: ReactNode;
  lede?: ReactNode;
  className?: string;
  as?: "h1" | "h2";
}) {
  return (
    <div className={cn("max-w-[44rem]", className)}>
      {eyebrow && <Eyebrow className="mb-4">{eyebrow}</Eyebrow>}
      <As
        className={cn(
          "text-balance font-semibold tracking-[-0.03em] text-fg",
          As === "h1" ? "text-[40px] leading-[1.05] sm:text-[52px]" : "text-[28px] leading-[1.12] sm:text-[34px]",
        )}
      >
        {title}
      </As>
      {lede && <p className="mt-4 text-pretty text-[15px] leading-7 text-muted sm:text-base sm:leading-7">{lede}</p>}
    </div>
  );
}

/** A plain-language paragraph at marketing size. */
export function Lede({ className, ...props }: ComponentProps<"p">) {
  return <p className={cn("text-pretty text-[15px] leading-7 text-muted", className)} {...props} />;
}

export function CtaLink({
  href,
  children,
  variant = "primary",
  external,
  className,
}: {
  href: string;
  children: ReactNode;
  variant?: "primary" | "secondary" | "ghost";
  external?: boolean;
  className?: string;
}) {
  const cls = cn(buttonVariants({ variant, size: "lg" }), "h-10 px-4 text-sm [&_svg]:size-4", className);
  if (external) {
    return (
      <a href={href} className={cls} target="_blank" rel="noreferrer">
        {children}
        <ArrowUpRight aria-hidden />
        <span className="sr-only"> (opens in a new tab)</span>
      </a>
    );
  }
  return (
    <Link href={href} className={cls}>
      {children}
      <ArrowRight aria-hidden />
    </Link>
  );
}

/** A window-like frame around a piece of product UI. */
export function ProductFrame({
  path,
  children,
  className,
  bodyClassName,
  label,
}: {
  path: string;
  children: ReactNode;
  className?: string;
  bodyClassName?: string;
  /** Accessible name for the figure. */
  label: string;
}) {
  return (
    <figure aria-label={label} className={cn("overflow-hidden rounded-lg border border-line-strong bg-bg", className)}>
      <div className="flex h-9 items-center justify-between gap-3 border-b border-line bg-sidebar px-3">
        <div className="flex min-w-0 items-center gap-2 font-mono text-2xs text-subtle">
          <span aria-hidden className="inline-block size-1.5 rounded-full bg-line-strong" />
          <span className="truncate">{path}</span>
        </div>
        <span className="font-mono text-2xs text-faint">synthetic data</span>
      </div>
      <div className={cn("bg-bg", bodyClassName)}>{children}</div>
    </figure>
  );
}

/** Mono key/value chips used inside small product renders. */
export function Mono({ className, ...props }: ComponentProps<"span">) {
  return <span className={cn("font-mono text-2xs text-subtle", className)} {...props} />;
}
