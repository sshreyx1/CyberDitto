import type { Page, Route } from "@playwright/test";
import * as data from "./fixtures/data";

export const API = "http://localhost:8080";

export interface MockOptions {
  /** Let the first-run welcome guide appear. */
  welcome?: boolean;
  /** Every list endpoint returns an empty list (first-run state). */
  empty?: boolean;
  /** Every request fails with 500 (API error state). */
  failing?: boolean;
  /** The Copilot is enabled (it is off by default, as on a fresh install). */
  copilot?: boolean;
}

function json(route: Route, body: unknown, status = 200) {
  return route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
}

function problem(route: Route, status: number, title: string) {
  return route.fulfill({ status, contentType: "application/problem+json", body: JSON.stringify({ title, detail: "" }) });
}

/** Serves the control-plane API from synthetic fixtures via page.route. */
export async function mockApi(page: Page, opts: MockOptions = {}) {
  const empty = opts.empty ?? false;
  // The first-run welcome guide is covered by its own test; elsewhere it
  // would sit over the page under test.
  if (!opts.welcome) await page.addInitScript(() => window.localStorage.setItem("cd-welcome-v1", "1"));

  await page.route(`${API}/api/v1/**`, async (route) => {
    const url = new URL(route.request().url());
    const path = url.pathname.replace(/^\/api\/v1/, "");
    const method = route.request().method();
    const seg = path.split("/").filter(Boolean);

    if (path === "/auth/setup-status") return json(route, { initialized: true });
    if (path === "/me") return json(route, data.me);
    if (path === "/me/passkeys" && method === "GET") return json(route, { passkeys: [] });
    if (path === "/invites/lookup") return problem(route, 404, "Not Found");
    if (opts.failing) return problem(route, 500, "Internal Server Error");

    if (method === "POST") {
      if (path === "/auth/logout") return route.fulfill({ status: 204 });
      return problem(route, 409, "Not available in UI tests");
    }

    // /twins/:id/events — a short SSE replay of a build.
    if (seg[0] === "twins" && seg[2] === "events") {
      const body = data.twinEvents.map((e) => `data: ${JSON.stringify(e)}\n\n`).join("");
      return route.fulfill({ status: 200, contentType: "text/event-stream", body });
    }

    switch (seg[0]) {
      case "scan":
        return json(route, { local_scan: true, local_scan_reason: "", collector_available: true });
      case "scans":
        return json(route, { scans: [] });
      case "members":
        return json(route, {
          members: [
            { user_id: data.me.user_id, email: data.me.email, role: data.me.role, approver: data.me.approver, joined_at: "2026-11-01T09:00:00Z", you: true },
            { user_id: "00000000-0000-4000-8000-0000000000a2", email: "analyst@example.test", role: "analyst", approver: false, joined_at: "2026-11-20T09:00:00Z", you: false },
          ],
          invites: [
            { id: "00000000-0000-4000-8000-0000000000b1", email: "new@example.test", role: "viewer", approver: false, created_at: "2026-12-08T09:00:00Z", expires_at: "2026-12-15T09:00:00Z" },
          ],
        });
      case "tokens":
        return json(route, { tokens: [] });
      case "copilot":
        if (!opts.copilot) return path === "/copilot/status" ? json(route, { enabled: false }) : problem(route, 404, "Not Found");
        if (seg[1] === "status") return json(route, data.copilotStatus);
        if (seg[1] === "threads" && seg.length === 2) return json(route, { threads: data.copilotThreads });
        if (seg[1] === "threads") {
          const own = seg[2] === data.copilotThreads[0]!.id;
          return json(route, {
            thread: data.copilotThreads.find((t) => t.id === seg[2]) ?? data.copilotThreads[0],
            messages: own ? data.copilotMessages : [],
            approvals: own ? data.copilotApprovals : [],
          });
        }
        return problem(route, 404, "Not Found");
      case "assets":
        if (seg.length === 1) return json(route, { assets: empty ? [] : data.assets });
        if (seg[2] === "snapshots") return json(route, { snapshots: empty ? [] : data.snapshots });
        // Only lab-ws-01 has assessments, as in the demo.
        if (seg[2] === "assessments") return json(route, { assessments: empty || seg[1] !== data.assets[0]!.id ? [] : data.assessments });
        // Continuous validation: only lab-ws-01 is scanned by "Scan this PC".
        if (seg[2] === "scan-schedule") return json(route, seg[1] === data.assets[0]!.id ? data.scanSchedule : data.uploadOnlySchedule);
        if (seg[2] === "proven-fixes") return json(route, seg[1] === data.assets[0]!.id ? data.provenFixes : { fixes: [], twins: [] });
        return json(route, data.assets.find((a) => a.id === seg[1]) ?? data.assets[0]);
      case "assessments":
        if (seg.length === 1) return json(route, { assessments: empty ? [] : data.assessments });
        if (seg[2] === "gaps") return json(route, data.gaps);
        if (seg[2] === "remediation") return json(route, data.remediation);
        if (seg[2] === "diff") return json(route, seg[1] === data.driftDiff.after.id ? data.driftDiff : data.diff);
        return json(route, data.latestAssessment);
      case "standing-authorisations":
        return json(route, {
          ...data.standingAuthorisations,
          authorisations: data.standingAuthorisations.authorisations.filter((a) => a.asset_id === url.searchParams.get("asset_id")),
        });
      case "attack":
        return json(route, data.catalog);
      case "runs":
        if (seg.length === 1) return json(route, { runs: empty ? [] : data.runs });
        if (seg[2] === "detections") return json(route, data.demoDetections(data.runs.find((r) => r.id === seg[1]) ?? data.runs[0]!));
        return json(route, data.runs.find((r) => r.id === seg[1]) ?? data.runs[0]);
      case "twins":
        if (seg.length === 1) return json(route, { twins: empty ? [] : data.twins });
        return json(route, data.twins.find((t) => t.id === seg[1]) ?? data.twins[0]);
      case "baselines": {
        // Test a baseline (docs/adr/0028-baseline-validation.md).
        if (seg[1] === "templates") return json(route, data.baselineTemplates);
        if (seg[1] === "validations" && seg.length === 2) {
          const named = data.baselineValidations.map((v) => ({ ...v, baseline_name: data.baselines.find((b) => b.id === v.baseline_id)?.name ?? "" }));
          return json(route, { validations: empty ? [] : named });
        }
        if (seg[1] === "validations") {
          const v = data.baselineValidations.find((x) => x.run_id === seg[2]) ?? data.baselineValidations[0]!;
          return json(route, { ...v, baseline: data.baselines.find((b) => b.id === v.baseline_id), run: data.baselineRuns.find((r) => r.id === v.run_id) });
        }
        if (seg.length === 1) return json(route, { baselines: empty ? [] : data.baselines });
        return json(route, data.baselines.find((b) => b.id === seg[1]) ?? data.baselines[0]);
      }
      default:
        return problem(route, 404, "Not Found");
    }
  });
}

export async function presetTheme(page: Page, theme: "dark" | "light") {
  await page.addInitScript((t) => {
    try {
      localStorage.setItem("cd-theme", t);
    } catch {
      // ignore
    }
  }, theme);
}
