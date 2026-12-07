"use client";

import { ArrowUp, CircleCheck, ShieldAlert } from "lucide-react";
import { Badge, cn } from "@cyberditto/ui";
import { useInView, useLoopingStep } from "@/lib/motion";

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

// Phases: 0 empty · 1 question · 2 intent+tools · 3..10 answer streams ·
// 11 second question · 12 proposal card.
const STREAM_STEPS = 8;
const TOTAL = 12;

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

function Answer({ chars }: { chars: number }) {
  return (
    <p className="text-sm leading-6 text-fg">
      {A1.map((p, i) => {
        const left = chars - A1_START[i]!;
        if (left <= 0) return null;
        if ("e" in p) return <Chip key={i} id={p.e} />;
        return <span key={i}>{p.t.slice(0, left)}</span>;
      })}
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
  const phase = useLoopingStep(TOTAL, 650, 5200, inView);
  const streamed = phase < 3 ? 0 : Math.min(A1_LEN, Math.round(((phase - 2) / STREAM_STEPS) * A1_LEN));
  const { tests } = data;

  return (
    <div ref={ref} className="flex h-[520px] flex-col overflow-hidden rounded-lg border border-line-strong bg-bg" aria-label="Copilot conversation replay" role="img">
      <div className="flex h-9 items-center justify-between border-b border-line bg-sidebar px-3">
        <span className="text-xs font-medium text-fg">Copilot</span>
        <span className="font-mono text-2xs text-subtle">template answers · local</span>
      </div>
      <div className="flex-1 space-y-4 overflow-hidden p-4" aria-hidden>
        {phase === 0 && <p className="text-xs text-subtle">Ask about this workspace: posture, gaps, findings, runs, twins and the ATT&CK catalog.</p>}
        {phase >= 1 && (
          <div className="flex animate-pop-in justify-end">
            <p className="max-w-[85%] rounded-lg rounded-br-sm border border-line bg-raised px-3 py-2 text-sm text-fg">{Q1}</p>
          </div>
        )}
        {phase >= 2 && (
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
            {streamed > 0 && <Answer chars={streamed} />}
            {streamed >= A1_LEN && (
              <p className="text-2xs text-subtle">
                3 sources · {data.gapControls[0]}, credential-access run, {data.gapControls[1]}
              </p>
            )}
          </div>
        )}
        {phase >= 11 && (
          <div className="flex animate-pop-in justify-end">
            <p className="max-w-[85%] rounded-lg rounded-br-sm border border-line bg-raised px-3 py-2 text-sm text-fg">{Q2}</p>
          </div>
        )}
        {phase >= 12 && (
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
                <span className={cn("inline-flex h-7 items-center rounded-md bg-primary px-2.5 text-xs font-medium text-primary-fg opacity-45")}>Approve and start</span>
                <span className="inline-flex h-7 items-center rounded-md px-2.5 text-xs text-muted">Deny</span>
              </div>
            </footer>
          </section>
        )}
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
