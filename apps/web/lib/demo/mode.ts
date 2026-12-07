// Offline demo mode (docs/adr/0018-website-and-demo.md).
//
// The demo is the real console, pointed at a Mock Service Worker instead
// of the control-plane API. Three things keep it isolated:
//
//  1. Demo mode is a per-tab flag (sessionStorage), set only by /demo and
//     cleared by "Exit demo". Nothing else turns it on.
//  2. While it is on, the API client uses DEMO_API_BASE, a same-origin path
//     that no server route answers. It never uses NEXT_PUBLIC_API_URL, so a
//     demo request cannot reach a real API even if the worker failed.
//  3. Every request waits for the worker to be running first. MSW and the
//     synthetic fixtures are loaded by dynamic import, only in demo mode, so
//     they are not part of the console's normal bundle.

export const DEMO_FLAG_KEY = "cd-demo";
export const DEMO_TOUR_KEY = "cd-demo-tour";
export const DEMO_STORE_KEY = "cd-demo-store";

/** Same-origin and unanswered by any route: see point 2 above. */
export const DEMO_API_BASE = "/__demo-api";

export function isDemoMode(): boolean {
  if (typeof window === "undefined") return false;
  try {
    return window.sessionStorage.getItem(DEMO_FLAG_KEY) === "1";
  } catch {
    return false;
  }
}

export function setDemoMode(on: boolean): void {
  try {
    if (on) {
      window.sessionStorage.setItem(DEMO_FLAG_KEY, "1");
    } else {
      window.sessionStorage.removeItem(DEMO_FLAG_KEY);
      window.sessionStorage.removeItem(DEMO_TOUR_KEY);
      window.sessionStorage.removeItem(DEMO_STORE_KEY);
    }
  } catch {
    // sessionStorage unavailable: demo mode cannot be entered.
  }
  window.dispatchEvent(new Event("cd-demo-change"));
}

let ready: Promise<void> | null = null;

/** Starts the mock worker once per page load; resolves when it intercepts. */
export function demoReady(): Promise<void> {
  if (!ready) {
    ready = import("./worker").then((m) => m.startDemoWorker());
    ready.catch(() => {
      ready = null;
    });
  }
  return ready;
}

/** Stops interception and unregisters the worker (used by "Exit demo"). */
export async function stopDemo(): Promise<void> {
  setDemoMode(false);
  try {
    const m = await import("./worker");
    await m.stopDemoWorker();
  } catch {
    // Nothing was running.
  }
  ready = null;
}
