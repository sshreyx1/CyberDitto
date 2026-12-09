"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, type ReactNode } from "react";
import { useLocalSetting, useMediaQuery } from "@/lib/local-store";

export type ThemePreference = "dark" | "light" | "system";
export type ResolvedTheme = "dark" | "light";

const STORAGE_KEY = "cd-theme";
const PREFERENCES: readonly ThemePreference[] = ["dark", "light", "system"];

// Runs before first paint (inlined in <head> by the root layout) so the
// page never flashes the wrong theme. Dark is the default.
export const THEME_INIT_SCRIPT = `(function(){try{var p=localStorage.getItem("${STORAGE_KEY}")||"dark";var t=p==="system"?(matchMedia("(prefers-color-scheme: light)").matches?"light":"dark"):p;document.documentElement.dataset.theme=t==="light"?"light":"dark";}catch(e){document.documentElement.dataset.theme="dark";}})();`;

interface ThemeContextValue {
  preference: ThemePreference;
  resolved: ResolvedTheme;
  setPreference: (p: ThemePreference) => void;
  toggle: () => void;
}

const ThemeContext = createContext<ThemeContextValue | null>(null);

function applyTheme(theme: ResolvedTheme) {
  const root = document.documentElement;
  if (root.dataset.theme === theme) return;
  const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const doc = document as Document & { startViewTransition?: (cb: () => void) => unknown };
  if (reduced) {
    root.dataset.theme = theme;
  } else if (typeof doc.startViewTransition === "function") {
    doc.startViewTransition(() => {
      root.dataset.theme = theme;
    });
  } else {
    root.classList.add("cd-theme-fading");
    root.dataset.theme = theme;
    window.setTimeout(() => root.classList.remove("cd-theme-fading"), 420);
  }
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [preference, setPreference] = useLocalSetting<ThemePreference>(STORAGE_KEY, "dark", PREFERENCES);
  const systemLight = useMediaQuery("(prefers-color-scheme: light)");
  const resolved: ResolvedTheme = preference === "system" ? (systemLight ? "light" : "dark") : preference;

  // Keep <html data-theme> in step with the React state (an external DOM
  // sync). A change after the first paint cross-fades instead of flipping
  // every colour at once.
  useEffect(() => {
    applyTheme(resolved);
  }, [resolved]);

  const toggle = useCallback(() => setPreference(resolved === "dark" ? "light" : "dark"), [resolved, setPreference]);

  const value = useMemo(() => ({ preference, resolved, setPreference, toggle }), [preference, resolved, setPreference, toggle]);
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>;
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error("useTheme must be used inside ThemeProvider");
  return ctx;
}
