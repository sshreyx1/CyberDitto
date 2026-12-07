"use client";

import { useCallback, useMemo, useSyncExternalStore } from "react";

// A tiny localStorage-backed store for UI preferences (theme, sidebar).
// useSyncExternalStore keeps server render and hydration consistent: the
// server snapshot is the default, the client reads storage after hydrating.

const EVENT = "cd-local-store";

function subscribe(onChange: () => void): () => void {
  window.addEventListener("storage", onChange);
  window.addEventListener(EVENT, onChange);
  return () => {
    window.removeEventListener("storage", onChange);
    window.removeEventListener(EVENT, onChange);
  };
}

function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

export function useLocalSetting<T extends string>(key: string, fallback: T, allowed: readonly T[]): [T, (value: T) => void] {
  const raw = useSyncExternalStore(subscribe, () => read(key), () => null);
  const value = raw !== null && (allowed as readonly string[]).includes(raw) ? (raw as T) : fallback;
  const set = useCallback(
    (next: T) => {
      try {
        localStorage.setItem(key, next);
      } catch {
        // Storage unavailable: the setting is not persisted.
      }
      window.dispatchEvent(new Event(EVENT));
    },
    [key],
  );
  return [value, set];
}

function subscribeMedia(query: string) {
  return (onChange: () => void) => {
    const mq = window.matchMedia(query);
    mq.addEventListener("change", onChange);
    return () => mq.removeEventListener("change", onChange);
  };
}

export function useMediaQuery(query: string, serverValue = false): boolean {
  const sub = useMemo(() => subscribeMedia(query), [query]);
  return useSyncExternalStore(sub, () => window.matchMedia(query).matches, () => serverValue);
}
