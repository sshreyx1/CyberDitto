// "msw/browser" has no server build (its package exports map it to null
// for Node). The demo worker only ever starts in the browser, so the
// server-side bundle gets this stub instead (see next.config.ts).
export function setupWorker(): never {
  throw new Error("The demo worker runs in the browser only.");
}

export type SetupWorker = never;
