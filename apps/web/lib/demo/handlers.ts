// Request handlers for the offline demo: the control-plane API's routes,
// answered from the synthetic fixtures and the in-tab demo state. Only
// paths under DEMO_API_BASE are handled; everything else passes through.
import { http, HttpResponse } from "msw";
import * as seed from "@/fixtures/demo-data";
import type { Baseline, BaselineValidation, CopilotApproval, CopilotEvidence, CopilotMessage, CopilotStatus, CopilotToolCall } from "@/lib/api";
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

// The demo's answers follow the layout of the API's composed answers: a
// cited summary line, then compact items (bold title, a status tag, one
// plain line, muted reference detail).

const short = (id: string) => id.slice(0, 8);
const score = (n: number | null) => (n === null ? "none" : String(Math.round(n * 10) / 10));
const sentence = (t: string) => (t ? t[0]!.toUpperCase() + t.slice(1).replace(/[.!?]?$/, ".") : "");

/** {"RunAsPPL":0} → "RunAsPPL: 0", never raw JSON. */
function readable(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "boolean") return v ? "yes" : "no";
  if (typeof v !== "object") return String(v);
  if (Array.isArray(v)) return v.map(readable).join(", ");
  return Object.entries(v as Record<string, unknown>)
    .map(([k, x]) => `${k.replaceAll("_", " ")}: ${readable(x)}`)
    .join(", ");
}

function assessmentLead(): { evidence: CopilotEvidence; text: string } {
  const c = latest.counts;
  const counts = [`${c.failed} failing`, `${c.passed} passing`];
  if (c.unknown) counts.push(`${c.unknown} unknown`);
  if (c.not_applicable) counts.push(`${c.not_applicable} not applicable`);
  const target = latest.twin_id ? `twin ${short(latest.twin_id)}` : `snapshot ${short(latest.snapshot_id)}`;
  return {
    evidence: {
      id: "E1",
      kind: "assessment",
      ref_id: latest.id,
      title: `Assessment ${short(latest.id)}`,
      detail: `score ${score(latest.score)}/100; ${c.passed} passed, ${c.failed} failed, ${c.unknown} unknown, ${c.not_applicable} not applicable`,
      link: `/assessments/${latest.id}`,
    },
    text: `**Score ${score(latest.score)}/100** · ${counts.join(", ")} [E1]\nAssessment ${short(latest.id)} of ${target} · ${latest.engine} engine ${latest.engine_version}`,
  };
}

function script(question: string): Script {
  const q = question.toLowerCase();

  if (/^(please )?run\b|\b(start|launch|emulate|scenario)\b/.test(q)) {
    return {
      intent: "propose_run",
      confidence: 0.93,
      tools: [{ name: "get_twin", args: { twin: seed.twins[0]!.id.slice(0, 8) }, ok: true, evidence: [], duration_ms: 6 }],
      evidence: [],
      text: "I can propose that run, but I can't start it. An approver has to review the tests below and confirm the authorised-use statement; the run then goes through the normal preflight.",
      proposeRun: true,
    };
  }
  if (/\b(score|change|changed|diff|compare)\b/.test(q)) {
    const before = seed.diff.before;
    const changes = seed.diff.changes.slice(0, 3);
    const n = (d: string) => seed.diff.changes.filter((c) => c.direction === d).length;
    const ev: CopilotEvidence[] = [
      {
        id: "E1",
        kind: "change",
        ref_id: `${before.id}..${latest.id}`,
        title: `Assessment ${short(before.id)} → ${short(latest.id)}`,
        detail: `score ${score(before.score)} → ${score(latest.score)}; ${n("regressed")} regressed, ${n("improved")} improved, ${n("changed")} other changes`,
        link: `/assessments/${latest.id}/diff?against=${before.id}`,
      },
      ...changes.map((c, i) => ({
        id: `E${i + 2}`,
        kind: "change",
        ref_id: c.control_id,
        title: `${c.control_id} ${c.title}: ${c.before} → ${c.after} (${c.direction})`,
        detail: `${c.severity} severity`,
        link: `/assessments/${latest.id}/diff?against=${before.id}`,
      })),
    ];
    const items = changes.map(
      (c, i) => `- **${c.title}** \`${c.direction}\` [E${i + 2}]\n  Went from ${c.before} to ${c.after}.\n  ${c.control_id} · ${c.severity} severity`,
    );
    return {
      intent: "compare_assessments",
      confidence: 0.91,
      tools: [{ name: "diff_assessments", args: { after: short(latest.id), before: short(before.id) }, ok: true, evidence: ev.map((e) => e.id), duration_ms: 11 }],
      evidence: ev,
      text:
        `**Score ${score(before.score)} → ${score(latest.score)}** · ${n("regressed")} regressed, ${n("improved")} improved, ${n("changed")} other change [E1]\n` +
        `Assessment ${short(before.id)} → ${short(latest.id)}\n\n### What changed\n${items.join("\n")}`,
    };
  }
  if (/\b(miss|missed|technique|detect|blocked|attack|attacks|fixes)\b/.test(q)) {
    const execs = runCred.executions.slice(0, 4);
    const outcomes = Object.entries(
      runCred.executions.reduce<Record<string, number>>((acc, e) => ({ ...acc, [e.outcome]: (acc[e.outcome] ?? 0) + 1 }), {}),
    )
      .map(([o, k]) => `${o} ${k}`)
      .join(", ");
    const ev: CopilotEvidence[] = [
      { id: "E1", kind: "run", ref_id: runCred.id, title: `Run ${short(runCred.id)}`, detail: `status ${runCred.status}; outcomes: ${outcomes}`, link: `/emulation/runs/${runCred.id}` },
      ...execs.map((e, i) => ({
        id: `E${i + 2}`,
        kind: "run",
        ref_id: `${runCred.id}/${e.test_guid}`,
        title: `${e.test_name} (${e.technique_id})`,
        detail: e.detail ? `${e.outcome}: ${e.detail}` : e.outcome,
        link: `/emulation/runs/${runCred.id}`,
      })),
    ];
    const items = execs.map((e, i) => {
      const why = sentence(e.detail.replace(new RegExp(`^${e.outcome}:\\s*`), ""));
      return `- **${e.test_name}** \`${e.outcome}\` [E${i + 2}]${why ? `\n  ${why}` : ""}\n  ATT&CK ${e.technique_id}`;
    });
    return {
      intent: "run_status",
      confidence: 0.9,
      tools: [{ name: "get_run", args: { run: short(runCred.id) }, ok: true, evidence: ev.map((e) => e.id), duration_ms: 9 }],
      evidence: ev,
      text:
        `**Run ${short(runCred.id)} ${runCred.status}** · ${runCred.executions.length} tests: ${outcomes} [E1]\n` +
        `credential-access on twin ${short(runCred.twin_id)}\n\n### Tests in this run\n${items.join("\n")}`,
    };
  }
  if (/\b(gap|gaps|priority|prioriti[sz]e|fix|worst|top)\b/.test(q)) {
    const lead = assessmentLead();
    const gaps = seed.gaps.gaps.slice(0, 3);
    const ev: CopilotEvidence[] = [
      lead.evidence,
      ...gaps.map((g, i) => ({
        id: `E${i + 2}`,
        kind: "gap",
        ref_id: g.control_id,
        title: `${g.control_id} ${g.title}`,
        detail: `priority ${g.priority}, ${g.severity} severity; ${g.reason}`,
        link: `/assessments/${latest.id}?control=${g.control_id}`,
      })),
    ];
    const items = gaps.map((g, i) => {
      const techs = g.techniques.map((t) => `${t.technique_id} (${t.evidence})`).join(", ");
      return `- **${g.title}** \`${g.severity}\` [E${i + 2}]\n  ${sentence(g.reason)}\n  ${g.control_id} · priority ${g.priority}${techs ? ` · ATT&CK ${techs}` : ""}`;
    });
    return {
      intent: "top_gaps",
      confidence: 0.97,
      tools: [{ name: "list_gaps", args: { assessment_id: short(latest.id) }, ok: true, evidence: ev.map((e) => e.id), duration_ms: 12 }],
      evidence: ev,
      text: `${lead.text}\n\n### Fix these first\n${items.join("\n")}\n\nPriority weighs severity, whether a twin showed the attack working, how common it is and exposure; untested gaps count less.`,
    };
  }
  if (/\b(posture|secure|security|safe|summary|summari[sz]e)\b/.test(q)) {
    const lead = assessmentLead();
    const weight = { high: 3, medium: 2, low: 1 } as const;
    const failing = (latest.findings ?? [])
      .filter((f) => f.status === "fail")
      .sort((a, b) => weight[b.severity] - weight[a.severity])
      .slice(0, 3);
    const ev: CopilotEvidence[] = [
      lead.evidence,
      ...failing.map((f, i) => ({
        id: `E${i + 2}`,
        kind: "finding",
        ref_id: `${latest.id}/${f.control_id}`,
        title: `${f.control_id} ${f.title}`,
        detail: `${f.status}, ${f.severity} severity; found: ${readable(f.observed)}`,
        link: `/assessments/${latest.id}?control=${f.control_id}`,
      })),
    ];
    const items = failing.map((f, i) => {
      const meta = [f.control_id, f.techniques.length ? `ATT&CK ${f.techniques.join(", ")}` : "", f.observed ? `found: ${readable(f.observed)}` : "", f.expected ? `expected: ${f.expected}` : ""]
        .filter(Boolean)
        .join(" · ");
      return `- **${f.title}** \`${f.severity}\` [E${i + 2}]\n  ${sentence(f.reason)}\n  ${meta}`;
    });
    return {
      intent: "posture_summary",
      confidence: 0.94,
      tools: [{ name: "list_findings", args: { assessment_id: short(latest.id), status: "fail", limit: "3" }, ok: true, evidence: ev.map((e) => e.id), duration_ms: 10 }],
      evidence: ev,
      text: `${lead.text}\n\n### Failing controls, most severe first\n${items.join("\n")}`,
    };
  }
  return {
    intent: "greeting_help",
    confidence: 0.62,
    tools: [],
    evidence: [],
    text: "This demo replays scripted answers over synthetic data. Try asking how secure your PC is, about your top gaps, why the score changed, which attacks got through in the last run, or ask me to run the credential access scenario.",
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
      if (seg[2] === "remediation") {
        if (url.searchParams.get("only") !== "proven") return json(seed.remediation);
        const keep = (f: (typeof seed.remediation.automated)[number]) => f.proof === "attack" || f.proof === "twin";
        return json({ ...seed.remediation, automated: seed.remediation.automated.filter(keep), skipped: seed.remediation.automated.filter((f) => !keep(f)) });
      }
      if (seg[2] === "remediation.ps1" || seg[2] === "report") {
        return new HttpResponse(null, { status: 422, statusText: "Downloads are off in the demo" });
      }
      if (seg[2] === "diff") {
        // The newest scan shows drift; every other pair, the re-test story.
        const body = a.id === seed.driftDiff.after.id ? seed.driftDiff : seed.diff;
        const before = seed.assessments.find((x) => x.id === url.searchParams.get("against")) ?? body.before;
        return json({ ...body, after: a, before });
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
      if (seg[2] === "detections") return json(seed.demoDetections(run));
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

// ---- Test a baseline (docs/adr/0028-baseline-validation.md) ----------------
// Proposed baselines live in this tab only. Uploads and test runs need a
// real install: the demo shows two finished tests instead.

const demoBaselines: Baseline[] = structuredClone(seed.baselines);

async function baselineRoute(request: Request): Promise<Response | null> {
  const url = new URL(request.url);
  const seg = url.pathname.slice(`${DEMO_API_BASE}/api/v1`.length).split("/").filter(Boolean);
  const method = request.method;

  // A baseline test's attack run opens like any other run.
  if (seg[0] === "runs" && seg.length === 2 && method === "GET") {
    const run = seed.baselineRuns.find((r) => r.id === seg[1]);
    return run ? json(run) : null;
  }
  if (seg[0] !== "baselines") return null;

  if (seg[1] === "templates") return json(seed.baselineTemplates);
  if (seg[1] === "regression-pack" && method === "GET") {
    const report = seed.baselineValidations[0]?.report;
    return json({ twin_id: url.searchParams.get("twin_id") ?? "", test_guids: report?.regression_tests ?? [], proven: report?.proven ?? [] });
  }
  if (seg[1] === "validations") {
    const withName = (v: BaselineValidation) => ({ ...v, baseline_name: demoBaselines.find((b) => b.id === v.baseline_id)?.name ?? "" });
    if (seg.length === 2) return json({ validations: seed.baselineValidations.map(withName) });
    const v = seed.baselineValidations.find((x) => x.run_id === seg[2]);
    if (!v) return problem(404, "Not Found");
    return json({ ...v, baseline: demoBaselines.find((b) => b.id === v.baseline_id), run: seed.baselineRuns.find((r) => r.id === v.run_id) });
  }
  if (seg.length === 1 && method === "GET") return json({ baselines: demoBaselines });
  if (seg.length === 1 && method === "POST") {
    const body = await readJson<{ source?: string; name?: string; control_ids?: string[] }>(request);
    if (body.source !== "templates") return problem(422, NOT_IN_DEMO, "Uploaded baselines need a real install: the demo doesn't read files.");
    const name = body.name?.trim() ?? "";
    if (!name) return problem(400, "invalid baseline", "a name is required");
    const ids = new Set(body.control_ids ?? []);
    if (ids.size === 0) return problem(400, "invalid baseline", "pick at least one fix");
    const known = seed.baselines.flatMap((b) => (b.source === "upload" ? b.items.filter((it) => it.setting.value !== "0") : b.items));
    const items = [...ids].flatMap((c) => known.filter((it) => it.controls.includes(c)).slice(0, 1).map((it) => ({ ...it, origin: c })));
    const created: Baseline = {
      ...seed.baselines[1]!,
      id: crypto.randomUUID(),
      name,
      description: `CyberDitto's reviewed fixes for ${ids.size} checks.`,
      items,
      created_at: new Date().toISOString(),
    };
    demoBaselines.unshift(created);
    return json(created, 201);
  }
  const b = demoBaselines.find((x) => x.id === seg[1]);
  if (!b) return problem(404, "Not Found");
  if (seg.length === 2) return json(b);
  if (seg[2] === "approve" && method === "POST") {
    if (b.status !== "pending_approval") return problem(409, "the baseline is not waiting for approval");
    b.status = "approved";
    b.approved_by = seed.me.user_id;
    b.approved_at = new Date().toISOString();
    return json(b);
  }
  if (seg[2] === "validations" && method === "POST") {
    return problem(422, NOT_IN_DEMO, "Testing a baseline needs a real twin. The finished tests below show what the result looks like.");
  }
  return problem(404, "Not Found");
}

export const handlers = [http.all(`${DEMO_API_BASE}/api/v1/*`, async ({ request }) => (await baselineRoute(request)) ?? route(request))];

// ---- Continuous validation (docs/adr/0026) ---------------------------------
// Scan schedules, proven fixes and standing authorisations. Kept in memory
// for the tab: a schedule can be changed or paused, an authorisation
// revoked; signing one needs a real install (a password and an approver).
const continuousBase = `${DEMO_API_BASE}/api/v1`;
let demoSchedule = structuredClone(seed.scanSchedule);
let demoAuths = structuredClone(seed.standingAuthorisations);
const isDemoMachine = (assetId: string) => assetId === seed.assets[0]!.id;

handlers.unshift(
  http.get(`${continuousBase}/assets/:id/scan-schedule`, ({ params }) =>
    json(isDemoMachine(String(params.id)) ? demoSchedule : seed.uploadOnlySchedule),
  ),
  http.put(`${continuousBase}/assets/:id/scan-schedule`, async ({ params, request }) => {
    if (!isDemoMachine(String(params.id))) return problem(409, "Conflict", seed.uploadOnlySchedule.reason);
    const body = (await request.json()) as { cadence: "daily" | "weekly"; weekday: number | null; time: string; timezone: string; enabled: boolean };
    const base = demoSchedule.schedule ?? seed.scanSchedule.schedule!;
    demoSchedule = { ...demoSchedule, schedule: { ...base, ...body, weekday: body.cadence === "weekly" ? body.weekday : null, updated_at: new Date().toISOString() } };
    return json(demoSchedule.schedule);
  }),
  http.delete(`${continuousBase}/assets/:id/scan-schedule`, () => {
    demoSchedule = { ...demoSchedule, schedule: null };
    return new HttpResponse(null, { status: 204 });
  }),
  http.get(`${continuousBase}/assets/:id/proven-fixes`, ({ params }) =>
    json(isDemoMachine(String(params.id)) ? seed.provenFixes : { fixes: [], twins: [] }),
  ),
  http.get(`${continuousBase}/standing-authorisations`, ({ request }) => {
    const assetId = new URL(request.url).searchParams.get("asset_id");
    return json({ ...demoAuths, authorisations: demoAuths.authorisations.filter((a) => !assetId || a.asset_id === assetId) });
  }),
  http.post(`${continuousBase}/standing-authorisations`, () =>
    problem(422, NOT_IN_DEMO, "Signing a standing authorisation needs a real install: it checks your password and that you are an approver."),
  ),
  http.post(`${continuousBase}/standing-authorisations/:id/revoke`, ({ params }) => {
    const now = new Date().toISOString();
    demoAuths = {
      ...demoAuths,
      authorisations: demoAuths.authorisations.map((a) => (a.id === params.id ? { ...a, active: false, revoked_at: now, revoked_by: seed.me.user_id } : a)),
    };
    const a = demoAuths.authorisations.find((x) => x.id === params.id);
    return a ? json(a) : problem(404, "Not Found");
  }),
);
