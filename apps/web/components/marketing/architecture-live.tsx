"use client";

import { useEffect, useState } from "react";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "@cyberditto/ui";
import { useInView, useReducedMotion } from "@/lib/motion";

/*
 * The architecture, live: one scan's journey through the system, a hop at a
 * time. Packets travel the active wires, the nodes they touch light up and
 * the caption says what is happening and why it is safe. It plays on its
 * own while on screen (pausing on hover or focus); the steps are buttons.
 * Colours are theme tokens, so it follows dark and light.
 */

type NodeId = "pc" | "web" | "ditto" | "api" | "pg" | "worker" | "labd" | "twin";

const NODES: Record<NodeId, { x: number; y: number; w: number; h: number; title: string; meta: string }> = {
  pc: { x: 24, y: 188, w: 150, h: 72, title: "Your PC", meta: "read-only collector" },
  web: { x: 262, y: 52, w: 168, h: 58, title: "Web console", meta: "Next.js" },
  ditto: { x: 450, y: 52, w: 168, h: 58, title: "Ditto", meta: "intent model + Ollama" },
  api: { x: 262, y: 170, w: 356, h: 62, title: "API replicas", meta: "stateless · RBAC · preflight" },
  pg: { x: 262, y: 300, w: 168, h: 62, title: "PostgreSQL", meta: "RLS · audit · job queue" },
  worker: { x: 450, y: 300, w: 168, h: 62, title: "Worker", meta: "claims jobs on a lease" },
  labd: { x: 700, y: 120, w: 272, h: 58, title: "labd", meta: "runs VMs · cannot sign a job" },
  twin: { x: 700, y: 238, w: 272, h: 124, title: "Twin VM", meta: "QEMU/KVM · no route out" },
};

type EdgeId = "scan" | "store" | "claim" | "job" | "build" | "evidence" | "report" | "save" | "read" | "ask";

const EDGES: Record<EdgeId, string> = {
  scan: "M174 224 C 218 224, 218 201, 262 201",
  store: "M346 232 V300",
  claim: "M430 331 H450",
  job: "M618 322 C 662 322, 656 150, 700 150",
  build: "M820 178 V238",
  evidence: "M852 238 V178",
  report: "M700 162 C 650 162, 668 344, 618 344",
  save: "M450 346 H430",
  read: "M346 110 V170",
  ask: "M534 110 V170",
};

const STEPS: { title: string; body: string; edges: EdgeId[]; nodes: NodeId[]; packet: string }[] = [
  {
    title: "A scan arrives",
    body: "The collector reads the PC's security settings, never its files, and uploads one hashed snapshot with a token that can only upload.",
    edges: ["scan"],
    nodes: ["pc", "api"],
    packet: "snapshot",
  },
  {
    title: "Stored, checked and queued",
    body: "Any API replica stores it in Postgres, scores it against the baseline, and queues the twin build as a job. A replica can fail; another takes the next request.",
    edges: ["store"],
    nodes: ["api", "pg"],
    packet: "job",
  },
  {
    title: "A worker claims the job",
    body: "Workers take jobs with SKIP LOCKED under a renewable lease. If a worker dies, the lease runs out and the job is recovered, never silently re-run.",
    edges: ["claim"],
    nodes: ["pg", "worker"],
    packet: "lease",
  },
  {
    title: "A signed job goes to the lab",
    body: "Over mutual TLS, with an Ed25519 signature. labd can start VMs but holds no signing key, so it cannot invent work.",
    edges: ["job"],
    nodes: ["worker", "labd"],
    packet: "signed",
  },
  {
    title: "The twin is built and attacked",
    body: "A copy-on-write Windows VM takes the snapshot's settings on a network that reaches nothing, then runs only pinned, approved attack tests.",
    edges: ["build"],
    nodes: ["labd", "twin"],
    packet: "attack",
  },
  {
    title: "Evidence comes back, the twin reverts",
    body: "Each outcome (blocked, detected, logged, missed) is decided from the twin's own logs. Every run ends with a revert to the sealed snapshot.",
    edges: ["evidence", "report"],
    nodes: ["twin", "labd", "worker"],
    packet: "evidence",
  },
  {
    title: "You see it, Ditto explains it",
    body: "Results land in Postgres. The console shows the ranked fixes, and Ditto answers questions about them on this machine, citing each record.",
    edges: ["save", "read", "ask"],
    nodes: ["worker", "pg", "web", "ditto", "api"],
    packet: "result",
  },
];

const STEP_MS = 3600;
/** After a person picks a step, it stays this long before autoplay resumes. */
const HOLD_MS = 12000;

function Node({ id, lit }: { id: NodeId; lit: boolean }) {
  const n = NODES[id];
  const twin = id === "twin";
  return (
    <g className="transition-opacity duration-500" opacity={lit ? 1 : 0.72}>
      <rect
        x={n.x}
        y={n.y}
        width={n.w}
        height={n.h}
        rx={10}
        fill={twin ? "color-mix(in oklch, var(--cd-blocked) 7%, var(--cd-surface))" : "var(--cd-surface)"}
        stroke={lit ? "var(--cd-accent)" : twin ? "color-mix(in oklch, var(--cd-blocked) 45%, transparent)" : "var(--cd-line-strong)"}
        strokeWidth={lit ? 1.6 : 1}
        strokeDasharray={twin && !lit ? "5 4" : undefined}
        className="transition-[stroke] duration-500"
      />
      <text x={n.x + 14} y={n.y + 25} fontSize={14} fontWeight={600} style={{ fill: "var(--cd-fg)" }}>
        {n.title}
      </text>
      <text x={n.x + 14} y={n.y + 44} fontSize={11} style={{ fill: "var(--cd-fg-muted)", fontFamily: "var(--font-mono)" }}>
        {n.meta}
      </text>
      {twin && (
        <g>
          <rect x={n.x + 14} y={n.y + 62} width={n.w - 28} height={44} rx={7} fill="var(--cd-bg-inset)" stroke="var(--cd-line)" />
          <text x={n.x + 26} y={n.y + 82} fontSize={11} style={{ fill: "var(--cd-fg-muted)" }}>
            agent runs signed jobs only
          </text>
          <text x={n.x + 26} y={n.y + 98} fontSize={10} style={{ fill: "var(--cd-fg-subtle)", fontFamily: "var(--font-mono)" }}>
            mTLS out · reverted after every run
          </text>
        </g>
      )}
    </g>
  );
}

export function ArchitectureLive() {
  const reduced = useReducedMotion();
  const [ref, inView] = useInView<HTMLElement>();
  const [step, setStep] = useState(0);
  // Autoplay never stops for good: a click holds the chosen step for
  // HOLD_MS (restarted by every click), then it carries on.
  const [held, setHeld] = useState(false);
  const [nonce, setNonce] = useState(0);
  const playing = inView && !reduced;
  const wait = held ? HOLD_MS : STEP_MS;

  useEffect(() => {
    if (!playing) return;
    const t = window.setTimeout(() => {
      setHeld(false);
      setStep((s) => (s + 1) % STEPS.length);
    }, wait);
    return () => window.clearTimeout(t);
  }, [playing, step, wait, nonce]);

  const goTo = (i: number) => {
    setStep((i + STEPS.length) % STEPS.length);
    setHeld(true);
    setNonce((n) => n + 1);
  };

  const s = STEPS[step]!;
  const litEdges = new Set<EdgeId>(reduced ? (Object.keys(EDGES) as EdgeId[]) : s.edges);
  const litNodes = new Set<NodeId>(s.nodes);

  return (
    <figure
      ref={ref}
      aria-labelledby="arch-live-caption"
      className="overflow-hidden rounded-lg border border-line bg-bg"
    >
      <div className="relative bg-[radial-gradient(circle_at_1px_1px,var(--cd-line)_1px,transparent_0)] [background-size:22px_22px] p-3 sm:p-5">
        <svg viewBox="0 0 1000 420" className="h-auto w-full" role="img" aria-label="CyberDitto architecture: your PC, the control plane (web console, Ditto, API replicas, PostgreSQL, worker) and the isolated lab (labd and the twin VM)">
          <defs>
            <filter id="arch-glow" x="-50%" y="-50%" width="200%" height="200%">
              <feGaussianBlur stdDeviation="3" result="b" />
              <feMerge>
                <feMergeNode in="b" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>

          {/* Zones */}
          <g fontSize={10} letterSpacing="0.08em" style={{ fill: "var(--cd-fg-subtle)", fontFamily: "var(--font-mono)" }}>
            <rect x={244} y={20} width={392} height={366} rx={14} fill="none" stroke="var(--cd-line)" />
            <text x={258} y={38}>CONTROL PLANE · ANY NUMBER OF REPLICAS</text>
            <rect x={684} y={86} width={304} height={300} rx={14} fill="none" stroke="color-mix(in oklch, var(--cd-blocked) 35%, transparent)" strokeDasharray="6 5" className={reduced ? undefined : "cd-march"} />
            <text x={698} y={106}>ISOLATED LAB · NO INTERNET</text>
            <text x={24} y={176}>SOURCE MACHINE</text>
          </g>

          {/* Wires */}
          {(Object.keys(EDGES) as EdgeId[]).map((id) => {
            const lit = litEdges.has(id);
            return (
              <path
                key={id}
                d={EDGES[id]}
                fill="none"
                stroke={lit ? "var(--cd-accent)" : "var(--cd-line-strong)"}
                strokeWidth={lit ? 2 : 1.2}
                strokeDasharray={lit ? "6 5" : undefined}
                className={cn("transition-[stroke] duration-500", lit && !reduced && "cd-flow")}
              />
            );
          })}

          {(Object.keys(NODES) as NodeId[]).map((id) => (
            <Node key={id} id={id} lit={litNodes.has(id)} />
          ))}

          {/* Packets on the active wires; keyed so each step restarts them. */}
          {!reduced &&
            s.edges.map((e, i) => (
              <g key={`${step}-${e}`} filter="url(#arch-glow)">
                <circle r={5} fill="var(--cd-accent)">
                  <animateMotion dur="1.4s" begin={`${i * 0.35}s`} repeatCount="2" path={EDGES[e]} fill="freeze" calcMode="spline" keyTimes="0;1" keySplines="0.4 0 0.2 1" />
                </circle>
              </g>
            ))}
        </svg>
      </div>

      <figcaption id="arch-live-caption" className="border-t border-line bg-surface">
        {playing && (
          <div aria-hidden className="h-0.5 bg-line">
            <div
              key={`${step}-${nonce}`}
              className={cn("h-full origin-left", held ? "bg-subtle" : "bg-accent")}
              style={{ animation: `cd-stage-progress ${wait}ms linear both` }}
            />
          </div>
        )}
        <div className="flex items-start gap-3 p-4 sm:gap-4 sm:p-5">
          <button
            type="button"
            onClick={() => goTo(step - 1)}
            aria-label="Previous step"
            className="mt-1 flex size-9 shrink-0 items-center justify-center rounded-full border border-line-strong text-muted transition-colors hover:border-fg/50 hover:text-fg"
          >
            <ChevronLeft className="size-4" aria-hidden />
          </button>
          <div key={step} className="animate-rise min-h-[5.5rem] min-w-0 flex-1" aria-live="polite">
            <p className="flex items-center gap-2 font-mono text-2xs uppercase tracking-wider text-faint">
              <span className="text-accent">
                {String(step + 1).padStart(2, "0")} / {String(STEPS.length).padStart(2, "0")}
              </span>
              <span aria-hidden className="h-px w-6 bg-line-strong" />
              {s.packet}
              {held && <span className="ml-auto normal-case tracking-normal text-faint">held · resumes by itself</span>}
            </p>
            <p className="mt-1 text-[15px] font-medium text-fg">{s.title}</p>
            <p className="mt-1 max-w-3xl text-[13px] leading-6 text-muted">{s.body}</p>
          </div>
          <button
            type="button"
            onClick={() => goTo(step + 1)}
            aria-label="Next step"
            className="mt-1 flex size-9 shrink-0 items-center justify-center rounded-full border border-line-strong text-muted transition-colors hover:border-fg/50 hover:text-fg"
          >
            <ChevronRight className="size-4" aria-hidden />
          </button>
        </div>
        <ol className="flex gap-1 overflow-x-auto border-t border-line px-3 py-2 sm:px-4" aria-label="Steps">
          {STEPS.map((x, i) => (
            <li key={x.title} className="min-w-0 flex-1">
              <button
                type="button"
                onClick={() => goTo(i)}
                aria-current={i === step ? "step" : undefined}
                title={x.title}
                className={cn(
                  "flex w-full min-w-11 flex-col gap-1.5 rounded-md px-2 py-1.5 text-left transition-colors",
                  i === step ? "bg-active" : "hover:bg-hover",
                )}
              >
                <span className={cn("block h-1 rounded-full transition-colors duration-300", i === step ? "bg-accent" : i < step ? "bg-fg/35" : "bg-line-strong")} />
                <span className={cn("truncate font-mono text-2xs", i === step ? "text-fg" : "text-faint")}>
                  {String(i + 1).padStart(2, "0")} <span className="hidden lg:inline">{x.packet}</span>
                </span>
              </button>
            </li>
          ))}
        </ol>
      </figcaption>
    </figure>
  );
}
