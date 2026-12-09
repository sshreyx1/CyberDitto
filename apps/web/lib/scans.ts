"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, type ScanRequest } from "@/lib/api";

/** Fired when a scan starts, so every watcher polls straight away. */
export const SCAN_STARTED = "cd-scan-started";

export function announceScan(scan: ScanRequest) {
  window.dispatchEvent(new CustomEvent<ScanRequest>(SCAN_STARTED, { detail: scan }));
}

export const isOpen = (s: ScanRequest | null | undefined) => s?.status === "queued" || s?.status === "running";

/**
 * Polls the workspace's scans while any is open and calls onFinish once
 * for each that finishes while this is mounted. Mounted in the app shell,
 * so a scan started on one page is reported on whichever page is open.
 */
export function useScanFinishes(onFinish: (scan: ScanRequest) => void) {
  const done = useRef(onFinish);
  useEffect(() => {
    done.current = onFinish;
  }, [onFinish]);

  useEffect(() => {
    const since = new Date().toISOString();
    const known = new Map<string, ScanRequest["status"]>();
    let timer: number | undefined;
    let stopped = false;

    const tick = async () => {
      window.clearTimeout(timer);
      let open = false;
      try {
        const { scans } = await api.listScans({ since });
        for (const s of scans) {
          const before = known.get(s.id);
          if (before && before !== s.status && !isOpen(s)) done.current(s);
          known.set(s.id, s.status);
          if (isOpen(s)) open = true;
        }
      } catch {
        // Try again on the next tick.
        open = true;
      }
      if (!stopped && open) timer = window.setTimeout(tick, 3000);
    };
    const onStart = (e: Event) => {
      const s = (e as CustomEvent<ScanRequest>).detail;
      if (s && !known.has(s.id)) known.set(s.id, s.status);
      void tick();
    };
    window.addEventListener(SCAN_STARTED, onStart);
    void tick();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      window.removeEventListener(SCAN_STARTED, onStart);
    };
  }, []);
}

/**
 * The latest scan of one machine, refreshed every couple of seconds while
 * it runs. onFinished fires when one this page watched finishes.
 */
export function useMachineScan(assetId: string, onFinished?: (scan: ScanRequest) => void) {
  const [scan, setScan] = useState<ScanRequest | null>(null);
  const finished = useRef(onFinished);
  useEffect(() => {
    finished.current = onFinished;
  }, [onFinished]);

  const load = useCallback(async () => {
    try {
      const { scans } = await api.listScans({ assetId, since: new Date(Date.now() - 6 * 3600_000).toISOString() });
      const latest = scans[0] ?? null;
      setScan((prev) => {
        if (prev && isOpen(prev) && latest && latest.id === prev.id && !isOpen(latest)) finished.current?.(latest);
        return latest;
      });
      return latest;
    } catch {
      return null;
    }
  }, [assetId]);

  useEffect(() => {
    let timer: number | undefined;
    let stopped = false;
    const loop = async () => {
      const latest = await load();
      if (!stopped && isOpen(latest)) timer = window.setTimeout(loop, 2500);
    };
    const onStart = (e: Event) => {
      const s = (e as CustomEvent<ScanRequest>).detail;
      if (s?.asset_id === assetId) {
        setScan(s);
        window.clearTimeout(timer);
        timer = window.setTimeout(loop, 1500);
      }
    };
    window.addEventListener(SCAN_STARTED, onStart);
    void loop();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      window.removeEventListener(SCAN_STARTED, onStart);
    };
  }, [assetId, load]);

  return scan;
}
