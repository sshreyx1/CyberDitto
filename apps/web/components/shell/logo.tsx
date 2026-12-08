import { cn } from "@cyberditto/ui";

/**
 * The CyberDitto mark: a solid shape and its outlined mirror image —
 * source and twin. Original artwork.
 */
export function LogoMark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 20 20" className={cn("size-5", className)} aria-hidden>
      <path d="M9 3H6a4 4 0 0 0-4 4v6a4 4 0 0 0 4 4h3V3Z" className="fill-brand" />
      <path d="M11.75 3.75H14A3.25 3.25 0 0 1 17.25 7v6A3.25 3.25 0 0 1 14 16.25h-2.25V3.75Z" className="fill-none stroke-fg" strokeWidth="1.5" />
    </svg>
  );
}

export function Wordmark({ className }: { className?: string }) {
  return (
    <span className={cn("font-display inline-flex items-center gap-2 font-semibold tracking-tight text-fg", className)}>
      <LogoMark />
      CyberDitto
    </span>
  );
}
