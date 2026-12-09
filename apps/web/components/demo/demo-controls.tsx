"use client";

import { useCallback, useSyncExternalStore } from "react";
import { createPortal } from "react-dom";
import { usePathname, useRouter } from "next/navigation";
import { ArrowLeft, ArrowRight, FlaskConical, LogOut, Map as MapIcon, RotateCcw, X } from "lucide-react";
import { Badge, Button, cn, IconButton, Tooltip } from "@cyberditto/ui";
import { DEMO_TOUR_KEY, isDemoMode, stopDemo } from "@/lib/demo/mode";
import { TOUR } from "./tour";

const CHANGE = "cd-demo-change";

function subscribe(onChange: () => void) {
  window.addEventListener(CHANGE, onChange);
  window.addEventListener("storage", onChange);
  return () => {
    window.removeEventListener(CHANGE, onChange);
    window.removeEventListener("storage", onChange);
  };
}

function readTour(): string | null {
  try {
    return window.sessionStorage.getItem(DEMO_TOUR_KEY);
  } catch {
    return null;
  }
}

/** True in a tab that entered /demo. Always false on the server. */
export function useDemoMode(): boolean {
  return useSyncExternalStore(subscribe, isDemoMode, () => false);
}

/** The current tour step, or null when the tour is closed. */
function useTourStep(): [number | null, (step: number | null) => void] {
  const raw = useSyncExternalStore(subscribe, readTour, () => null);
  const parsed = raw === null ? null : Number.parseInt(raw, 10);
  const step = parsed !== null && Number.isInteger(parsed) && parsed >= 0 && parsed < TOUR.length ? parsed : null;
  const set = useCallback((next: number | null) => {
    try {
      if (next === null) window.sessionStorage.setItem(DEMO_TOUR_KEY, "closed");
      else window.sessionStorage.setItem(DEMO_TOUR_KEY, String(next));
    } catch {
      // ignore
    }
    window.dispatchEvent(new Event(CHANGE));
  }, []);
  return [step, set];
}

function TourCard({ step, onStep }: { step: number; onStep: (s: number | null) => void }) {
  const router = useRouter();
  const pathname = usePathname();
  const s = TOUR[step]!;
  const here = pathname === s.href.split("?")[0];
  const go = (n: number) => {
    onStep(n);
    router.push(TOUR[n]!.href);
  };
  return (
    <section
      aria-label="Guided tour"
      className="fixed bottom-4 right-4 z-40 w-[min(360px,calc(100vw-2rem))] animate-pop-in rounded-lg border border-line-strong bg-raised shadow-pop"
    >
      <header className="flex items-center justify-between gap-2 border-b border-line px-4 py-2.5">
        <p className="font-mono text-2xs uppercase tracking-[0.1em] text-subtle">
          Tour · {step + 1}/{TOUR.length} · {s.stage}
        </p>
        <IconButton size="sm" aria-label="Close the tour" onClick={() => onStep(null)}>
          <X />
        </IconButton>
      </header>
      <div className="px-4 py-3">
        <h2 className="text-sm font-medium text-fg">{s.title}</h2>
        <p className="mt-1 text-sm text-muted">{s.body}</p>
        <ol className="mt-3 flex gap-1" aria-hidden>
          {TOUR.map((t, i) => (
            <li key={t.stage + i} className={cn("h-0.5 flex-1 rounded-full", i <= step ? "bg-fg/70" : "bg-active")} />
          ))}
        </ol>
      </div>
      <footer className="flex items-center justify-between gap-2 border-t border-line px-4 py-2.5">
        <Button size="sm" variant="ghost" disabled={step === 0} onClick={() => go(step - 1)} leadingIcon={<ArrowLeft />}>
          Back
        </Button>
        <div className="flex items-center gap-1.5">
          {!here && (
            <Button size="sm" onClick={() => router.push(s.href)}>
              Show me
            </Button>
          )}
          {step < TOUR.length - 1 ? (
            <Button size="sm" variant="primary" onClick={() => go(step + 1)}>
              Next <ArrowRight />
            </Button>
          ) : (
            <Button size="sm" variant="primary" onClick={() => onStep(null)}>
              Finish
            </Button>
          )}
        </div>
      </footer>
    </section>
  );
}

/**
 * Shown in the console top bar of a demo tab: the "Demo data" badge, the
 * guided tour, reset and exit. Renders nothing outside demo mode.
 */
export function DemoControls() {
  const demo = useDemoMode();
  const [step, setStep] = useTourStep();
  const router = useRouter();
  if (!demo) return null;

  async function exit() {
    await stopDemo();
    // A full page load on purpose: it drops the demo's in-memory client
    // state.
    window.location.assign(new URL("/", window.location.origin));
  }

  return (
    <>
      <div className="mr-1 flex items-center gap-1">
        <Tooltip content="Synthetic data served in your browser. Nothing is sent to a CyberDitto API.">
          <Badge tone="logged" tabIndex={0} data-testid="demo-badge">
            <FlaskConical aria-hidden />
            <span className="max-sm:sr-only">Demo data</span>
          </Badge>
        </Tooltip>
        {step === null && (
          <Button
            className="max-sm:hidden"
            size="sm"
            variant="ghost"
            leadingIcon={<MapIcon />}
            onClick={() => {
              setStep(0);
              router.push(TOUR[0]!.href);
            }}
          >
            <span className="max-sm:sr-only">Tour</span>
          </Button>
        )}
        <Tooltip content="Reset the demo data and restart the tour">
          <IconButton className="max-sm:hidden" aria-label="Reset demo" onClick={() => window.location.assign(new URL("/demo?reset=1", window.location.origin))}>
            <RotateCcw />
          </IconButton>
        </Tooltip>
        <Tooltip content="Leave the demo">
          <IconButton aria-label="Exit demo" onClick={exit}>
            <LogOut />
          </IconButton>
        </Tooltip>
      </div>
      {/* Portalled: the top bar is a containing block for fixed children. */}
      {step !== null && createPortal(<TourCard step={step} onStep={setStep} />, document.body)}
    </>
  );
}

