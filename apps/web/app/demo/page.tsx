"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { FlaskConical, LoaderCircle } from "lucide-react";
import { ErrorNotice } from "@cyberditto/ui";
import { Wordmark } from "@/components/shell/logo";
import { DEMO_TOUR_KEY, demoReady, setDemoMode } from "@/lib/demo/mode";
import { TOUR } from "@/components/demo/tour";

// Entry point of the offline demo (docs/adr/0018-website-and-demo.md):
// turns demo mode on for this tab, starts the mock worker, then opens the
// real console at the first tour step. `?reset=1` restores the seed data.
export default function DemoPage() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    const reset = new URLSearchParams(window.location.search).has("reset");
    setDemoMode(true);
    (async () => {
      try {
        await demoReady();
        if (reset) (await import("@/lib/demo/store")).resetDemoState();
        window.sessionStorage.setItem(DEMO_TOUR_KEY, "0");
        if (!cancelled) router.replace(TOUR[0]!.href);
      } catch (err) {
        setDemoMode(false);
        if (!cancelled) setError(err instanceof Error ? err.message : "The demo could not start in this browser.");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [router]);

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-6 bg-bg p-8 text-center">
      <Wordmark className="text-sm" />
      <h1 className="sr-only">CyberDitto demo</h1>
      {error ? (
        <div className="max-w-sm space-y-3">
          <ErrorNotice>{error}</ErrorNotice>
          <Link href="/" className="text-sm text-subtle underline-offset-4 hover:text-fg hover:underline">
            Back to the site
          </Link>
        </div>
      ) : (
        <div className="max-w-sm space-y-3">
          <p role="status" className="flex items-center justify-center gap-2 text-sm text-muted">
            <LoaderCircle className="size-3.5 animate-spin" aria-hidden />
            Starting the offline demo...
          </p>
          <p className="flex items-start gap-2 text-left text-xs text-subtle">
            <FlaskConical className="mt-0.5 size-3.5 shrink-0 text-logged" aria-hidden />
            The console runs in your browser on synthetic data. No request leaves this tab for a CyberDitto API, and nothing
            you do here is stored anywhere but this tab.
          </p>
        </div>
      )}
    </main>
  );
}
