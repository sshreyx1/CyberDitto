"use client";

import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { Toaster, TooltipProvider } from "@cyberditto/ui";
import type { Me } from "@/lib/api";
import { useLocalSetting } from "@/lib/local-store";
import { useTheme } from "@/lib/theme";
import { AuthorisedNotice } from "./authorised-notice";
import { CommandPalette } from "./command-palette";
import { visibleNav, type Features } from "./nav";
import { ShellContext, useCrumbState } from "./shell-context";
import { ShortcutsDialog } from "./shortcuts-dialog";
import { Sidebar } from "./sidebar";
import { BackgroundWatcher } from "./background-watcher";
import { WelcomeGuide } from "./welcome-guide";
import { Topbar } from "./topbar";

const SIDEBAR_KEY = "cd-sidebar";
const SIDEBAR_STATES = ["expanded", "collapsed"] as const;
const NARROW = "(max-width: 767px)";

function useNarrowScreen(): boolean {
  return useSyncExternalStore(
    (onChange) => {
      const mq = window.matchMedia(NARROW);
      mq.addEventListener("change", onChange);
      return () => mq.removeEventListener("change", onChange);
    },
    () => window.matchMedia(NARROW).matches,
    () => false,
  );
}

function isTyping(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName) || target.closest("[cmdk-root]") !== null;
}

/**
 * The console frame: sidebar, top bar with breadcrumbs, the persistent
 * authorised-use notice, the page, and an optional right-hand `aside`.
 *
 * Extension slots (for Ditto drawer, MASTER_PLAN §8.3):
 *  - `topbarActions`: rendered left of the theme/help buttons.
 *  - `aside`: rendered as a full-height column right of the page; the
 *    component owns its own open/closed width.
 */
export function AppShell({
  me,
  onLogout,
  children,
  topbarActions,
  aside,
  features = {},
}: {
  /** Optional features the server has enabled (hidden from navigation otherwise). */
  features?: Features;
  me: Me | null;
  onLogout: () => void;
  children: ReactNode;
  topbarActions?: ReactNode;
  aside?: ReactNode;
}) {
  const router = useRouter();
  const { resolved } = useTheme();
  const [sidebar, setSidebar] = useLocalSetting(SIDEBAR_KEY, "expanded", SIDEBAR_STATES);
  // On a phone the sidebar folds to icons, so pages never scroll sideways.
  const narrow = useNarrowScreen();
  const collapsed = narrow || sidebar === "collapsed";
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const { crumbs, setCrumb } = useCrumbState();
  const pendingGo = useRef<number | null>(null);

  const toggleSidebar = useCallback(() => setSidebar(collapsed ? "expanded" : "collapsed"), [collapsed, setSidebar]);

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setPaletteOpen((o) => !o);
        return;
      }
      if (e.metaKey || e.ctrlKey || e.altKey || isTyping(e.target)) return;
      if (document.querySelector("[role=dialog]")) return;

      if (pendingGo.current !== null) {
        window.clearTimeout(pendingGo.current);
        pendingGo.current = null;
        const item = visibleNav(features).flatMap((s) => s.items).find((i) => i.goKey === e.key.toLowerCase());
        if (item) {
          e.preventDefault();
          router.push(item.href);
        }
        return;
      }
      if (e.key === "?") {
        e.preventDefault();
        setShortcutsOpen(true);
      } else if (e.key === "[") {
        e.preventDefault();
        toggleSidebar();
      } else if (e.key.toLowerCase() === "g") {
        pendingGo.current = window.setTimeout(() => {
          pendingGo.current = null;
        }, 1000);
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router, toggleSidebar, features]);

  const ctx = useMemo(
    () => ({
      me,
      openPalette: () => setPaletteOpen(true),
      openShortcuts: () => setShortcutsOpen(true),
      crumbs,
      setCrumb,
    }),
    [me, crumbs, setCrumb],
  );

  return (
    <ShellContext.Provider value={ctx}>
      <TooltipProvider delayDuration={400} skipDelayDuration={200}>
        <a
          href="#main"
          className="sr-only z-50 rounded-md bg-primary px-3 py-2 text-sm text-primary-fg focus:not-sr-only focus:fixed focus:left-3 focus:top-3"
        >
          Skip to content
        </a>
        <div className="cd-app-frame flex h-dvh overflow-hidden bg-bg">
          <Sidebar
            collapsed={collapsed}
            onToggle={toggleSidebar}
            me={me}
            onOpenPalette={() => setPaletteOpen(true)}
            onOpenShortcuts={() => setShortcutsOpen(true)}
            onLogout={onLogout}
            features={features}
          />
          {/* The only scroller: the top bar sticks inside it, so the sidebar always
              fills the window and nothing can scroll the page past its end. */}
          <div id="cd-scroll" className="flex min-w-0 flex-1 flex-col overflow-y-auto overscroll-contain [scroll-padding-top:var(--cd-topbar)]">
            <Topbar
              crumbs={crumbs}
              onOpenShortcuts={() => setShortcutsOpen(true)}
              actions={
                <>
                  <AuthorisedNotice />
                  {topbarActions}
                </>
              }
            />
            <main id="main" tabIndex={-1} className="flex-1 shrink-0 focus-visible:outline-none">
              {children}
            </main>
          </div>
          {aside}
        </div>
        <CommandPalette features={features} open={paletteOpen} onOpenChange={setPaletteOpen} onOpenShortcuts={() => setShortcutsOpen(true)} onLogout={onLogout} />
        <ShortcutsDialog open={shortcutsOpen} onOpenChange={setShortcutsOpen} />
        <WelcomeGuide />
        <BackgroundWatcher />
        <Toaster theme={resolved} />
      </TooltipProvider>
    </ShellContext.Provider>
  );
}
