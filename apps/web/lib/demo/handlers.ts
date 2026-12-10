// Request handlers for the offline demo: the control-plane API's routes,
// answered from the synthetic fixtures and the in-tab demo state. Only
// paths under DEMO_API_BASE are handled; everything else passes through.
import { http, HttpResponse } from "msw";
import * as seed from "@/fixtures/demo-data";
import type { CopilotApproval, CopilotEvidence, CopilotMessage, CopilotStatus, CopilotToolCall } from "@/lib/api";
import { DEMO_API_BASE } from "./mode";
import { buildEvents, currentTwin, demoState, saveDemoState, startDemoRun, type DemoTwin } from "./store";

const json = (body: unknown, status = 200) => HttpResponse.json(body as never, { status });
const problem = (status: number, title: string, detail = "") =>
  HttpResponse.json({ title, detail } as never, { status, headers: { "Content-Type": "application/problem+json" } });

const NOT_IN_DEMO = "Not available in the demo";

const copilotStatus: CopilotStatus = {
  enabled: true,
  provider: "local",
  model: "",
  llm_reachable: false,
  llm_detail: "demo: answers are scripted from the synthetic data",
  narrator: "template",
  intent_model_verified: true,
  daily_token_budget: 0,
  tokens_used_today: 0,
};

async function readJson<T>(request: Request): Promise<T> {
  try {
    return (await request.json()) as T;
  } catch {
    return {} as T;
  }
}

// ---- Copilot -------------------------------------------------------------

interface Script {
  intent: string;
  confidence: number;
  tools: CopilotToolCall[];
  evidence: CopilotEvidence[];
  text: string;
  proposeRun?: boolean;
}

const latest = seed.latestAssessment;
const runCred = seed.runs.find((r) => r.scenario_id === "credential-access")!;

function script(question: string): Script {
  const q = question.toLowerCase();
  const gapEvidence: CopilotEvidence[] = seed.gaps.gaps.slice(0, 3).map((g, i) => ({
    id: `E${i + 1}`,
    kind: "gap",
    ref_id: g.control_id,
    title: g.title,
    detail: `priority ${g.priority}, ${g.severity} severity`,
    link: `/assessments/${latest.id}`,
  }));

  if (/\b(run|start|launch|emulate|scenario)\b/.test(q)) {
    return {
      intent: "propose_run",
      confidence: 0.93,
      tools: [{ name: "get_twin", args: { twin: seed.twins[0]!.id.slice(0, 8) }, ok: true, evidence: [], duration_ms: 6 }],
      evidence: [],
      text: "I can propose that run, but I can't start it. An approver has to review the tests below and confirm the authorised-use statement; the run then goes through the normal preflight.",
      proposeRun: true,
    };
  }
  if (/\b(score|posture|change|changed|diff|compare)\b/.test(q)) {
    const ev: CopilotEvidence[] = [
      { id: "E1", kind: "assessment", ref_id: latest.id, title: "Latest assessment", detail: `score ${latest.score}`, link: `/assessments/${latest.id}` },
      ...seed.diff.changes.slice(0, 2).map((c, i) => ({
        id: `E${i + 2}`,
        kind: "change",
        ref_id: c.control_id,
        title: c.title,
        detail: `${c.before} → ${c.after}`,
        link: `/assessments/${latest.id}/diff?against=${seed.diff.before.id}`,
      })),
    ];
    return {
      intent: "explain_score",
      confidence: 0.91,
      tools: [{ name: "diff_assessments", args: { after: latest.id.slice(0, 8), before: seed.diff.before.id.slice(0, 8) }, ok: true, evidence: ["E1", "E2", "E3"], duration_ms: 11 }],
      evidence: ev,
      text: `The posture score is ${latest.score} [E1], up from ${seed.diff.before.score}. Script block logging regressed from pass to fail [E2], while Defender real-time protection now passes [E3].`,
    };
  }
  if (/\b(miss|missed|technique|detect|blocked|attack)\b/.test(q)) {
    const ev: CopilotEvidence[] = runCred.executions
      .filter((e) => e.outcome === "missed")
      .map((e, i) => ({ id: `E${i + 1}`, kind: "execution", ref_id: e.technique_id, title: e.test_name, detail: `${e.technique_id} missed`, link: `/emulation/runs/${runCred.id}` }));
    return {
      intent: "run_status",
      confidence: 0.9,
      tools: [{ name: "get_run", args: { run: runCred.id.slice(0, 8) }, ok: true, evidence: ev.map((e) => e.id), duration_ms: 9 }],
      evidence: ev,
      text: `The credential-access run missed ${ev.length} tests: the LSASS dump [E1] and the UAC auto-elevation hijack [E2]. Neither was prevented, and the twin recorded no telemetry for them.`,
    };
  }
  if (/\b(gap|gaps|priority|prioriti[sz]e|fix|worst|top)\b/.test(q)) {
    return {
      intent: "top_gaps",
      confidence: 0.97,
      tools: [{ name: "get_gaps", args: { assessment: "latest" }, ok: true, evidence: gapEvidence.map((e) => e.id), duration_ms: 12 }],
      evidence: gapEvidence,
      text: "Your highest-priority gap is LSA protection being off [E1]: a credential-access test against the twin dumped LSASS without being blocked. Next are User Account Control [E2] and the public firewall profile [E3].",
    };
  }
  return {
    intent: "greeting_help",
    confidence: 0.62,
    tools: [],
    evidence: [],
    text: "This demo replays scripted answers over synthetic data. Try asking about your top gaps, why the score changed, which techniques the last run missed, or ask me to run the credential access scenario.",
  };
}

function sseFrame(type: string, data: unknown): string {
  return `event: ${type}\ndata: ${JSON.stringify(data)}\n\n`;
}

function copilotTurn(threadId: string, content: string): Response {
  const s = demoState();
  const sc = script(content);
  const now = new Date().toISOString();
  const base = {
    thread_id: threadId,
    model: "",
    prompt_tokens: 0,
    completion_tokens: 0,
    created_at: now,
  };
  const userMessage: CopilotMessage = {
    ...base,
    id: crypto.randomUUID(),
    role: "user",
    content,
    intent: "",
    confidence: 0,
    evidence: [],
    tool_trace: [],
    meta: { narrator: "" },
  };
  const message: CopilotMessage = {
    ...base,
    id: crypto.randomUUID(),
    role: "assistant",
    content: sc.text,
    intent: sc.intent,
    confidence: sc.confidence,
    evidence: sc.evidence,
    tool_trace: sc.tools,
    meta: { narrator: "scripted demo" },
  };
  let approval: CopilotApproval | null = null;
  if (sc.proposeRun) {
    const template = seed.copilotApprovals[0]!;
    approval = {
      ...structuredClone(template),
      id: crypto.randomUUID(),
      thread_id: threadId,
      message_id: message.id,
      status: "pending",
      created_at: now,
      proposal: {
        ...structuredClone(template.proposal),
        tests: seed.catalog.tests
          .filter((t) => seed.catalog.scenarios.find((x) => x.id === "credential-access")!.test_guids.includes(t.guid))
          .map((t) => ({ guid: t.guid, name: t.name, technique_id: t.technique_id, risk_tier: t.risk_tier, executor: t.executor, command: t.command })),
      },
    };
  }
  (s.messages[threadId] ??= []).push(userMessage, message);
  if (approval) (s.approvals[threadId] ??= []).push(approval);
  const thread = s.threads.find((t) => t.id === threadId);
  if (thread) thread.updated_at = now;
  saveDemoState();

  const encoder = new TextEncoder();
  const words = sc.text.split(/(?<= )/);
  const stream = new ReadableStream<Uint8Array>({
    async start(controller) {
      const send = (type: string, data: unknown) => controller.enqueue(encoder.encode(sseFrame(type, data)));
      const pause = (ms: number) => new Promise((r) => setTimeout(r, ms));
      send("intent", { intent: sc.intent, confidence: sc.confidence, clarify: false, rule: "", predicted: sc.intent, alternatives: null });
      for (const t of sc.tools) {
        await pause(120);
        send("tool", t);
      }
      send("evidence", sc.evidence);
      for (const w of words) {
        await pause(18);
        send("token", { text: w });
      }
      send("done", { user_message: userMessage, message, approval });
      controller.close();
    },
  });
  return new HttpResponse(stream, { headers: { "Content-Type": "text/event-stream" } });
}

// ---- router --------------------------------------------------------------

async function route(request: Request): Promise<Response> {
  const url = new URL(request.url);
  const path = url.pathname.slice(`${DEMO_API_BASE}/api/v1`.length);
  const seg = path.split("/").filter(Boolean);
  const method = request.method;
  const s = demoState();

  // auth
  if (path === "/auth/setup-status") return json({ initialized: true });
  if (path === "/me") return json(seed.me);
  if (path === "/me/password") return problem(422, NOT_IN_DEMO, "The demo account's password can't be changed.");
  // Passkeys need a real server to verify the authenticator: none here.
  if (path === "/me/passkeys" && method === "GET") return json({ passkeys: [] });
  if (path.startsWith("/me/passkeys")) return problem(422, NOT_IN_DEMO, "Passkeys need a real install: the demo can't register one.");
  if (path.startsWith("/auth/passkey/")) return problem(422, NOT_IN_DEMO, "Passkeys need a real install: the demo signs you in without one.");
  if (path === "/auth/login" && method === "POST") return json({ user_id: seed.me.user_id, email: seed.me.email, role: seed.me.role });
  if (path === "/auth/logout" && method === "POST") return new HttpResponse(null, { status: 204 });
  if (path === "/auth/setup") return problem(409, NOT_IN_DEMO, "The demo workspace is already set up.");

  switch (seg[0]) {
    case "assets": {
      if (seg.length === 1 && method === "POST") {
        const { name } = await readJson<{ name?: string }>(request);
        if (!name?.trim()) return problem(422, "Name is required");
        const now = new Date().toISOString();
        const asset = { id: crypto.randomUUID(), workspace_id: seed.me.workspace_id, name: name.trim(), created_at: now, updated_at: now };
        s.assets.unshift(asset);
        saveDemoState();
        return json(asset, 201);
      }
      if (seg.length === 1) return json({ assets: s.assets });
      const asset = s.assets.find((a) => a.id === seg[1]);
      if (!asset) return problem(404, "Not Found");
      if (seg.length === 2 && method === "PATCH") {
        const { name } = await readJson<{ name?: string }>(request);
        if (!name?.trim() || name.trim().length > 200) return problem(400, "invalid asset name", "Give the machine a name of 1 to 200 characters.");
        asset.name = name.trim();
        asset.updated_at = new Date().toISOString();
        saveDemoState();
        return json(asset);
      }
      if (seg.length === 5 && seg[2] === "snapshots" && seg[4] === "trust-key" && method === "POST") {
        const snap = (s.snapshots[asset.id] ?? []).find((x) => x.id === seg[3]);
        if (!snap) return problem(404, "Not Found");
        if (snap.signature !== "key_changed") return problem(409, "key already trusted", "This snapshot was signed by the key the machine already trusts.");
        for (const x of s.snapshots[asset.id] ?? []) if (x.signature === "key_changed") x.signature = "verified";
        saveDemoState();
        return new Response(null, { status: 204 });
      }
      if (seg.length === 2 && method === "DELETE") {
        const snaps = new Set((s.snapshots[asset.id] ?? []).map((x) => x.id));
        if (s.twins.some((t) => snaps.has(t.snapshot_id) && t.state !== "destroyed")) {
          return problem(409, "machine has twins", "Destroy this machine's twins first, so no VM is left running in the lab.");
        }
        s.assets = s.assets.filter((x) => x.id !== asset.id);
        delete s.snapshots[asset.id];
        saveDemoState();
        return new Response(null, { status: 204 });
      }
      if (seg[2] === "snapshots" && method === "POST") {
        return problem(422, "Uploads are off in the demo", "The demo runs only on synthetic snapshots. Run CyberDitto locally to upload a real collector file.");
      }
      if (seg[2] === "snapshots") return json({ snapshots: s.snapshots[asset.id] ?? [] });
      if (seg[2] === "assessments") return json({ assessments: asset.id === seed.assets[0]!.id ? seed.assessments : [] });
      return json(asset);
    }
    case "assessments": {
      if (seg.length === 1 && method === "POST") {
        return problem(422, "Assessments are precomputed in the demo", "The demo ships with synthetic assessments only. A local install assesses real snapshots and twins.");
      }
      if (seg.length === 1) return json({ assessments: seed.assessments });
      const a = seed.assessments.find((x) => x.id === seg[1]);
      if (!a) return problem(404, "Not Found");
      if (seg[2] === "gaps") return json({ ...seed.gaps, assessment_id: a.id, snapshot_id: a.snapshot_id });
      if (seg[2] === "remediation") return json(seed.remediation);
      if (seg[2] === "remediation.ps1" || seg[2] === "report") {
        return new HttpResponse(null, { status: 422, statusText: "Downloads are off in the demo" });
      }
      if (seg[2] === "diff") {
        const before = seed.assessments.find((x) => x.id === url.searchParams.get("against")) ?? seed.diff.before;
        return json({ ...seed.diff, after: a, before });
      }
      return json({ ...a, findings: seed.findings });
    }
    case "attack":
      return json(seed.catalog);
    case "runs": {
      if (seg.length === 1 && method === "POST") {
        const body = await readJson<Parameters<typeof startDemoRun>[0]>(request);
        // One twin runs one run at a time, as the API enforces.
        if (s.runs.some((r) => r.twin_id === body.twin_id && r.status === "running")) {
          return problem(409, "twin busy", "another run is already using this twin; start this one when it finishes");
        }
        const run = startDemoRun(body);
        return json(run, run.status === "preflight_failed" ? 422 : 201);
      }
      if (seg.length === 1) return json({ runs: s.runs });
      const run = s.runs.find((r) => r.id === seg[1]);
      if (!run) return problem(404, "Not Found");
      if (seg[2] === "abort" && method === "POST") {
        if (run.status === "running") {
          const done = new Set(run.executions.map((e) => e.test_guid));
          const now = new Date().toISOString();
          run.status = "aborted";
          run.detail = "Aborted: the twin was reverted to its clean snapshot.";
          run.finished_at = now;
          for (const guid of run.test_guids.filter((g) => !done.has(g))) {
            const t = seed.catalog.tests.find((x) => x.guid === guid);
            if (t) {
              run.executions.push({ test_guid: guid, technique_id: t.technique_id, test_name: t.name, risk_tier: t.risk_tier, outcome: "skipped", detail: "run aborted", evidence: null, started_at: now, finished_at: now });
            }
          }
          saveDemoState();
        }
        return json(run);
      }
      return json(run);
    }
    case "twins": {
      if (seg.length === 1 && method === "POST") {
        const { snapshot_id } = await readJson<{ snapshot_id?: string }>(request);
        const known = Object.values(s.snapshots).flat().some((x) => x.id === snapshot_id);
        if (!snapshot_id || !known) return problem(422, "Unknown snapshot");
        const now = new Date().toISOString();
        const twin: DemoTwin = {
          id: crypto.randomUUID(),
          workspace_id: seed.me.workspace_id,
          snapshot_id,
          name: `Demo twin ${s.twins.length + 1}`,
          provider: "fake",
          state: "requested",
          fidelity_score: null,
          fidelity_report: null,
          created_at: now,
          updated_at: now,
          build_started_ms: Date.now(),
        };
        s.twins.unshift(twin);
        saveDemoState();
        return json(currentTwin(twin), 201);
      }
      if (seg.length === 1) return json({ twins: s.twins.map(currentTwin) });
      const twin = s.twins.find((t) => t.id === seg[1]);
      if (!twin) return problem(404, "Not Found");
      if (seg[2] === "events") {
        const body = buildEvents(twin)
          .map((e) => `id: ${e.sequence}\ndata: ${JSON.stringify(e)}\n\n`)
          .join("");
        return new HttpResponse(body, { headers: { "Content-Type": "text/event-stream" } });
      }
      if (method === "POST" && seg[2]) {
        const cur = currentTwin(twin).state;
        const next: Record<string, { from: string[]; to: DemoTwin["state"] }> = {
          start: { from: ["ready", "stopped"], to: "running" },
          stop: { from: ["running"], to: "stopped" },
          destroy: { from: ["ready", "running", "stopped", "failed", "requested", "imaging", "provisioning", "applying", "verifying"], to: "destroyed" },
        };
        const step = next[seg[2]];
        if (!step || !step.from.includes(cur)) return problem(409, `Cannot ${seg[2]} a twin that is ${cur}`);
        twin.state = step.to;
        delete twin.build_started_ms;
        twin.updated_at = new Date().toISOString();
        saveDemoState();
        return json(twin);
      }
      return json(currentTwin(twin));
    }
    case "copilot": {
      if (seg[1] === "status") return json(copilotStatus);
      if (seg[1] === "threads" && seg.length === 2 && method === "POST") {
        const { title } = await readJson<{ title?: string }>(request);
        const now = new Date().toISOString();
        const thread = { id: crypto.randomUUID(), title: title || "New conversation", created_at: now, updated_at: now };
        s.threads.unshift(thread);
        saveDemoState();
        return json(thread, 201);
      }
      if (seg[1] === "threads" && seg.length === 2) return json({ threads: s.threads });
      if (seg[1] === "threads") {
        const thread = s.threads.find((t) => t.id === seg[2]);
        if (!thread) return problem(404, "Not Found");
        if (seg[3] === "messages" && method === "POST") {
          const { content } = await readJson<{ content?: string }>(request);
          return copilotTurn(thread.id, content ?? "");
        }
        return json({ thread, messages: s.messages[thread.id] ?? [], approvals: s.approvals[thread.id] ?? [] });
      }
      if (seg[1] === "approvals" && seg[2] && method === "POST") {
        const approval = Object.values(s.approvals).flat().find((a) => a.id === seg[2]);
        if (!approval) return problem(404, "Not Found");
        if (approval.status !== "pending") return problem(409, "This proposal was already decided");
        const now = new Date().toISOString();
        approval.decided_by = seed.me.user_id;
        approval.decided_at = now;
        if (seg[3] === "deny") {
          const { note } = await readJson<{ note?: string }>(request);
          approval.status = "denied";
          approval.note = note ?? "";
          saveDemoState();
          return json({ approval });
        }
        const run = startDemoRun({
          twin_id: approval.proposal.twin_id,
          scenario_id: approval.proposal.scenario_id,
          authorisation_acknowledged: true,
        });
        approval.status = "approved";
        approval.run_id = run.id;
        saveDemoState();
        return json({ approval, run });
      }
      return problem(404, "Not Found");
    }
    case "tokens":
      if (method === "GET") return json({ tokens: [] });
      return problem(422, NOT_IN_DEMO, "API tokens can't be created in the demo.");
    case "members":
      if (method !== "GET") return problem(422, NOT_IN_DEMO, "Members can't be changed in the demo.");
      return json({
        members: [
          { user_id: seed.me.user_id, email: seed.me.email, role: seed.me.role, approver: seed.me.approver, joined_at: "2026-11-01T09:00:00Z", you: true },
          { user_id: "00000000-0000-4000-8000-0000000000a2", email: "analyst@example.test", role: "analyst", approver: true, joined_at: "2026-11-20T09:00:00Z", you: false },
          { user_id: "00000000-0000-4000-8000-0000000000a3", email: "auditor@example.test", role: "viewer", approver: false, joined_at: "2026-12-02T09:00:00Z", you: false },
        ],
        invites: [],
      });
    case "invites":
      return problem(422, NOT_IN_DEMO, "Invites need a real install: the demo has no other accounts to join.");
    case "scan":
      return json({ local_scan: false, local_scan_reason: "the demo can't scan your PC", collector_available: false });
    case "scans":
      return json({ scans: [] });
    default:
      return problem(404, "Not Found");
  }
}

export const handlers = [http.all(`${DEMO_API_BASE}/api/v1/*`, ({ request }) => route(request))];
