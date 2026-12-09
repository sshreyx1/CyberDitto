"use client";

import { ArrowUp, CircleCheck, ShieldAlert } from "lucide-react";
import { Badge, cn } from "@cyberditto/ui";
import { useEffect, useRef, useState } from "react";
import { useInView, useReducedMotion } from "@/lib/motion";

// A short scripted replay of a Copilot conversation, built from the demo
// fixtures: one cited answer, then a run proposal that waits for an
// approver. The real Copilot is local-only (docs/adr/0015).

const Q1 = "What are my top gaps right now?";
const A1 = [
  { t: "Your highest-priority gap is LSA protection being off " },
  { e: "E1" },
  { t: ": a credential-access test against the twin dumped LSASS without being blocked " },
  { e: "E2" },
  { t: ". Next is User Account Control " },
  { e: "E3" },
  { t: "." },
] as const;
const Q2 = "Run the credential access scenario on the lab twin";
const A1_LEN = A1.reduce((n, p) => n + ("t" in p ? p.t.length : 1), 0);

// A timeline in milliseconds. The answer streams a character at a time and
// the conversation glides up as it grows, so nothing jumps.
const T = { q1: 500, tools: 1300, stream: 2100, streamEnd: 5200, q2: 6600, proposal: 7600, fade: 13600, end: 14200 } as const;

/** Milliseconds into the loop while on screen; reduced motion pins the end state. */
function useTimeline(running: boolean): number {
  const reduced = useReducedMotion();
  const [t, setT] = useState(0);
  useEffect(() => {
    if (reduced || !running) return;
    // A 40 ms timer (not animation frames): the text needs ~25 updates a
    // second at most, and the motion itself is CSS transitions.
    let last = performance.now();
    let acc = 0;
    const id = window.setInterval(() => {
      const now = performance.now();
      acc += Math.min(now - last, 200);
      last = now;
      if (acc >= T.end) acc = 0;
      setT(acc);
    }, 40);
    return () => window.clearInterval(id);
  }, [running, reduced]);
  return reduced ? T.fade - 1 : t;
}

/** Keeps the newest part of a growing transcript in view, gliding up. */
function useGlide(dep: unknown) {
  const outer = useRef<HTMLDivElement>(null);
  const inner = useRef<HTMLDivElement>(null);
  const [offset, setOffset] = useState(0);
  useEffect(() => {
    const o = outer.current, i = inner.current;
    if (!o || !i) return;
    const measure = () => setOffset(Math.max(0, i.scrollHeight - o.clientHeight));
    measure();
    const ro = new ResizeObserver(measure);
    ro.observe(i);
    return () => ro.disconnect();
  }, [dep]);
  return { outer, inner, offset };
}

function Chip({ id }: { id: string }) {
  return (
    <span className="mx-0.5 inline-flex h-[18px] items-center rounded-[4px] border border-accent/30 bg-accent-soft px-1 align-[1px] font-mono text-2xs font-medium leading-none text-accent">
      {id}
    </span>
  );
}

// Character offset at which each part of the answer starts (a chip counts as one).
const A1_START = A1.reduce<number[]>((acc, p, i) => {
  acc.push(i === 0 ? 0 : acc[i - 1]! + ("e" in A1[i - 1]! ? 1 : (A1[i - 1] as { t: string }).t.length));
  return acc;
}, []);

function Answer({ chars, typing }: { chars: number; typing: boolean }) {
  return (
    <p className="text-sm leading-6 text-fg">
      {A1.map((p, i) => {
        const left = chars - A1_START[i]!;
        if (left <= 0) return null;
        if ("e" in p) return <Chip key={i} id={p.e} />;
        return <span key={i}>{p.t.slice(0, left)}</span>;
      })}
      {typing && <span className="ml-0.5 inline-block h-3.5 w-1.5 translate-y-0.5 bg-accent/80" />}
    </p>
  );
}

/**
 * What the loop shows, passed in by the (server) page so the fixture
 * catalog never ships to the browser.
 */
export interface CopilotLoopData {
  gapControls: [string, string];
  scenarioName: string;
  twinId: string;
  authorisationStatement: string;
  tests: { guid: string; technique_id: string; name: string; risk_tier: string }[];
}

export function CopilotLoop({ data }: { data: CopilotLoopData }) {
  const [ref, inView] = useInView<HTMLDivElement>();
  const t = useTimeline(inView);
  const streamed = t < T.stream ? 0 : Math.min(A1_LEN, Math.round(((t - T.stream) / (T.streamEnd - T.stream)) * A1_LEN));
  const { tests } = data;
  const reset = t < T.q1;
  const { outer, inner, offset } = useGlide(reset);

  return (
    <div ref={ref} className="flex h-[520px] flex-col overflow-hidden rounded-lg border border-line-strong bg-bg" aria-label="Ditto conversation replay" role="img">
      <div className="flex h-9 items-center justify-between border-b border-line bg-sidebar px-3">
        <span className="text-xs font-medium text-fg">Ditto</span>
        <span className="font-mono text-2xs text-subtle">template answers · local</span>
      </div>
      <div ref={outer} className="relative min-h-0 flex-1 overflow-hidden" aria-hidden>
        <div
          ref={inner}
          className={cn("space-y-4 p-4 transition-[transform,opacity] duration-700 ease-out", t >= T.fade && "opacity-0")}
          style={{ transform: `translateY(${-(reset ? 0 : offset)}px)`, transitionDuration: reset ? "0ms" : undefined }}
        >
        {t < T.q1 && <p className="text-xs text-subtle">Ask about this workspace: posture, gaps, findings, runs, twins and the ATT&CK catalog.</p>}
        {t >= T.q1 && (
          <div className="flex animate-pop-in justify-end">
            <p className="max-w-[85%] rounded-lg rounded-br-sm border border-line bg-raised px-3 py-2 text-sm text-fg">{Q1}</p>
          </div>
        )}
        {t >= T.tools && (
          <div className="animate-fade-in space-y-2">
            <div className="flex flex-wrap items-center gap-1.5">
              <Badge tone="outline" size="sm">
                Top gaps <span className="font-mono text-faint">97%</span>
              </Badge>
              <span className="text-2xs text-faint">intent from the local classifier</span>
            </div>
            <ul className="space-y-1 rounded-md border border-line bg-inset p-2 font-mono text-2xs">
              <li className="flex gap-1.5 text-muted">
                <CircleCheck className="mt-px size-3 shrink-0 text-blocked" />
                <span>
                  <span className="text-fg">get_gaps</span>(assessment=latest) <span className="text-faint">12ms</span>
                  <span className="text-accent"> → E1 E3</span>
                </span>
              </li>
              <li className="flex gap-1.5 text-muted">
                <CircleCheck className="mt-px size-3 shrink-0 text-blocked" />
                <span>
                  <span className="text-fg">list_runs</span>(limit=5) <span className="text-faint">8ms</span>
                  <span className="text-accent"> → E2</span>
                </span>
              </li>
            </ul>
            {streamed > 0 && <Answer chars={streamed} typing={streamed < A1_LEN} />}
            {streamed >= A1_LEN && (
              <p className="animate-fade-in text-2xs text-subtle">
                3 sources · {data.gapControls[0]}, credential-access run, {data.gapControls[1]}
              </p>
            )}
          </div>
        )}
        {t >= T.q2 && (
          <div className="flex animate-pop-in justify-end">
            <p className="max-w-[85%] rounded-lg rounded-br-sm border border-line bg-raised px-3 py-2 text-sm text-fg">{Q2}</p>
          </div>
        )}
        {t >= T.proposal && (
          <section className="animate-pop-in overflow-hidden rounded-lg border border-detected/40 bg-surface">
            <header className="flex items-start gap-2.5 border-b border-line px-3 py-2.5">
              <ShieldAlert className="mt-0.5 size-4 shrink-0 text-detected" />
              <div className="min-w-0 flex-1">
                <p className="text-sm font-medium text-fg">Proposed run: {data.scenarioName}</p>
                <p className="mt-0.5 text-xs text-subtle">
                  {tests.length} tests on twin <span className="font-mono">{data.twinId.slice(0, 8)}</span> (ready)
                </p>
              </div>
              <Badge tone="detected" size="sm">
                pending
              </Badge>
            </header>
            <ul className="divide-y divide-line">
              {tests.map((t) => (
                <li key={t.guid} className="flex items-center gap-2.5 px-3 py-1.5 text-xs">
                  <span className="w-[74px] shrink-0 font-mono text-subtle">{t.technique_id}</span>
                  <span className="min-w-0 flex-1 truncate text-fg">{t.name}</span>
                  <Badge tone={t.risk_tier === "intrusive" ? "detected" : "outline"} size="sm">
                    {t.risk_tier}
                  </Badge>
                </li>
              ))}
            </ul>
            <footer className="space-y-2.5 border-t border-line bg-inset px-3 py-2.5">
              <div className="flex items-start gap-2">
                <span className="mt-0.5 inline-block size-4 shrink-0 rounded-[4px] border border-line-strong bg-surface" />
                <span className="text-xs leading-5 text-muted">{data.authorisationStatement}</span>
              </div>
              <div className="flex gap-2">
                <span className="inline-flex h-7 items-center rounded-md border border-line-strong bg-active px-2.5 text-xs font-medium text-muted">Approve and start</span>
                <span className="inline-flex h-7 items-center rounded-md px-2.5 text-xs text-muted">Deny</span>
              </div>
            </footer>
          </section>
        )}
        </div>
        {/* Soft edge where older lines slide out of view. */}
        <span className="pointer-events-none absolute inset-x-0 top-0 h-8 bg-gradient-to-b from-bg to-transparent" />
      </div>
      <div className="border-t border-line p-3" aria-hidden>
        <div className="flex items-center gap-2 rounded-md border border-line-strong bg-surface px-3 py-2 text-sm text-faint">
          <span className="flex-1">Ask about your workspace…</span>
          <span className="inline-flex size-6 items-center justify-center rounded-md bg-active text-subtle">
            <ArrowUp className="size-3.5" />
          </span>
        </div>
      </div>
    </div>
  );
}
