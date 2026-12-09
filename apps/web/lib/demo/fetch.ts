// Loaded only by dynamic import from ./mode, so the handlers and the
// synthetic fixtures are fetched only by a tab that entered the demo.
//
// Demo requests are answered here, in the page, by the same MSW handlers a
// service worker would use. No service worker is registered: browsers
// refuse one on an origin whose certificate they don't trust (a
// self-signed install) and in some private modes, and the demo should
// work everywhere the console does.
import { getResponse } from "msw";
import { handlers } from "./handlers";
import { resetDemoState } from "./store";

export async function demoFetch(url: string, init?: RequestInit): Promise<Response> {
  const request = new Request(new URL(url, window.location.origin), init);
  const response = await getResponse(handlers, request);
  return response ?? new Response(JSON.stringify({ title: "Not Found" }), { status: 404, headers: { "Content-Type": "application/json" } });
}

export { resetDemoState };
