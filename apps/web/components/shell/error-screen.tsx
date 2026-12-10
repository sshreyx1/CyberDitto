"use client";

import { useEffect } from "react";
import { buttonVariants, cn } from "@cyberditto/ui";
import { LogoMark } from "@/components/shell/logo";

/**
 * The page shown when a screen throws while rendering: on brand, says what
 * happened in plain words, and offers a retry, the way back and Home. The
 * error's digest (never its message, which may hold data) is shown so a
 * report can be matched to the server log.
 */
export function ErrorScreen({
  error,
  reset,
  home = "/overview",
  className,
}: {
  error: Error & { digest?: string };
  reset: () => void;
  home?: string;
  className?: string;
}) {
  useEffect(() => {
    console.error(error);
  }, [error]);
  return (
    <div role="alert" className={cn("flex min-h-[60vh] flex-col items-center justify-center gap-5 px-6 py-16 text-center", className)}>
      <LogoMark className="size-14 opacity-90" />
      <div className="max-w-md">
        <h1 className="font-display text-2xl font-semibold tracking-tight text-fg">Something broke on this page</h1>
        <p className="mt-2 text-sm leading-6 text-muted">
          Your data is safe: nothing was changed. Try loading it again, or go back to where you were.
        </p>
      </div>
      <div className="flex flex-wrap items-center justify-center gap-2">
        <button type="button" onClick={reset} className={cn(buttonVariants({ variant: "primary" }), "h-9 px-4")}>
          Try again
        </button>
        <button type="button" onClick={() => history.back()} className={cn(buttonVariants({ variant: "secondary" }), "h-9 px-4")}>
          Go back
        </button>
        <a href={home} className={cn(buttonVariants({ variant: "ghost" }), "h-9 px-4")}>
          Home
        </a>
      </div>
      {error.digest && <p className="font-mono text-2xs text-subtle">Reference {error.digest}</p>}
    </div>
  );
}
