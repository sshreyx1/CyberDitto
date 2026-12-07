"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import {
  api,
  ApiError,
  type CopilotApproval,
  type CopilotEvidence,
  type CopilotIntentEvent,
  type CopilotMessage,
  type CopilotPageContext,
  type CopilotToolCall,
} from "@/lib/api";
import { ApprovalCard } from "./approval-card";
import { EvidenceList, MessageContent } from "./message-content";

interface Pending {
  question: string;
  intent: CopilotIntentEvent | null;
  tools: CopilotToolCall[];
  evidence: CopilotEvidence[];
  text: string;
}

function IntentBadge({ intent, confidence }: { intent: string; confidence: number }) {
  if (!intent) return null;
  return (
    <span className="rounded bg-white/5 px-1.5 py-0.5 font-mono text-[11px] text-zinc-400">
      {intent} · {Math.round(confidence * 100)}%
    </span>
  );
}

function ToolTrace({ tools }: { tools: CopilotToolCall[] }) {
  if (tools.length === 0) return null;
  return (
    <details className="text-xs text-zinc-500">
      <summary className="cursor-pointer select-none hover:text-zinc-300">
        {tools.length} tool call{tools.length === 1 ? "" : "s"} (read-only)
      </summary>
      <ul className="mt-1 space-y-0.5 font-mono">
        {tools.map((t, i) => (
          <li key={i}>
            <span className={t.ok ? "text-emerald-400" : "text-rose-400"}>{t.ok ? "ok" : "err"}</span> {t.name}(
            {Object.entries(t.args ?? {})
              .map(([k, v]) => `${k}=${v}`)
              .join(", ")}
            ) {t.duration_ms}ms{t.evidence?.length ? ` → ${t.evidence.join(", ")}` : ""}
            {t.error ? ` (${t.error})` : ""}
          </li>
        ))}
      </ul>
    </details>
  );
}

function AssistantMessage({ m }: { m: CopilotMessage }) {
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-2">
        <IntentBadge intent={m.intent} confidence={m.confidence} />
        {m.meta.narrator && (
          <span className="text-[11px] text-zinc-500">
            {m.meta.narrator === "llm" ? `written by ${m.model}` : `${m.meta.narrator} answer`}
            {m.meta.fallback_reason ? ` (${m.meta.fallback_reason})` : ""}
          </span>
        )}
      </div>
      <MessageContent text={m.content} evidence={m.evidence} />
      <ToolTrace tools={m.tool_trace} />
      {m.evidence.length > 0 && (
        <details className="text-xs text-zinc-500">
          <summary className="cursor-pointer select-none hover:text-zinc-300">Evidence ({m.evidence.length})</summary>
          <div className="mt-1">
            <EvidenceList evidence={m.evidence} />
          </div>
        </details>
      )}
    </div>
  );
}

// The conversation view. With no threadId it starts a new thread on the
// first message and reports it through onThread.
export function CopilotChat({
  threadId,
  context,
  canApprove,
  onThread,
}: {
  threadId?: string;
  context?: CopilotPageContext;
  canApprove: boolean;
  onThread?: (id: string) => void;
}) {
  const [thread, setThread] = useState<string | undefined>(threadId);
  const [messages, setMessages] = useState<CopilotMessage[]>([]);
  const [approvals, setApprovals] = useState<Record<string, CopilotApproval>>({});
  const [pending, setPending] = useState<Pending | null>(null);
  const [input, setInput] = useState("");
  const [error, setError] = useState<string | null>(null);
  const abort = useRef<AbortController | null>(null);
  const bottom = useRef<HTMLDivElement | null>(null);

  const load = useCallback(async (id: string) => {
    try {
      const v = await api.getCopilotThread(id);
      setMessages(v.messages);
      setApprovals(Object.fromEntries(v.approvals.map((a) => [a.message_id, a])));
    } catch {
      setError("Could not load the conversation.");
    }
  }, []);

  // A thread this component just created is already on screen; only a
  // different thread chosen by the parent is (re)loaded.
  const current = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (threadId === current.current) return;
    current.current = threadId;
    setThread(threadId);
    setMessages([]);
    setApprovals({});
    setError(null);
    if (threadId) load(threadId);
  }, [threadId, load]);

  useEffect(() => {
    bottom.current?.scrollIntoView({ block: "end" });
  }, [messages, pending]);

  useEffect(() => () => abort.current?.abort(), []);

  async function send(e: React.FormEvent) {
    e.preventDefault();
    const question = input.trim();
    if (!question || pending) return;
    setError(null);
    setInput("");
    setPending({ question, intent: null, tools: [], evidence: [], text: "" });
    const ctrl = new AbortController();
    abort.current = ctrl;
    try {
      let id = thread;
      if (!id) {
        const t = await api.createCopilotThread(question.slice(0, 80));
        id = t.id;
        current.current = id;
        setThread(id);
        onThread?.(id);
      }
      await api.sendCopilotMessage(
        id,
        question,
        context ?? {},
        (ev) => {
          switch (ev.type) {
            case "intent":
              setPending((p) => p && { ...p, intent: ev.data });
              break;
            case "tool":
              setPending((p) => p && { ...p, tools: [...p.tools, ev.data] });
              break;
            case "evidence":
              setPending((p) => p && { ...p, evidence: ev.data });
              break;
            case "token":
              setPending((p) => p && { ...p, text: p.text + ev.data.text });
              break;
            case "reset":
              setPending((p) => p && { ...p, text: "" });
              break;
            case "done":
              setMessages((ms) => [...ms, ev.data.user_message, ev.data.message]);
              if (ev.data.approval) {
                const a = ev.data.approval;
                setApprovals((as) => ({ ...as, [a.message_id]: a }));
              }
              setPending(null);
              break;
            case "error":
              setError(ev.data.message);
              break;
          }
        },
        ctrl.signal,
      );
    } catch (err) {
      if (!ctrl.signal.aborted) {
        setError(err instanceof ApiError ? err.detail || err.message : "The Copilot could not answer.");
        setInput(question);
      }
    } finally {
      setPending(null);
    }
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="min-h-0 flex-1 space-y-4 overflow-y-auto pr-1">
        {messages.length === 0 && !pending && (
          <p className="text-sm text-zinc-500">
            Ask about your posture, top gaps, a finding, why a score changed, remediation, twins, runs or ATT&CK
            techniques. Answers cite your own records; run requests need an approver.
          </p>
        )}
        {messages.map((m) =>
          m.role === "user" ? (
            <div key={m.id} className="ml-8 rounded-lg bg-white/5 px-3 py-2 text-sm">
              {m.content}
            </div>
          ) : (
            <div key={m.id} className="space-y-2">
              <AssistantMessage m={m} />
              {approvals[m.id] && (
                <ApprovalCard
                  approval={approvals[m.id]!}
                  canApprove={canApprove}
                  onChange={(a) => setApprovals((as) => ({ ...as, [a.message_id]: a }))}
                />
              )}
            </div>
          ),
        )}
        {pending && (
          <>
            <div className="ml-8 rounded-lg bg-white/5 px-3 py-2 text-sm">{pending.question}</div>
            <div className="space-y-2">
              {pending.intent && <IntentBadge intent={pending.intent.intent} confidence={pending.intent.confidence} />}
              {pending.text ? (
                <MessageContent text={pending.text} evidence={pending.evidence} />
              ) : (
                <p className="text-sm text-zinc-500">{pending.tools.length ? "Writing the answer..." : "Thinking..."}</p>
              )}
              <ToolTrace tools={pending.tools} />
            </div>
          </>
        )}
        <div ref={bottom} />
      </div>
      {error && <p className="mt-2 text-xs text-rose-400">{error}</p>}
      <form onSubmit={send} className="mt-3 flex gap-2">
        <input
          value={input}
          onChange={(e) => setInput(e.target.value)}
          maxLength={2000}
          placeholder="Ask the Copilot..."
          className="flex-1 rounded-md border border-white/10 bg-transparent px-3 py-2 text-sm outline-none focus:border-white/30"
        />
        <button
          type="submit"
          disabled={!!pending || !input.trim()}
          className="rounded-md bg-white/10 px-4 py-2 text-sm hover:bg-white/15 disabled:opacity-50"
        >
          Send
        </button>
      </form>
    </div>
  );
}
