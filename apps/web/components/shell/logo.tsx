import { cn } from "@cyberditto/ui";

/*
 * The CyberDitto mark, "Cyber -> Ditto" (docs/brand/logo-cube-twin.html,
 * option 1): a solid cube engraved with a C (the real machine) and a
 * wireframe twin traced with a D (the copy). The README art draws the same
 * geometry in scripts/readme-media/logo.mjs; keep the two in step.
 *
 * Colours come from --cd-logo-* tokens (packages/ui), so the mark follows
 * the theme. Motion: "intro" builds the mark once; "loop" keeps building
 * the twin, for loading states. Both respect prefers-reduced-motion.
 */

type Pt = readonly [number, number];
interface Geo { T: Pt; UR: Pt; LR: Pt; B: Pt; LL: Pt; UL: Pt; C: Pt; r: number; dx: number; dy: number }

const f = (n: number) => +n.toFixed(2);
const P = (p: Pt) => `${f(p[0])} ${f(p[1])}`;
function geo(cx: number, cy: number, r: number): Geo {
  const dx = r * 0.8660254, dy = r / 2;
  return { r, dx, dy, T: [cx, cy - r], UR: [cx + dx, cy - dy], LR: [cx + dx, cy + dy], B: [cx, cy + r], LL: [cx - dx, cy + dy], UL: [cx - dx, cy - dy], C: [cx, cy] };
}
const hexD = (g: Geo) => `M${P(g.T)}L${P(g.UR)}L${P(g.LR)}L${P(g.B)}L${P(g.LL)}L${P(g.UL)}Z`;
const faceM = (g: Geo, face: "left" | "right") =>
  face === "left"
    ? `matrix(${f(g.dx / 100)} ${f(g.dy / 100)} 0 ${f(g.r / 100)} ${P(g.UL)})`
    : `matrix(${f(g.dx / 100)} ${f(-g.dy / 100)} 0 ${f(g.r / 100)} ${P(g.C)})`;

const S = geo(25, 39, 19);
const W = geo(39, 25, 19);
const LETTER_C = "M69 31A26 26 0 1 0 69 69";
const LETTER_D = "M33 24V76H47A26 26 0 0 0 47 24Z";
const HIDDEN = (["T", "LL", "LR"] as const).map((k) => `M${P(W.C)}L${P(W[k])}`).join("");

/** intro: builds once. loop: rebuilds the twin every 2.4s (loaders, chrome). hero: builds once, then rebuilds only the twin and "Ditto" every 6s. */
type Motion = false | "intro" | "loop" | "hero";
const d = (s: number, dur?: number) => ({ "--d": `${s}s`, ...(dur ? { "--dur": `${dur}s` } : {}) }) as React.CSSProperties;

export function LogoMark({ className, motion = false, title }: { className?: string; motion?: Motion; title?: string }) {
  const uid = `cdl-${motion || "s"}`;
  return (
    <svg
      viewBox="0 0 64 64"
      className={cn("cd-logo size-5 overflow-visible", (motion === "intro" || motion === "hero") && "cd-logo-intro", motion === "hero" && "cd-logo-hero", motion === "loop" && "cd-logo-loop", className)}
      role={title ? "img" : undefined}
      aria-label={title}
      aria-hidden={title ? undefined : true}
    >
      <defs>
        <clipPath id={`${uid}-clip`}>
          <path d={hexD(S)} />
        </clipPath>
      </defs>
      <g className="cd-logo-twin">
        <path className="cd-draw" style={d(0.85, 0.85)} pathLength={1} fill="none" stroke="var(--cd-logo-fg)" strokeWidth="1.5" strokeLinejoin="round" d={hexD(W)} />
        {(["UL", "UR", "B"] as const).map((k, i) => (
          <path key={k} className="cd-draw" style={d(1.08 + i * 0.07, 0.45)} pathLength={1} fill="none" stroke="var(--cd-logo-fg)" strokeWidth="1.5" strokeLinecap="round" d={`M${P(W.C)}L${P(W[k])}`} />
        ))}
        <path className="cd-fade" style={d(1.35)} fill="none" stroke="var(--cd-logo-fg)" strokeWidth=".9" strokeDasharray="1.6 1.8" opacity=".55" d={HIDDEN} />
        <g transform={faceM(W, "right")}>
          <path className="cd-draw" style={d(1.45, 0.7)} pathLength={1} fill="none" stroke="var(--cd-logo-fg)" strokeWidth="6" strokeLinejoin="round" d={LETTER_D} />
        </g>
      </g>
      <path className="cd-fade" style={d(0.2)} fill="none" stroke="var(--cd-logo-gap, var(--cd-bg))" strokeWidth="4" strokeLinejoin="round" d={hexD(S)} />
      <g className="cd-face" style={{ ...d(0), "--tx": "0px", "--ty": "-7px" } as React.CSSProperties}>
        <path fill="var(--cd-logo-top)" d={`M${P(S.T)}L${P(S.UR)}L${P(S.C)}L${P(S.UL)}Z`} />
      </g>
      <g className="cd-face" style={{ ...d(0.08), "--tx": "-7px", "--ty": "4px" } as React.CSSProperties}>
        <path fill="var(--cd-logo-left)" d={`M${P(S.UL)}L${P(S.C)}L${P(S.B)}L${P(S.LL)}Z`} />
      </g>
      <g className="cd-face" style={{ ...d(0.16), "--tx": "7px", "--ty": "4px" } as React.CSSProperties}>
        <path fill="var(--cd-logo-right)" d={`M${P(S.C)}L${P(S.UR)}L${P(S.LR)}L${P(S.B)}Z`} />
      </g>
      <g transform={faceM(S, "left")}>
        <path className="cd-draw" style={d(0.55, 0.55)} pathLength={1} fill="none" stroke="var(--cd-logo-ink)" strokeWidth="14" strokeLinejoin="round" d={LETTER_C} />
      </g>
      {motion && (
        <>
          <g clipPath={`url(#${uid}-clip)`}>
            <path className="cd-sheen" style={d(1.9)} fill="var(--cd-logo-sheen)" d="M0 0H9L-1 64H-10Z" />
          </g>
          {(["T", "UR", "UL"] as const).map((k, i) => (
            <path key={k} className="cd-proj" style={d(0.55 + i * 0.06)} pathLength={1} fill="none" stroke="var(--cd-logo-accent)" strokeWidth=".7" d={`M${P(S[k])}L${P(W[k])}`} />
          ))}
          {(["T", "UR", "LR", "B", "LL", "UL", "C"] as const).map((k, i) => (
            <circle key={k} className="cd-dot" style={d(0.72 + i * 0.06)} cx={f(W[k][0])} cy={f(W[k][1])} r="1.15" fill="var(--cd-logo-accent)" />
          ))}
        </>
      )}
    </svg>
  );
}

/*
 * The lockup. As in the brand study, "Cyber" is solid and "Ditto" (the twin)
 * is built: it arrives as an outline and fills in. "intro" builds it once;
 * "loop" rebuilds it in step with every third build of the mark's twin.
 * Proportions are in em, so one lockup scales exactly onto another (the
 * landing hero docks into the header this way).
 */
export function Wordmark({ className, motion = false }: { className?: string; motion?: Motion }) {
  return (
    <span className={cn("font-display inline-flex items-center gap-[0.5em] font-semibold tracking-tight text-fg", className)}>
      <LogoMark className="-my-[0.25em] size-[1.8em]" motion={motion} />
      <span className="whitespace-nowrap">
        <span className={cn(motion && "cd-wm-cyber")}>Cyber</span>
        <span className={cn("font-bold", motion === "intro" && "cd-wm-ditto-intro", motion === "loop" && "cd-wm-ditto-loop", motion === "hero" && "cd-wm-ditto-hero")}>Ditto</span>
      </span>
    </span>
  );
}

/** A loading state: the mark keeps building its twin, with a label. */
export function BrandLoader({ label = "Loading", className }: { label?: string; className?: string }) {
  return (
    <div role="status" aria-live="polite" className={cn("flex flex-col items-center justify-center gap-4 py-16 text-center", className)}>
      <LogoMark motion="loop" className="size-14" />
      <p className="cd-loader-label text-sm text-subtle">{label}</p>
    </div>
  );
}
