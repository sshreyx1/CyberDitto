"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { ArrowUp, ChevronRight, CircleCheck, CircleX, Square } from "lucide-react";
import { Badge, cn, IconButton, Tooltip } from "@cyberditto/ui";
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

const SUGGESTIONS = [
  "What are my top gaps right now?",
  "Why did my score change since the last assessment?",
  "Which techniques did the last run miss?",
  "How do I fix the highest-priority finding?",
];

const INTENT_LABEL: Record<string, string> = {
  posture_summary: "Posture",
  top_gaps: "Top gaps",
  explain_finding: "Finding",
  explain_score: "Score",
  compare_assessments: "Comparison",
  remediation_help: "Remediation",
  run_status: "Runs",
  technique_info: "ATT&CK",
  twin_status: "Twins",
  catalog_search: "Catalog",
  propose_run: "Run proposal",
  greeting_help: "Help",
  unsafe_request: "Refused",
  out_of_scope: "Out of scope",
};

function intentLabel(intent: string): string {
  return INTENT_LABEL[intent] ?? intent.replaceAll("_", " ");
}

function Disclosure({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <details className="group">
      <summary className="inline-flex cursor-pointer list-none items-center gap-1 rounded text-xs text-subtle hover:text-fg [&::-webkit-details-marker]:hidden">
        <ChevronRight className="size-3 transition-transform duration-100 group-open:rotate-90" aria-hidden />
        {label}
      </summary>
      <div className="mt-1.5">{children}</div>
    </details>
  );
}

function ToolTrace({ tools }: { tools: CopilotToolCall[] }) {
  if (tools.length === 0) return null;
  return (
    <Disclosure label={`${tools.length} read-only lookup${tools.length === 1 ? "" : "s"}`}>
      <ul className="space-y-1 rounded-md border border-line bg-inset p-2 font-mono text-2xs">
        {tools.map((t, i) => (
          <li key={i} className="flex gap-1.5">
            {t.ok ? <CircleCheck className="mt-px size-3 shrink-0 text-blocked" aria-label="ok" /> : <CircleX className="mt-px size-3 shrink-0 text-missed" aria-label="failed" />}
            <span className="min-w-0 break-words text-muted">
              <span className="text-fg">{t.name}</span>(
              {Object.entries(t.args ?? {})
                .map(([k, v]) => `${k}=${String(v)}`)
                .join(", ")}
              ) <span className="text-faint">{t.duration_ms}ms</span>
              {t.evidence?.length ? <span className="text-accent"> → {t.evidence.join(" ")}</span> : null}
              {t.error ? <span className="text-missed"> {t.error}</span> : null}
            </span>
          </li>
        ))}
      </ul>
    </Disclosure>
  );
}

function AssistantMeta({ intent, confidence, narrator }: { intent: string; confidence: number; narrator?: string }) {
  if (!intent) return null;
  return (
    <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
      <Tooltip content={`Classified by the local intent model with ${Math.round(confidence * 100)}% confidence`}>
        <Badge tone="outline" size="sm" tabIndex={0}>
          {intentLabel(intent)}
          <span className="font-mono text-faint">{Math.round(confidence * 100)}%</span>
        </Badge>
      </Tooltip>
      {narrator && <span className="text-2xs text-faint">{narrator}</span>}
    </div>
  );
}

function AssistantMessage({ m }: { m: CopilotMessage }) {
  const narrator = m.meta.narrator === "llm" ? `written by ${m.model}` : m.meta.narrator ? `${m.meta.narrator} answer` : undefined;
  return (
    <div className="space-y-2">
      <AssistantMeta intent={m.intent} confidence={m.confidence} narrator={narrator ? `${narrator}${m.meta.fallback_reason ? ` (${m.meta.fallback_reason})` : ""}` : undefined} />
      <MessageContent text={m.content} evidence={m.evidence} />
      <div className="flex flex-col gap-1">
        {m.evidence.length > 0 && (
          <Disclosure label={`${m.evidence.length} source${m.evidence.length === 1 ? "" : "s"}`}>
            <EvidenceList evidence={m.evidence} />
          </Disclosure>
        )}
        <ToolTrace tools={m.tool_trace} />
      </div>
    </div>
  );
}

function UserMessage({ text }: { text: string }) {
  return (
    <div className="flex justify-end">
      <p className="max-w-[85%] whitespace-pre-wrap rounded-lg rounded-br-sm border border-line bg-raised px-3 py-2 text-sm text-fg">{text}</p>
    </div>
  );
}

/**
 * The conversation view. With no threadId it starts a new thread on the
 * first message and reports it through onThread.
 */
export function CopilotChat({
  threadId,
  context,
  canApprove,
  onThread,
  compact,
}: {
  threadId?: string;
  context?: CopilotPageContext;
  canApprove: boolean;
  onThread?: (id: string) => void;
  /** Tighter spacing for the side panel. */
  compact?: boolean;
}) {
  const [thread, setThread] = useState<string | undefined>(threadId);
  const [messages, setMessages] = useState<CopilotMessage[]>([]);
  const [approvals, setApprovals] = useState<Record<string, CopilotApproval>>({});
  const [pending, setPending] = useState<Pending | null>(null);
  const [input, setInput] = useState("");
  const [error, setError] = useState<string | null>(null);
  const abort = useRef<AbortController | null>(null);
  const scroller = useRef<HTMLDivElement | null>(null);
  const field = useRef<HTMLTextAreaElement | null>(null);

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
    /* eslint-disable react-hooks/set-state-in-effect -- resetting the view when the parent picks another thread */
    setThread(threadId);
    setMessages([]);
    setApprovals({});
    setError(null);
    if (threadId) load(threadId);
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [threadId, load]);

  // Follow the conversation inside its own scroller (never the page).
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages, pending]);

  useEffect(() => () => abort.current?.abort(), []);

  // Grow the composer with its content, up to a limit.
  useEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [input]);

  async function ask(question: string) {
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
      field.current?.focus();
    }
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    ask(input.trim());
  }

  function onKeyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
      e.preventDefault();
      ask(input.trim());
    }
  }

  const empty = messages.length === 0 && !pending;
  const pad = compact ? "px-4" : "px-6";

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div ref={scroller} className={cn("min-h-0 flex-1 overflow-y-auto py-4", pad)}>
        {empty ? (
          <div className={cn("flex h-full flex-col", compact ? "justify-end" : "mx-auto max-w-2xl justify-center")}>
            <h2 className="text-base font-semibold tracking-tight text-fg">Ask about this workspace</h2>
            <p className="mt-1 text-sm text-subtle">
              Answers come from your own assessments, twins and runs, and cite them. Nothing leaves this machine, and a run is only ever
              proposed: an approver has to start it.
            </p>
            <ul className="mt-4 grid gap-1.5">
              {SUGGESTIONS.map((s) => (
                <li key={s}>
                  <button
                    type="button"
                    onClick={() => ask(s)}
                    className="group flex w-full items-center justify-between gap-3 rounded-md border border-line bg-surface px-3 py-2 text-left text-sm text-muted transition-colors duration-100 hover:border-line-strong hover:text-fg"
                  >
                    {s}
                    <ArrowUp className="size-3.5 shrink-0 rotate-45 text-faint group-hover:text-fg" aria-hidden />
                  </button>
                </li>
              ))}
            </ul>
          </div>
        ) : (
          <div className={cn("space-y-6", !compact && "mx-auto max-w-2xl")} role="log" aria-live="polite" aria-label="Conversation">
            {messages.map((m) =>
              m.role === "user" ? (
                <UserMessage key={m.id} text={m.content} />
              ) : (
                <div key={m.id} className="space-y-3">
                  <AssistantMessage m={m} />
                  {approvals[m.id] && (
                    <ApprovalCard approval={approvals[m.id]!} canApprove={canApprove} onChange={(a) => setApprovals((as) => ({ ...as, [a.message_id]: a }))} />
                  )}
                </div>
              ),
            )}
            {pending && (
              <>
                <UserMessage text={pending.question} />
                <div className="space-y-2">
                  {pending.intent && <AssistantMeta intent={pending.intent.intent} confidence={pending.intent.confidence} />}
                  {pending.text ? (
                    <MessageContent text={pending.text} evidence={pending.evidence} />
                  ) : (
                    <p className="inline-flex items-center gap-2 text-sm text-subtle">
                      <span className="inline-block size-1.5 animate-pulse rounded-full bg-accent" aria-hidden />
                      {pending.tools.length ? "Writing the answer" : "Looking up your records"}
                    </p>
                  )}
                  <ToolTrace tools={pending.tools} />
                </div>
              </>
            )}
          </div>
        )}
      </div>

      <div className={cn("border-t border-line py-3", pad)}>
        <div className={cn(!compact && "mx-auto max-w-2xl")}>
          {error && (
            <p role="alert" className="mb-2 text-xs text-danger">
              {error}
            </p>
          )}
          <form
            onSubmit={onSubmit}
            className="flex items-end gap-2 rounded-lg border border-line-strong bg-surface p-1.5 pl-3 transition-colors focus-within:border-fg/30"
          >
            <label htmlFor="copilot-input" className="sr-only">
              Message the Copilot
            </label>
            <textarea
              id="copilot-input"
              ref={field}
              rows={1}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={onKeyDown}
              maxLength={2000}
              placeholder="Ask about gaps, findings, runs or a technique…"
              className="max-h-40 min-h-7 flex-1 resize-none bg-transparent py-1 text-sm text-fg outline-none placeholder:text-faint"
            />
            {pending ? (
              <IconButton type="button" variant="secondary" aria-label="Stop" onClick={() => abort.current?.abort()}>
                <Square className="fill-current" />
              </IconButton>
            ) : (
              <IconButton
                type="submit"
                aria-label="Send"
                disabled={!input.trim()}
                className="bg-primary text-primary-fg hover:bg-primary-hover hover:text-primary-fg"
              >
                <ArrowUp />
              </IconButton>
            )}
          </form>
          <p className="mt-1.5 text-2xs text-faint">Enter to send, Shift+Enter for a new line. Answers can be wrong: check the cited records.</p>
        </div>
      </div>
    </div>
  );
}
