"use client";

import { useEffect, useRef, useState } from "react";
import { ClipboardCheck, Crosshair, Layers, RotateCcw, Upload, Wrench } from "lucide-react";
import { cn } from "@cyberditto/ui";

// The same six stages as the landing page, the README and the console.
const STEPS = [
  { n: "01", icon: Upload, title: "Collect", body: "Read security settings, read-only, with consent." },
  { n: "02", icon: Layers, title: "Twin", body: "Build an isolated lab copy." },
  { n: "03", icon: ClipboardCheck, title: "Assess", body: "Check the controls against what was seen." },
  { n: "04", icon: Crosshair, title: "Attack", body: "Run ATT&CK techniques on the twin only." },
  { n: "05", icon: Wrench, title: "Fix", body: "Apply the fixes in the twin." },
  { n: "06", icon: RotateCcw, title: "Re-test", body: "Re-run the attacks, export only proven fixes." },
];

// Where each step sits: left to right, down the right side, right to left,
// down the left side, then left to right again.
const PLACE = [
  "col-start-1 row-start-1",
  "col-start-2 row-start-1",
  "col-start-2 row-start-2",
  "col-start-1 row-start-2",
  "col-start-1 row-start-3",
  "col-start-2 row-start-3",
];

// Must match the grid's padding and gaps below (px).
const PAD_X = 36;
const GAP_X = 64;
const GAP_Y = 40;
/** How far an elbow stands off the cards, and its corner radius. */
const OUT = 20;
const R = 8;

/** Time on each step, and the pause on the last one before starting again (ms). */
const STEP_MS = 1500;
const HOLD_MS = 2200;

/** The five connectors, each from one card's edge to the next card's edge. */
function connectors(w: number, h: number): string[] {
  const col = (w - 2 * PAD_X - GAP_X) / 2;
  const row = (h - 2 * GAP_Y) / 3;
  const L = PAD_X; // left card, left edge
  const Lr = PAD_X + col; // left card, right edge
  const Rl = w - PAD_X - col; // right card, left edge
  const Rr = w - PAD_X; // right card, right edge
  const y = [0, 1, 2].map((i) => i * (row + GAP_Y) + row / 2) as [number, number, number];
  const elbow = (x: number, y0: number, y1: number, side: 1 | -1) => {
    const xo = x + side * OUT;
    return `M${x},${y0} H${xo - side * R} Q${xo},${y0} ${xo},${y0 + R} V${y1 - R} Q${xo},${y1} ${xo - side * R},${y1} H${x}`;
  };
  return [
    `M${Lr},${y[0]} H${Rl}`, // 1 → 2
    elbow(Rr, y[0], y[1], 1), // 2 → 3, down the right side
    `M${Rl},${y[1]} H${Lr}`, // 3 → 4, right to left
    elbow(L, y[1], y[2], -1), // 4 → 5, down the left side
    `M${Lr},${y[2]} H${Rl}`, // 5 → 6
  ];
}

/**
 * The six stages as a numbered snake. A pulse walks the path: each step
 * lights when it is reached and the connector to the next one lights as
 * the pulse runs along it, then the whole path rests and starts again.
 * With reduced motion every step is shown lit, with plain connectors.
 */
export function SnakeSteps({ className }: { className?: string }) {
  const ref = useRef<HTMLOListElement>(null);
  const [size, setSize] = useState<{ w: number; h: number } | null>(null);
  const [active, setActive] = useState(0);
  const [still, setStill] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => {
      if (!e) return;
      const box = e.borderBoxSize?.[0];
      setSize({ w: Math.round(box ? box.inlineSize : e.contentRect.width + 2 * PAD_X), h: Math.round(box ? box.blockSize : e.contentRect.height) });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useEffect(() => {
    const mq = window.matchMedia("(prefers-reduced-motion: reduce)");
    const on = () => setStill(mq.matches);
    on();
    mq.addEventListener("change", on);
    return () => mq.removeEventListener("change", on);
  }, []);

  useEffect(() => {
    if (still) return;
    const t = setTimeout(() => setActive((a) => (a >= STEPS.length - 1 ? 0 : a + 1)), active === STEPS.length - 1 ? HOLD_MS : STEP_MS);
    return () => clearTimeout(t);
  }, [active, still]);

  const segs = size ? connectors(size.w, size.h) : [];

  return (
    <div className={cn("relative", className)}>
      {size && (
        <svg aria-hidden className="pointer-events-none absolute inset-0 overflow-visible" width={size.w} height={size.h} viewBox={`0 0 ${size.w} ${size.h}`}>
          <defs>
            <filter id="snake-glow" x="-200%" y="-200%" width="500%" height="500%">
              <feGaussianBlur stdDeviation="3" result="b" />
              <feMerge>
                <feMergeNode in="b" />
                <feMergeNode in="SourceGraphic" />
              </feMerge>
            </filter>
          </defs>
          {segs.map((d, i) => {
            // Connector i joins step i and i+1: lit once the pulse has
            // passed it, drawing while step i is the active one.
            const done = !still && active > i;
            const running = !still && active === i;
            return (
              <g key={i}>
                <path d={d} fill="none" stroke="var(--cd-line-strong)" strokeWidth="1.5" />
                <path
                  key={running ? `run-${active}` : "idle"}
                  d={d}
                  fill="none"
                  stroke="var(--cd-logo-accent)"
                  strokeWidth="2"
                  strokeLinecap="round"
                  pathLength={1}
                  strokeDasharray="1"
                  className={running ? "cd-snake-draw" : undefined}
                  style={{ strokeDashoffset: done ? 0 : 1, opacity: done || running ? 1 : 0, animationDuration: `${STEP_MS}ms` }}
                />
                {running && (
                  <circle key={`dot-${active}`} r="4" fill="var(--cd-logo-accent)" filter="url(#snake-glow)">
                    <animateMotion dur={`${STEP_MS}ms`} fill="freeze" path={d} />
                  </circle>
                )}
              </g>
            );
          })}
        </svg>
      )}
      <ol
        ref={ref}
        className="relative grid auto-rows-fr grid-cols-2"
        style={{ paddingLeft: PAD_X, paddingRight: PAD_X, columnGap: GAP_X, rowGap: GAP_Y }}
      >
        {STEPS.map((s, i) => {
          const Icon = s.icon;
          const lit = still || i <= active;
          const current = !still && i === active;
          return (
            <li
              key={s.n}
              aria-current={current ? "step" : undefined}
              className={cn(
                "relative flex flex-col gap-1.5 rounded-lg border bg-bg p-3.5 transition-[border-color,box-shadow] duration-500",
                current ? "border-primary/70 shadow-[0_0_0_3px_color-mix(in_oklab,var(--cd-primary)_18%,transparent)]" : "border-line-strong",
                PLACE[i],
              )}
            >
              <span className="flex items-center gap-2.5">
                <span
                  className={cn(
                    "inline-flex size-6 shrink-0 items-center justify-center rounded-full font-mono text-[11px] font-semibold tabular-nums transition-colors duration-500",
                    lit ? "bg-primary text-primary-fg" : "border border-line-strong bg-sidebar text-subtle",
                  )}
                >
                  {i + 1}
                </span>
                <span className="text-sm font-medium text-fg">{s.title}</span>
                <Icon className={cn("ml-auto size-3.5 shrink-0 transition-colors duration-500", lit ? "text-accent" : "text-faint")} aria-hidden />
              </span>
              <span className="text-xs leading-5 text-subtle">{s.body}</span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
