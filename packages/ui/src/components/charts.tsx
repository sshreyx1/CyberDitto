import type { ReactNode } from "react";
import { cn } from "../cn";

type Tone = "blocked" | "detected" | "logged" | "missed" | "neutral" | "accent" | "fg";

const strokeTone: Record<Tone, string> = {
  blocked: "stroke-blocked",
  detected: "stroke-detected",
  logged: "stroke-logged",
  missed: "stroke-missed",
  neutral: "stroke-neutral",
  accent: "stroke-accent",
  fg: "stroke-fg",
};

const fillTone: Record<Tone, string> = {
  blocked: "bg-blocked",
  detected: "bg-detected",
  logged: "bg-logged",
  missed: "bg-missed",
  neutral: "bg-neutral",
  accent: "bg-accent",
  fg: "bg-fg",
};

const textTone: Record<Tone, string> = {
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
  neutral: "text-neutral",
  accent: "text-accent",
  fg: "text-fg",
};

/** Posture bands used by the gauge when no tone is given. */
export function scoreTone(score: number): Tone {
  if (score >= 80) return "blocked";
  if (score >= 50) return "logged";
  return "missed";
}

function polar(cx: number, cy: number, r: number, deg: number) {
  const rad = ((deg - 90) * Math.PI) / 180;
  return { x: cx + r * Math.cos(rad), y: cy + r * Math.sin(rad) };
}

function arc(cx: number, cy: number, r: number, start: number, end: number) {
  const s = polar(cx, cy, r, end);
  const e = polar(cx, cy, r, start);
  const large = end - start <= 180 ? 0 : 1;
  return `M ${s.x} ${s.y} A ${r} ${r} 0 ${large} 0 ${e.x} ${e.y}`;
}

/**
 * A 270° radial gauge for a 0–100 score. `null` renders an explicit
 * "no score" state, never a zero.
 */
export function ScoreGauge({
  value,
  size = 132,
  label,
  caption,
  tone,
  className,
}: {
  value: number | null;
  size?: number;
  label: string;
  caption?: ReactNode;
  tone?: Tone;
  className?: string;
}) {
  const stroke = Math.max(6, Math.round(size / 18));
  const r = (size - stroke) / 2;
  const c = size / 2;
  const start = -135;
  const sweep = 270;
  const clamped = value === null ? 0 : Math.max(0, Math.min(100, value));
  const end = start + (sweep * clamped) / 100;
  const t = tone ?? (value === null ? "neutral" : scoreTone(clamped));
  const display = value === null ? "—" : Number.isInteger(value) ? String(value) : value.toFixed(1);

  return (
    <div
      role="img"
      aria-label={value === null ? `${label}: no score` : `${label}: ${display} out of 100`}
      className={cn("relative inline-flex shrink-0 items-center justify-center", className)}
      style={{ width: size, height: size }}
    >
      <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} aria-hidden>
        <path d={arc(c, c, r, start, start + sweep)} fill="none" strokeWidth={stroke} strokeLinecap="round" className="stroke-active" />
        {value !== null && clamped > 0 && (
          <path d={arc(c, c, r, start, end)} fill="none" strokeWidth={stroke} strokeLinecap="round" className={strokeTone[t]} />
        )}
      </svg>
      <div className="absolute inset-0 flex flex-col items-center justify-center">
        <span className="font-medium tabular-nums tracking-tight text-fg" style={{ fontSize: Math.round(size / 4.2) }}>
          {display}
        </span>
        {caption && <span className="mt-0.5 text-2xs text-subtle">{caption}</span>}
      </div>
    </div>
  );
}

/** A tiny trend line. Needs ≥ 2 points; otherwise renders nothing. */
export function Sparkline({
  values,
  width = 120,
  height = 28,
  label,
  tone = "fg",
  domain,
  className,
}: {
  values: number[];
  width?: number;
  height?: number;
  label: string;
  tone?: Tone;
  domain?: [number, number];
  className?: string;
}) {
  if (values.length < 2) return null;
  const min = domain?.[0] ?? Math.min(...values);
  const max = domain?.[1] ?? Math.max(...values);
  const span = max - min || 1;
  const pad = 2;
  const pts = values.map((v, i) => ({
    x: pad + (i / (values.length - 1)) * (width - pad * 2),
    y: pad + (1 - (v - min) / span) * (height - pad * 2),
  }));
  const d = pts.map((p, i) => `${i === 0 ? "M" : "L"}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(" ");
  const last = pts[pts.length - 1];
  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} role="img" aria-label={label} className={className}>
      <path d={d} fill="none" strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" className={cn(strokeTone[tone], "opacity-80")} />
      {last && <circle cx={last.x} cy={last.y} r={2.25} className={cn(strokeTone[tone], "fill-bg")} strokeWidth={1.5} />}
    </svg>
  );
}

export function ProgressBar({
  value,
  max = 100,
  label,
  tone = "fg",
  className,
}: {
  value: number;
  max?: number;
  label: string;
  tone?: Tone;
  className?: string;
}) {
  const pct = max > 0 ? Math.max(0, Math.min(100, (value / max) * 100)) : 0;
  return (
    <div
      role="progressbar"
      aria-label={label}
      aria-valuemin={0}
      aria-valuemax={max}
      aria-valuenow={value}
      className={cn("h-1.5 w-full overflow-hidden rounded-full bg-active", className)}
    >
      <div className={cn("h-full rounded-full transition-[width] duration-200", fillTone[tone])} style={{ width: `${pct}%` }} />
    </div>
  );
}

/**
 * One multiplicative factor of a priority formula: the bar is the value
 * relative to the largest factor shown alongside it.
 */
export function FactorBar({
  name,
  value,
  max,
  explanation,
}: {
  name: ReactNode;
  value: number;
  max: number;
  explanation?: ReactNode;
}) {
  const pct = max > 0 ? Math.max(2, Math.min(100, (value / max) * 100)) : 0;
  return (
    <div className="grid grid-cols-[8.5rem_1fr_3.5rem] items-center gap-3 text-sm">
      <span className="truncate text-muted">{name}</span>
      <div className="h-1.5 overflow-hidden rounded-full bg-active" aria-hidden>
        <div className="h-full rounded-full bg-fg/70" style={{ width: `${pct}%` }} />
      </div>
      <span className="text-right font-mono text-xs tabular-nums text-fg">×{value}</span>
      {explanation && <p className="col-span-3 -mt-1.5 text-xs text-subtle">{explanation}</p>}
    </div>
  );
}

export interface Segment {
  key: string;
  label: string;
  value: number;
  tone: Tone;
  icon?: ReactNode;
}

/** A proportional bar with a legend that repeats each value as text. */
export function StackedBar({ segments, label, className }: { segments: Segment[]; label: string; className?: string }) {
  const total = segments.reduce((sum, s) => sum + s.value, 0);
  return (
    <div className={className}>
      <div className="flex h-2 w-full gap-0.5 overflow-hidden rounded-full bg-active" role="img" aria-label={`${label}: ${segments.map((s) => `${s.value} ${s.label}`).join(", ")}`}>
        {total > 0 &&
          segments
            .filter((s) => s.value > 0)
            .map((s) => <div key={s.key} className={cn("h-full first:rounded-l-full last:rounded-r-full", fillTone[s.tone])} style={{ width: `${(s.value / total) * 100}%` }} />)}
      </div>
      <ul className="mt-3 flex flex-wrap gap-x-5 gap-y-1.5 text-sm">
        {segments.map((s) => (
          <li key={s.key} className="flex items-center gap-1.5 whitespace-nowrap">
            <span className={cn("inline-flex [&_svg]:size-3.5", textTone[s.tone])} aria-hidden>
              {s.icon ?? <span className={cn("size-2 rounded-full", fillTone[s.tone])} />}
            </span>
            <span className="text-muted">{s.label}</span>
            <span className="font-medium tabular-nums text-fg">{s.value}</span>
          </li>
        ))}
      </ul>
    </div>
  );
}
