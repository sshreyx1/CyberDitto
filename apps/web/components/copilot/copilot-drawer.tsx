"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { api, type CopilotPageContext, type CopilotStatus } from "@/lib/api";
import { CopilotChat } from "./copilot-chat";

// useCopilotStatus is null while loading and {enabled:false} when the
// Copilot is off or unreachable, so callers render nothing in both cases.
export function useCopilotStatus(): CopilotStatus | null {
  const [status, setStatus] = useState<CopilotStatus | null>(null);
  useEffect(() => {
    let cancelled = false;
    api
      .copilotStatus()
      .then((s) => !cancelled && setStatus(s))
      .catch(() => !cancelled && setStatus({ enabled: false }));
    return () => {
      cancelled = true;
    };
  }, []);
  return status;
}

// pageContext tells the Copilot which record "this" refers to.
export function pageContext(pathname: string): CopilotPageContext {
  const m =
    /^\/assessments\/([0-9a-f-]{36})/.exec(pathname) ??
    /^\/emulation\/runs\/([0-9a-f-]{36})/.exec(pathname) ??
    /^\/assets\/([0-9a-f-]{36})/.exec(pathname);
  if (!m) return { page: pathname };
  const entity_type = pathname.startsWith("/assessments")
    ? "assessment"
    : pathname.startsWith("/emulation")
      ? "run"
      : "asset";
  return { page: pathname, entity_type, entity_id: m[1] };
}

// A side panel available on every console page, aware of the page.
export function CopilotDrawer({ status, canApprove }: { status: CopilotStatus | null; canApprove: boolean }) {
  const pathname = usePathname();
  const [open, setOpen] = useState(false);
  const [threadId, setThreadId] = useState<string | undefined>();

  if (!status?.enabled || pathname.startsWith("/copilot")) return null;

  return (
    <>
      <button
        onClick={() => setOpen((o) => !o)}
        className="fixed bottom-4 right-4 z-40 rounded-full border border-white/10 bg-zinc-900 px-4 py-2 text-sm shadow-lg hover:bg-zinc-800"
      >
        {open ? "Close Copilot" : "Ask Copilot"}
      </button>
      {open && (
        <aside className="fixed bottom-16 right-4 z-40 flex h-[70vh] w-[28rem] max-w-[calc(100vw-2rem)] flex-col rounded-lg border border-white/10 bg-zinc-950 p-4 shadow-2xl">
          <div className="mb-3 flex items-center justify-between text-xs text-zinc-500">
            <span>
              Ditto Copilot · {status.narrator === "llm" ? status.model : "template answers"} · local only
            </span>
            <div className="flex gap-3">
              <button onClick={() => setThreadId(undefined)} className="hover:text-zinc-300">
                New
              </button>
              <Link href={threadId ? `/copilot?thread=${threadId}` : "/copilot"} className="hover:text-zinc-300">
                Open full view
              </Link>
            </div>
          </div>
          <CopilotChat
            threadId={threadId}
            context={pageContext(pathname)}
            canApprove={canApprove}
            onThread={setThreadId}
          />
        </aside>
      )}
    </>
  );
}
