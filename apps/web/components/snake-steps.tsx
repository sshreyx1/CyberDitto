"use client";

import { useEffect, useRef, useState } from "react";
import { ClipboardCheck, Crosshair, Layers, RotateCcw, Upload, Wrench } from "lucide-react";
import { cn } from "@cyberditto/ui";

// The same six stages as the landing page, the README and the console.
const STEPS = [
  { n: "01", icon: Upload, title: "Collect", body: "Read security settings, read-only, with consent." },
  { n: "02", icon: Layers, title: "Twin", body: "Build an isolated lab copy." },
  { n: "03", icon: ClipboardCheck, title: "Assess", body: "Check 28 controls against what was seen." },
  { n: "04", icon: Crosshair, title: "Attack", body: "Run ATT&CK techniques on the twin only." },
  { n: "05", icon: Wrench, title: "Fix", body: "Apply the fixes in the twin." },
  { n: "06", icon: RotateCcw, title: "Re-test", body: "Re-run the attacks, export only proven fixes." },
];

// Where each step sits: the path snakes left to right, down the right
// side, right to left, down the left side, then left to right again.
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
const GAP_X = 72;
const GAP_Y = 40;
const BULGE = 30;

/** The snake through the card centres, bulging round the outside at each turn. */
function snakePath(w: number, h: number) {
  const col = (w - 2 * PAD_X - GAP_X) / 2;
  const row = (h - 2 * GAP_Y) / 3;
  const L = PAD_X;
  const R = w - PAD_X;
  const y = [0, 1, 2].map((i) => i * (row + GAP_Y) + row / 2);
  const k = BULGE + 6;
  return {
    d: [
      `M${L + col / 2},${y[0]}`,
      `H${R}`,
      `C${R + k},${y[0]} ${R + k},${y[1]} ${R},${y[1]}`,
      `H${L}`,
      `C${L - k},${y[1]} ${L - k},${y[2]} ${L},${y[2]}`,
      `H${R - col / 2}`,
    ].join(" "),
  };
}

/**
 * The six stages as a numbered snake: cards in reading order, joined by a
 * line that winds through them with glowing dots running along it, so the
 * order is clear at a glance. Dots stand still for reduced motion.
 */
export function SnakeSteps({ className }: { className?: string }) {
  const ref = useRef<HTMLOListElement>(null);
  const [size, setSize] = useState<{ w: number; h: number } | null>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => {
      if (!e) return;
      const box = e.borderBoxSize?.[0];
      const width = box ? box.inlineSize : e.contentRect.width + 2 * PAD_X;
      const height = box ? box.blockSize : e.contentRect.height;
      setSize({ w: Math.round(width), h: Math.round(height) });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const path = size ? snakePath(size.w, size.h) : null;

  return (
    <div className={cn("relative", className)}>
      {size && path && (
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
          <path d={path.d} fill="none" stroke="var(--cd-line-strong)" strokeWidth="1.5" />
          <path d={path.d} fill="none" stroke="var(--cd-logo-accent)" strokeOpacity=".35" strokeWidth="1.5" strokeDasharray="2 7" className="cd-march" />
          {[0, 1, 2].map((i) => (
            <circle key={i} r="3.5" fill="var(--cd-logo-accent)" filter="url(#snake-glow)" className="motion-reduce:hidden">
              <animateMotion dur="9s" begin={`${-i * 3}s`} repeatCount="indefinite" path={path.d} />
            </circle>
          ))}
        </svg>
      )}
      <ol
        ref={ref}
        className="relative grid auto-rows-fr grid-cols-2"
        style={{ paddingLeft: PAD_X, paddingRight: PAD_X, columnGap: GAP_X, rowGap: GAP_Y }}
      >
        {STEPS.map((s, i) => {
          const Icon = s.icon;
          return (
            <li key={s.n} className={cn("relative flex flex-col gap-1.5 rounded-lg border border-line-strong bg-bg p-3.5 shadow-sm", PLACE[i])}>
              <span className="flex items-center gap-2.5">
                <span className="inline-flex size-6 shrink-0 items-center justify-center rounded-full bg-primary font-mono text-[11px] font-semibold tabular-nums text-primary-fg">
                  {i + 1}
                </span>
                <span className="text-sm font-medium text-fg">{s.title}</span>
                <Icon className="ml-auto size-3.5 shrink-0 text-accent" aria-hidden />
              </span>
              <span className="text-xs leading-5 text-subtle">{s.body}</span>
            </li>
          );
        })}
      </ol>
    </div>
  );
}
