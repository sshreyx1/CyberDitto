"use client";

import { useEffect, useRef } from "react";
import { api, type EmulationRun, type Twin } from "@/lib/api";

/** Fired when this tab starts a twin build or an attack run. */
export const WORK_STARTED = "cd:work-started";

export function announceWork(): void {
  window.dispatchEvent(new Event(WORK_STARTED));
}

const BUILDING: Twin["state"][] = ["requested", "imaging", "provisioning", "applying", "verifying"];
export const isBuilding = (t: Twin) => BUILDING.includes(t.state);
export const isRunning = (r: EmulationRun) => r.status === "running";

export type Finish = { kind: "twin"; twin: Twin } | { kind: "run"; run: EmulationRun };

/**
 * Calls onFinish when a twin build or an attack run that was in progress
 * while this console was open finishes, whichever page is showing. Polls
 * every 5 s while something is in progress and every 30 s otherwise (work
 * may be started elsewhere, by Ditto or another person); starting work in
 * this tab wakes it at once.
 */
export function useWorkFinishes(onFinish: (f: Finish) => void) {
  const done = useRef(onFinish);
  useEffect(() => {
    done.current = onFinish;
  }, [onFinish]);

  useEffect(() => {
    const twins = new Map<string, Twin["state"]>();
    const runs = new Map<string, EmulationRun["status"]>();
    let first = true;
    let timer: number | undefined;
    let stopped = false;

    const tick = async () => {
      window.clearTimeout(timer);
      let busy = false;
      try {
        const [t, r] = await Promise.all([api.listTwins(), api.listRuns()]);
        for (const tw of t.twins) {
          const before = twins.get(tw.id);
          // Only a build this console saw in progress counts as "finished".
          if (!first && before && BUILDING.includes(before) && !isBuilding(tw)) done.current({ kind: "twin", twin: tw });
          twins.set(tw.id, tw.state);
          busy ||= isBuilding(tw);
        }
        for (const run of r.runs) {
          const before = runs.get(run.id);
          if (!first && before === "running" && !isRunning(run)) done.current({ kind: "run", run });
          runs.set(run.id, run.status);
          busy ||= isRunning(run);
        }
        first = false;
      } catch {
        // Signed out, offline or a blip: try again later.
      }
      if (!stopped && !document.hidden) timer = window.setTimeout(tick, busy ? 5000 : 30000);
      else if (!stopped) timer = window.setTimeout(tick, 60000);
    };
    const wake = () => void tick();
    window.addEventListener(WORK_STARTED, wake);
    document.addEventListener("visibilitychange", wake);
    void tick();
    return () => {
      stopped = true;
      window.clearTimeout(timer);
      window.removeEventListener(WORK_STARTED, wake);
      document.removeEventListener("visibilitychange", wake);
    };
  }, []);
}
