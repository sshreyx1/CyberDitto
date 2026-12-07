// Loaded only by dynamic import from ./mode, so MSW and the fixtures are
// fetched only by a tab that entered the demo.
import { setupWorker, type SetupWorker } from "msw/browser";
import { handlers } from "./handlers";
import { resetDemoState } from "./store";

let worker: SetupWorker | null = null;

export async function startDemoWorker(): Promise<void> {
  if (!("serviceWorker" in navigator)) {
    throw new Error("This browser can't run the offline demo (no service worker support).");
  }
  worker ??= setupWorker(...handlers);
  await worker.start({
    quiet: true,
    serviceWorker: { url: "/mockServiceWorker.js" },
    // Next.js assets, fonts and pages are real; only demo API paths are mocked.
    onUnhandledFrame: "bypass",
  });
}

export async function stopDemoWorker(): Promise<void> {
  await worker?.stop();
  worker = null;
  const registrations = await navigator.serviceWorker.getRegistrations();
  await Promise.all(
    registrations.filter((r) => r.active?.scriptURL.endsWith("/mockServiceWorker.js")).map((r) => r.unregister()),
  );
}

export { resetDemoState };
