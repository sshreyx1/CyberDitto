"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useState } from "react";
import { CopilotChat } from "@/components/copilot/copilot-chat";
import { useCopilotStatus } from "@/components/copilot/copilot-drawer";
import { api, type CopilotThread, type Me } from "@/lib/api";

function CopilotPageInner() {
  const router = useRouter();
  const threadId = useSearchParams().get("thread") ?? undefined;
  const status = useCopilotStatus();
  const [me, setMe] = useState<Me | null>(null);
  const [threads, setThreads] = useState<CopilotThread[]>([]);

  const loadThreads = useCallback(() => {
    api
      .listCopilotThreads()
      .then((r) => setThreads(r.threads))
      .catch(() => setThreads([]));
  }, []);

  useEffect(() => {
    api.me().then(setMe).catch(() => setMe(null));
  }, []);

  useEffect(() => {
    if (status?.enabled) loadThreads();
  }, [status?.enabled, loadThreads]);

  if (!status) return <p className="text-sm text-zinc-500">Loading...</p>;
  if (!status.enabled) {
    return (
      <p className="text-sm text-zinc-500">
        Ditto Copilot is turned off. An administrator can enable it with CD_AI_ENABLED=true (see docs/copilot.md).
      </p>
    );
  }

  const select = (id?: string) => router.replace(id ? `/copilot?thread=${id}` : "/copilot");

  return (
    <div className="grid h-[calc(100vh-9rem)] grid-cols-[14rem_1fr] gap-6">
      <aside className="flex min-h-0 flex-col gap-2 border-r border-white/10 pr-4">
        <button
          onClick={() => select(undefined)}
          className="rounded-md border border-white/10 px-3 py-1.5 text-left text-sm hover:bg-white/5"
        >
          New conversation
        </button>
        <ul className="min-h-0 flex-1 space-y-1 overflow-y-auto text-sm">
          {threads.map((t) => (
            <li key={t.id}>
              <button
                onClick={() => select(t.id)}
                className={`w-full truncate rounded px-2 py-1 text-left hover:bg-white/5 ${
                  t.id === threadId ? "bg-white/10 text-zinc-100" : "text-zinc-400"
                }`}
                title={t.title}
              >
                {t.title}
              </button>
            </li>
          ))}
        </ul>
        <div className="space-y-1 border-t border-white/10 pt-2 text-[11px] text-zinc-500">
          <p title={status.llm_detail}>
            Model: {status.narrator === "llm" ? `${status.model} (local)` : "none, template answers"}
          </p>
          <p>
            Intent model: {status.intent_model_verified ? "verified" : "FAILED verification"}
          </p>
          <p>
            Tokens today: {status.tokens_used_today ?? 0} / {status.daily_token_budget ?? 0}
          </p>
        </div>
      </aside>
      <section className="min-h-0">
        <CopilotChat
          threadId={threadId}
          context={{ page: "/copilot" }}
          canApprove={!!me?.approver && me.role !== "viewer"}
          onThread={(id) => {
            select(id);
            loadThreads();
          }}
        />
      </section>
    </div>
  );
}

export default function CopilotPage() {
  return (
    <Suspense fallback={<p className="text-sm text-zinc-500">Loading...</p>}>
      <CopilotPageInner />
    </Suspense>
  );
}
