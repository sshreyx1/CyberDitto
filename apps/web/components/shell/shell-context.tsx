"use client";

import { createContext, useContext, useEffect, useMemo, useState } from "react";
import type { Me } from "@/lib/api";

interface ShellContextValue {
  me: Me | null;
  openPalette: () => void;
  openShortcuts: () => void;
  /** Breadcrumb labels for id segments (e.g. an asset's name for its id). */
  crumbs: Record<string, string>;
  setCrumb: (segment: string, label: string | null) => void;
}

export const ShellContext = createContext<ShellContextValue | null>(null);

export function useShell(): ShellContextValue {
  const ctx = useContext(ShellContext);
  if (!ctx) throw new Error("useShell must be used inside the console shell");
  return ctx;
}

/** Give an id segment of the current URL a human label in the breadcrumbs. */
export function useCrumb(segment: string | undefined, label: string | null | undefined): void {
  const ctx = useContext(ShellContext);
  const setCrumb = ctx?.setCrumb;
  useEffect(() => {
    if (!setCrumb || !segment || !label) return;
    setCrumb(segment, label);
    return () => setCrumb(segment, null);
  }, [setCrumb, segment, label]);
}

export function useCrumbState() {
  const [crumbs, setCrumbs] = useState<Record<string, string>>({});
  const setCrumb = useMemo(
    () => (segment: string, label: string | null) =>
      setCrumbs((prev) => {
        if (label === null) {
          if (!(segment in prev)) return prev;
          const next = { ...prev };
          delete next[segment];
          return next;
        }
        return prev[segment] === label ? prev : { ...prev, [segment]: label };
      }),
    [],
  );
  return { crumbs, setCrumb };
}
