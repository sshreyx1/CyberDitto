"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { MessagesSquare, SquarePen } from "lucide-react";
import { Button, cn, EmptyState, Panel, Skeleton, Tooltip } from "@cyberditto/ui";
import { CopilotChat } from "@/components/copilot/copilot-chat";
import { narratorLabel, useCopilotStatus } from "@/components/copilot/copilot-drawer";
import { Page } from "@/components/page";
import { useShell } from "@/components/shell/shell-context";
import { api, type CopilotStatus, type CopilotThread } from "@/lib/api";
import { formatRelative } from "@/lib/format";

function StatusRow({ label, value, ok, title }: { label: string; value: string; ok: boolean; title?: string }) {
  return (
    <div className="flex items-center justify-between gap-2" title={title}>
      <span className="text-faint">{label}</span>
      <span className={cn("inline-flex items-center gap-1.5 truncate", ok ? "text-muted" : "text-detected")}>
        <span className={cn("size-1.5 shrink-0 rounded-full", ok ? "bg-blocked" : "bg-detected")} aria-hidden />
        {value}
      </span>
    </div>
  );
}

function ModelStatus({ status }: { status: CopilotStatus }) {
  const used = status.tokens_used_today ?? 0;
  const budget = status.daily_token_budget ?? 0;
  return (
    <div className="space-y-1.5 border-t border-line p-3 text-2xs">
      <StatusRow
        label="Narrator"
        value={status.narrator === "llm" ? (status.model ?? "local model") : "templates"}
        ok={status.narrator === "llm"}
        title={status.llm_detail}
      />
      <StatusRow label="Intent model" value={status.intent_model_verified ? "verified" : "failed check"} ok={!!status.intent_model_verified} title={status.intent_model_detail} />
      {budget > 0 && (
        <div>
          <div className="flex justify-between text-faint">
            <span>Tokens today</span>
            <span className="font-mono">
              {used.toLocaleString()} / {budget.toLocaleString()}
            </span>
          </div>
          <div className="mt-1 h-1 overflow-hidden rounded-full bg-active">
            <div className="h-full rounded-full bg-fg/50" style={{ width: `${Math.min(100, (used / budget) * 100)}%` }} />
          </div>
        </div>
      )}
    </div>
  );
}

function CopilotPageInner() {
  const router = useRouter();
  const threadId = useSearchParams().get("thread") ?? undefined;
  const status = useCopilotStatus();
  const { me } = useShell();
  const [threads, setThreads] = useState<CopilotThread[] | null>(null);
  // Bumped by "New conversation": the chat remounts empty. The URL alone
  // can't signal it, because a first answer may not have put its thread
  // in the URL yet, so the URL would not change at all.
  const [chatKey, setChatKey] = useState(0);
  // The thread "New conversation" left. Until the URL catches up it is
  // still in the query string, and must not be shown again meanwhile.
  const [left, setLeft] = useState<string | null>(null);
  const shown = left !== null && threadId === left ? undefined : threadId;

  const loadThreads = useCallback(() => {
    api
      .listCopilotThreads()
      .then((r) => setThreads(r.threads))
      .catch(() => setThreads([]));
  }, []);

  useEffect(() => {
    if (status?.enabled) loadThreads();
  }, [status?.enabled, loadThreads]);

  if (!status) {
    return (
      <Page>
        <Skeleton className="h-[70vh] rounded-lg" />
      </Page>
    );
  }
  if (!status.enabled) {
    return (
      <Page>
        <Panel>
          <EmptyState
            icon={<MessagesSquare />}
            title="Ditto is turned off"
            description="An administrator can turn it on with CD_AI_ENABLED=true. It runs entirely on this machine; see docs/copilot.md."
          />
        </Panel>
      </Page>
    );
  }

  const select = (id?: string) => router.replace(id ? `/copilot?thread=${id}` : "/copilot");
  const newConversation = () => {
    setLeft(threadId ?? null);
    setChatKey((k) => k + 1);
    select(undefined);
    // A turn left running in the old thread may still rename or reorder it.
    loadThreads();
  };

  return (
    <div className="flex h-[calc(100dvh-var(--cd-topbar))] min-h-[480px]">
      <aside aria-label="Conversations" className="hidden w-64 shrink-0 flex-col border-r border-line bg-sidebar md:flex">
        <div className="flex h-12 items-center justify-between border-b border-line pl-4 pr-2">
          <div className="min-w-0">
            <p className="text-sm font-medium leading-tight text-fg">Ditto</p>
            <p className="truncate text-2xs leading-tight text-faint">{narratorLabel(status)}</p>
          </div>
          <Tooltip content="New conversation">
            <Button size="sm" variant="ghost" onClick={newConversation} aria-label="New conversation">
              <SquarePen />
            </Button>
          </Tooltip>
        </div>
        <nav className="min-h-0 flex-1 overflow-y-auto p-2" aria-label="Past conversations">
          {threads === null ? (
            <div className="space-y-1.5 p-1">
              <Skeleton className="h-7" />
              <Skeleton className="h-7" />
            </div>
          ) : threads.length === 0 ? (
            <p className="px-2 py-3 text-xs text-subtle">No conversations yet.</p>
          ) : (
            <ul className="space-y-px">
              {threads.map((t) => {
                const active = t.id === shown;
                return (
                  <li key={t.id}>
                    <button
                      type="button"
                      onClick={() => {
                        setLeft(null);
                        select(t.id);
                      }}
                      aria-current={active ? "page" : undefined}
                      title={t.title}
                      className={cn(
                        "flex w-full flex-col rounded-md px-2 py-1.5 text-left transition-colors duration-100",
                        active ? "bg-active text-fg" : "text-muted hover:bg-hover hover:text-fg",
                      )}
                    >
                      <span className="w-full truncate text-sm">{t.title || "Untitled"}</span>
                      <span className="text-2xs text-faint">{formatRelative(t.updated_at)}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
        </nav>
        <ModelStatus status={status} />
      </aside>
      <section className="flex min-w-0 flex-1 flex-col" aria-label="Conversation">
        {/* The conversation list is hidden on narrow screens; keep its
            "New conversation" button reachable there. */}
        <div className="flex h-11 shrink-0 items-center justify-end border-b border-line px-2 md:hidden">
          <Button size="sm" variant="ghost" onClick={newConversation} leadingIcon={<SquarePen />}>
            New conversation
          </Button>
        </div>
        <div className="min-h-0 flex-1">
          <CopilotChat
            key={chatKey}
            threadId={shown}
            context={{ page: "/copilot" }}
            canApprove={!!me?.approver && me.role !== "viewer"}
            onThread={(id) => {
              select(id);
              loadThreads();
            }}
          />
        </div>
      </section>
    </div>
  );
}

export default function CopilotPage() {
  return (
    <Suspense
      fallback={
        <Page>
          <Skeleton className="h-[70vh] rounded-lg" />
        </Page>
      }
    >
      <CopilotPageInner />
    </Suspense>
  );
}
