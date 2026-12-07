"use client";

import { useSyncExternalStore } from "react";
import { Kbd } from "@cyberditto/ui";

const subscribe = () => () => {};
const isMac = () => /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent);

/** "⌘" on Apple platforms, "Ctrl" elsewhere (and during SSR). */
export function useModKey(): string {
  return useSyncExternalStore(subscribe, () => (isMac() ? "⌘" : "Ctrl"), () => "Ctrl");
}

export function ModKbd({ k }: { k: string }) {
  const mod = useModKey();
  return (
    <Kbd>
      {mod}
      {mod === "⌘" ? "" : " "}
      {k}
    </Kbd>
  );
}
