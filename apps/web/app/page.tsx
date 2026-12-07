"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { LoaderCircle } from "lucide-react";
import { ErrorNotice } from "@cyberditto/ui";
import { api } from "@/lib/api";
import { LogoMark } from "@/components/shell/logo";

// This page has no UI of its own — it decides where to send the visitor
// (first-run setup, login, or straight into the console) and gets out of
// the way. There is no marketing site yet (docs/MASTER_PLAN.md §10
// Phase 7), so "/" is purely a routing gate for now.
export default function Home() {
  const router = useRouter();
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const { initialized } = await api.setupStatus();
        if (cancelled) return;
        if (!initialized) {
          router.replace("/setup");
          return;
        }
        try {
          await api.me();
          if (!cancelled) router.replace("/overview");
        } catch {
          if (!cancelled) router.replace("/login");
        }
      } catch {
        if (!cancelled) setError("Could not reach the CyberDitto API. Is it running?");
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [router]);

  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-5 p-8">
      <h1 className="sr-only">CyberDitto</h1>
      <LogoMark className="size-7" />
      {error ? (
        <ErrorNotice className="max-w-sm">{error}</ErrorNotice>
      ) : (
        <p role="status" className="flex items-center gap-2 text-sm text-subtle">
          <LoaderCircle className="size-3.5 animate-spin" aria-hidden />
          Checking setup status...
        </p>
      )}
    </main>
  );
}
