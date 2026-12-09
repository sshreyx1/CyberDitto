"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { Maximize2, MessagesSquare, SquarePen, X } from "lucide-react";
import { Button, IconButton, Kbd, Tooltip } from "@cyberditto/ui";
import { api, type CopilotPageContext, type CopilotStatus } from "@/lib/api";
import { CopilotChat } from "./copilot-chat";

/**
 * null while loading and {enabled:false} when Ditto is off or
 * unreachable, so callers render nothing in both cases.
 */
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

/** Tells Ditto which record "this" refers to on the current page. */
export function pageContext(pathname: string): CopilotPageContext {
  const m =
    /^\/assessments\/([0-9a-f-]{36})/.exec(pathname) ??
    /^\/emulation\/runs\/([0-9a-f-]{36})/.exec(pathname) ??
    /^\/assets\/([0-9a-f-]{36})/.exec(pathname);
  if (!m) return { page: pathname };
  const entity_type = pathname.startsWith("/assessments") ? "assessment" : pathname.startsWith("/emulation") ? "run" : "asset";
  return { page: pathname, entity_type, entity_id: m[1] };
}

export function narratorLabel(status: CopilotStatus): string {
  return status.narrator === "llm" ? `${status.model} · local` : "template answers · local";
}

/** The top-bar button that opens and closes the side panel. */
export function CopilotToggle({ status, open, onToggle }: { status: CopilotStatus | null; open: boolean; onToggle: () => void }) {
  const pathname = usePathname();
  if (!status?.enabled || pathname.startsWith("/copilot")) return null;
  return (
    <Button className="max-sm:hidden" size="sm" variant={open ? "secondary" : "ghost"} onClick={onToggle} aria-expanded={open} aria-controls="copilot-panel" leadingIcon={<MessagesSquare />}>
      <span className="max-sm:sr-only">Ask Ditto</span>
    </Button>
  );
}

/**
 * The side panel: a docked column right of the page, aware of what the
 * page is showing. Hidden on the full Ditto page.
 */
export function CopilotDrawer({
  status,
  canApprove,
  open,
  onClose,
}: {
  status: CopilotStatus | null;
  canApprove: boolean;
  open: boolean;
  onClose: () => void;
}) {
  const pathname = usePathname();
  const [threadId, setThreadId] = useState<string | undefined>();
  const [chatKey, setChatKey] = useState(0);

  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && !document.querySelector("[role=dialog]") && onClose();
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [open, onClose]);

  if (!status?.enabled || !open || pathname.startsWith("/copilot")) return null;

  return (
    <aside
      id="copilot-panel"
      aria-label="Ditto"
      className="fixed inset-y-0 right-0 z-40 flex w-full max-w-[420px] flex-col border-l border-line bg-bg shadow-xl 2xl:sticky 2xl:top-0 2xl:h-dvh 2xl:w-[400px] 2xl:shrink-0 2xl:shadow-none"
    >
      <header className="flex h-12 shrink-0 items-center gap-2 border-b border-line pl-4 pr-2">
        <MessagesSquare className="size-4 text-subtle" aria-hidden />
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium leading-tight text-fg">Ditto</p>
          <p className="truncate text-2xs leading-tight text-faint">{narratorLabel(status)}</p>
        </div>
        <Tooltip content="New conversation">
          <IconButton
            aria-label="New conversation"
            onClick={() => {
              setThreadId(undefined);
              setChatKey((k) => k + 1);
            }}
          >
            <SquarePen />
          </IconButton>
        </Tooltip>
        <Tooltip content="Open full view">
          <Link
            href={threadId ? `/copilot?thread=${threadId}` : "/copilot"}
            aria-label="Open full view"
            className="inline-flex size-8 shrink-0 items-center justify-center rounded-md text-subtle transition-colors duration-100 hover:bg-hover hover:text-fg [&_svg]:size-4"
          >
            <Maximize2 />
          </Link>
        </Tooltip>
        <Tooltip content="Close" shortcut={<Kbd>Esc</Kbd>}>
          <IconButton aria-label="Close Ditto" onClick={onClose}>
            <X />
          </IconButton>
        </Tooltip>
      </header>
      <div className="min-h-0 flex-1">
        <CopilotChat key={chatKey} compact threadId={threadId} context={pageContext(pathname)} canApprove={canApprove} onThread={setThreadId} />
      </div>
    </aside>
  );
}
