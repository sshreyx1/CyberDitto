// Offline demo mode (docs/adr/0018-website-and-demo.md).
//
// The demo is the real console, with its API calls answered in the page
// by mock handlers (./fetch) instead of the control-plane API. Three
// things keep it isolated:
//
//  1. Demo mode is a per-tab flag (sessionStorage), set only by /demo and
//     cleared by "Exit demo". Nothing else turns it on.
//  2. While it is on, the API client uses DEMO_API_BASE, a same-origin path
//     that no server route answers. It never uses NEXT_PUBLIC_API_URL, so a
//     demo request cannot reach a real API even if the worker failed.
//  3. In demo mode the API client never calls fetch() for API paths: it
//     hands the request to demoFetch, which answers it in the page. The
//     handlers and fixtures are loaded by dynamic import, only in demo
//     mode, so they are not part of the console's normal bundle.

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

type DemoModule = { demoFetch: (url: string, init?: RequestInit) => Promise<Response>; resetDemoState: () => void };
let loaded: Promise<DemoModule> | null = null;

/** Loads the demo handlers once per page load. */
export function demoModule(): Promise<DemoModule> {
  if (!loaded) {
    loaded = import("./fetch");
    loaded.catch(() => {
      loaded = null;
    });
  }
  return loaded;
}

/** Resolves when the demo can answer requests. */
export async function demoReady(): Promise<void> {
  await demoModule();
  await unregisterOldWorker();
}

/** Answers one API request in the page (demo mode only). */
export async function demoFetch(url: string, init?: RequestInit): Promise<Response> {
  return (await demoModule()).demoFetch(url, init);
}

/** Leaves demo mode (used by "Exit demo"). */
export async function stopDemo(): Promise<void> {
  setDemoMode(false);
  await unregisterOldWorker();
}

// Earlier versions served the demo from a service worker. Remove any that
// a returning visitor still has registered.
async function unregisterOldWorker(): Promise<void> {
  try {
    if (!("serviceWorker" in navigator)) return;
    const registrations = await navigator.serviceWorker.getRegistrations();
    await Promise.all(
      registrations.filter((r) => r.active?.scriptURL.endsWith("/mockServiceWorker.js")).map((r) => r.unregister()),
    );
  } catch {
    // Nothing registered, or the browser refuses to list workers.
  }
}
