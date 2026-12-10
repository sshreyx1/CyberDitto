"use client";

import { lazy, Suspense, type ComponentType } from "react";

/**
 * Below-the-fold landing sections, hydrated only when they come near the
 * viewport. The server still renders their HTML, so they are there to read
 * (and for search engines) straight away; their JavaScript is fetched and
 * run only when someone scrolls close. While a lazy component is pending
 * during hydration, React keeps the server HTML inside its Suspense
 * boundary, so nothing flashes.
 */
function whenNear(key: string): Promise<void> {
  if (typeof window === "undefined" || typeof IntersectionObserver === "undefined") return Promise.resolve();
  return new Promise((resolve) => {
    const el = document.querySelector(`[data-defer="${key}"]`);
    if (!el) return resolve();
    const io = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          io.disconnect();
          resolve();
        }
      },
      { rootMargin: "600px 0px" },
    );
    io.observe(el);
  });
}

function deferred<P extends object>(key: string, load: () => Promise<ComponentType<P>>) {
  const Lazy = lazy(() => whenNear(key).then(load).then((C) => ({ default: C })));
  function Deferred(props: P) {
    return (
      <div data-defer={key}>
        <Suspense fallback={null}>
          <Lazy {...props} />
        </Suspense>
      </div>
    );
  }
  Deferred.displayName = `Deferred(${key})`;
  return Deferred;
}

export const LoopStepper = deferred("loop", () => import("./loop-stepper").then((m) => m.LoopStepper));
export const BeforeAfter = deferred("before-after", () => import("./before-after").then((m) => m.BeforeAfter));
export const CopilotLoop = deferred("copilot", () => import("./copilot-loop").then((m) => m.CopilotLoop));
export const ArchitectureLive = deferred("architecture", () => import("./architecture-live").then((m) => m.ArchitectureLive));
