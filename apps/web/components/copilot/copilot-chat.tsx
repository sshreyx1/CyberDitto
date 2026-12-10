"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { ArrowUp, ChevronRight, CircleCheck, CircleX, Sparkles, Square } from "lucide-react";
import { cn, IconButton, Tooltip } from "@cyberditto/ui";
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
  /** The answer streamed so far (only counted while a draft is shown). */
  text: string;
  /** The evidence-built answer, shown at once while the model polishes it. */
  draft: string;
  /** Set when the local model starts rewriting the draft. */
  polishing: { model: string; since: number } | null;
  startedAt: number;
}

/** Ditto's answers fall into a few areas; each gets its own colour. */
type Category = "posture" | "fixes" | "attacks" | "lab" | "other";

const CATEGORY: Record<Category, { label: string; className: string }> = {
  posture: { label: "Posture", className: "border-detected/30 bg-detected/10 text-detected" },
  fixes: { label: "Gaps & fixes", className: "border-logged/30 bg-logged/10 text-logged" },
  attacks: { label: "Attacks", className: "border-missed/30 bg-missed/10 text-missed" },
  lab: { label: "Lab", className: "border-blocked/30 bg-blocked/10 text-blocked" },
  other: { label: "General", className: "border-line-strong bg-hover text-muted" },
};

const INTENT_CATEGORY: Record<string, Category> = {
  posture_summary: "posture",
  explain_score: "posture",
  compare_assessments: "posture",
  top_gaps: "fixes",
  explain_finding: "fixes",
  remediation_help: "fixes",
  run_status: "attacks",
  technique_info: "attacks",
  catalog_search: "attacks",
  propose_run: "attacks",
  twin_status: "lab",
};

function categoryOf(intent: string): Category {
  return INTENT_CATEGORY[intent] ?? "other";
}

const SUGGESTIONS: { category: Category; questions: string[] }[] = [
  { category: "posture", questions: ["How secure is my PC right now?", "Why did my score change?"] },
  { category: "fixes", questions: ["What should I fix first?", "How do I fix the top gap?"] },
  { category: "attacks", questions: ["Which attacks got through in the last run?", "Did the fixes stop the attacks?"] },
  { category: "lab", questions: ["How close is my twin to my real PC?"] },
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
  const cat = CATEGORY[categoryOf(intent)];
  return (
    <div className="mb-1.5 flex flex-wrap items-center gap-1.5">
      <span className="inline-flex size-5 items-center justify-center rounded-md bg-primary text-primary-fg" aria-hidden>
        <Sparkles className="size-3" />
      </span>
      <span className="text-xs font-semibold text-fg">Ditto</span>
      {/* One label: the topic's colour, the specific intent's name. */}
      <Tooltip content={`${cat.label}: understood as "${intentLabel(intent)}" by the local intent model (${Math.round(confidence * 100)}% sure)`}>
        <span tabIndex={0} className={cn("inline-flex h-5 items-center rounded-full border px-2 text-2xs font-medium", cat.className)}>
          {intentLabel(intent)}
        </span>
      </Tooltip>
      {narrator && <span className="text-2xs text-faint">{narrator}</span>}
    </div>
  );
}

function AssistantMessage({ m }: { m: CopilotMessage }) {
  const narrator = m.meta.narrator === "llm" ? `polished by ${m.model}` : m.meta.narrator ? `${m.meta.narrator} answer` : undefined;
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

/** Wall-clock time for event handlers (kept out of render). */
function now(): number {
  return Date.now();
}

/** Seconds since `since`, updated every second. */
function useElapsed(since: number | null): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (since === null) return;
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, [since]);
  return since === null ? 0 : Math.max(0, Math.floor((now - since) / 1000));
}

function words(text: string): number {
  return text.trim() ? text.trim().split(/\s+/).length : 0;
}

/** What Ditto is doing right now, with a clock so a slow model never looks stuck. */
function Progress({ pending }: { pending: Pending }) {
  const elapsed = useElapsed(pending.startedAt);
  let label = "Reading the question";
  if (pending.polishing) label = `Polishing the wording with ${pending.polishing.model}`;
  else if (pending.draft) label = "Drafted from your records";
  else if (pending.tools.length) label = "Writing the answer";
  else if (pending.intent) label = "Looking up your records";
  const written = words(pending.text);
  return (
    <p className="inline-flex flex-wrap items-center gap-2 text-xs text-subtle" aria-live="off">
      <span className="relative inline-flex size-2" aria-hidden>
        <span className="absolute inline-flex size-full animate-ping rounded-full bg-accent opacity-60" />
        <span className="relative inline-flex size-2 rounded-full bg-accent" />
      </span>
      <span>{label}…</span>
      <span className="font-mono tabular-nums text-faint">{elapsed}s</span>
      {pending.polishing && written > 0 && <span className="text-faint">· {written} words so far</span>}
    </p>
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
  // A thread this component just created is already on screen; only a
  // different thread chosen by the parent is (re)loaded.
  const current = useRef<string | undefined>(undefined);
  // Each question is a turn; only the latest turn may touch the view. A
  // turn that is still streaming when the user starts a new conversation
  // or opens another thread is detached, not aborted, so the server still
  // finishes and saves its answer in the old thread.
  const turn = useRef(0);
  const scroller = useRef<HTMLDivElement | null>(null);
  const field = useRef<HTMLTextAreaElement | null>(null);

  const load = useCallback(async (id: string) => {
    try {
      const v = await api.getCopilotThread(id);
      // The user may have moved on while this loaded.
      if (current.current !== id) return;
      setMessages(v.messages);
      setApprovals(Object.fromEntries(v.approvals.map((a) => [a.message_id, a])));
    } catch {
      if (current.current === id) setError("Could not load the conversation.");
    }
  }, []);
  useEffect(() => {
    if (threadId === current.current) return;
    current.current = threadId;
    turn.current++;
    /* eslint-disable react-hooks/set-state-in-effect -- resetting the view when the parent picks another thread */
    setThread(threadId);
    setMessages([]);
    setApprovals({});
    setPending(null);
    setError(null);
    if (threadId) load(threadId);
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [threadId, load]);

  // Follow the conversation inside its own scroller (never the page).
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [messages, pending]);

  // Unmounting (closing the panel, a new conversation) detaches the turn.
  useEffect(
    () => () => {
      turn.current++;
    },
    [],
  );

  // Grow the composer with its content, up to a limit.
  useEffect(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, [input]);

  async function ask(question: string) {
    if (!question || pending) return;
    const mine = ++turn.current;
    const live = () => turn.current === mine;
    setError(null);
    setInput("");
    setPending({ question, intent: null, tools: [], evidence: [], text: "", draft: "", polishing: null, startedAt: now() });
    const ctrl = new AbortController();
    abort.current = ctrl;
    try {
      let id = thread;
      if (!id) {
        const t = await api.createCopilotThread(question.slice(0, 80));
        id = t.id;
        if (!live()) return;
        current.current = id;
        setThread(id);
        onThread?.(id);
      }
      await api.sendCopilotMessage(
        id,
        question,
        context ?? {},
        (ev) => {
          if (!live()) return;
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
            case "draft":
              setPending((p) => p && { ...p, draft: ev.data.text });
              break;
            case "status":
              setPending((p) => p && { ...p, polishing: { model: ev.data.model ?? "the local model", since: now() } });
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
      if (live() && !ctrl.signal.aborted) {
        setError(err instanceof ApiError ? err.detail || err.message : "Ditto could not answer.");
        setInput(question);
      }
    } finally {
      if (live()) {
        setPending(null);
        field.current?.focus();
      }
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
            <span className="inline-flex size-9 items-center justify-center rounded-lg bg-primary text-primary-fg" aria-hidden>
              <Sparkles className="size-4" />
            </span>
            <h2 className="mt-3 text-lg font-semibold tracking-tight text-fg">Hi, I&apos;m Ditto</h2>
            <p className="mt-1 text-sm text-subtle">
              I answer from your own scans, twins and attack runs, and link every claim to the record behind it. Everything runs on this
              machine, and I can only suggest an attack run: a person has to approve it.
            </p>
            <div className="mt-5 space-y-3">
              {SUGGESTIONS.map((group) => (
                <div key={group.category}>
                  <p className="mb-1.5 text-2xs font-medium uppercase tracking-[0.06em] text-faint">{CATEGORY[group.category].label}</p>
                  <ul className="grid gap-1.5">
                    {group.questions.map((s) => (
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
              ))}
            </div>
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
                  {/* The draft is already a full, cited answer: show it at once
                      and swap in the polished wording when the model finishes. */}
                  {pending.draft ? (
                    <MessageContent text={pending.draft} evidence={pending.evidence} />
                  ) : pending.text ? (
                    <MessageContent text={pending.text} evidence={pending.evidence} />
                  ) : null}
                  <Progress pending={pending} />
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
              Message Ditto
            </label>
            <textarea
              id="copilot-input"
              ref={field}
              rows={1}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={onKeyDown}
              maxLength={2000}
              placeholder="Ask Ditto about your PC, its gaps, fixes or attacks…"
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
