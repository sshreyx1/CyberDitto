// The CyberDitto mark, "Cyber -> Ditto" (docs/brand/logo-cube-twin.html,
// option 1): a solid cube engraved with a C (the real machine) and a
// wireframe twin traced with a D (the copy). 64 x 64 user units.
//
// The console draws the same geometry in apps/web/components/shell/logo.tsx;
// keep the two in step.

const f = (n) => +n.toFixed(2);
const P = (p) => `${f(p[0])} ${f(p[1])}`;

export function geo(cx, cy, r) {
  const dx = r * 0.8660254, dy = r / 2;
  return { cx, cy, r, dx, dy, T: [cx, cy - r], UR: [cx + dx, cy - dy], LR: [cx + dx, cy + dy], B: [cx, cy + r], LL: [cx - dx, cy + dy], UL: [cx - dx, cy - dy], C: [cx, cy] };
}
const hexD = (g) => `M${P(g.T)}L${P(g.UR)}L${P(g.LR)}L${P(g.B)}L${P(g.LL)}L${P(g.UL)}Z`;
// Map a 100x100 letter box onto a cube face (isometric skew).
const faceM = (g, face) => face === "left"
  ? `matrix(${f(g.dx / 100)} ${f(g.dy / 100)} 0 ${f(g.r / 100)} ${P(g.UL)})`
  : `matrix(${f(g.dx / 100)} ${f(-g.dy / 100)} 0 ${f(g.r / 100)} ${P(g.C)})`;
const LETTER = { C: "M69 31A26 26 0 1 0 69 69", D: "M33 24V76H47A26 26 0 0 0 47 24Z" };

export const SOLID = geo(25, 39, 19);
export const WIRE = geo(39, 25, 19);

/** Dark and light palettes, from the console's tokens (packages/ui). */
export const LOGO = {
  dark: { fg: "#f1f2ee", accent: "#b3ee55", top: "#dbff92", left: "#b3ee55", right: "#6aae31", inkL: "#53932d", inkR: "#316a23", sheen: "rgba(255,255,255,0.38)", gap: "#0d1117" },
  light: { fg: "#131a15", accent: "#579400", top: "#3b7a35", left: "#14361d", right: "#072010", inkL: "#47872d", inkR: "#296124", sheen: "rgba(255,255,255,0.22)", gap: "#ffffff" },
};

/**
 * The mark's SVG elements. With animate, each element carries a class and
 * a --d start time for the build-in choreography in LOGO_CSS. With loop as
 * well, the twin's parts are tagged "tw" so LOOP_CSS keeps rebuilding the
 * twin after the build-in, as the console's looping mark does.
 */
export function logoMark(pal, { uid = "m", animate = false, loop = false } = {}) {
  const s = SOLID, w = WIRE;
  const a = (cls, d, extra = "", twin = false) => (animate ? ` class="${cls}${twin && loop ? " tw" : ""}" style="--d:${d}s${extra}"` : "");
  const tw = loop ? " tw" : "";
  const dots = animate
    ? ["T", "UR", "LR", "B", "LL", "UL", "C"].map((k, i) => `<circle class="dot${tw}" style="--d:${(0.72 + i * 0.06).toFixed(2)}s" cx="${f(w[k][0])}" cy="${f(w[k][1])}" r="1.15" fill="${pal.accent}"/>`).join("")
    : "";
  const rays = animate
    ? ["T", "UR", "UL"].map((k, i) => `<path class="proj${tw}" style="--d:${(0.55 + i * 0.06).toFixed(2)}s" pathLength="1" fill="none" stroke="${pal.accent}" stroke-width=".7" d="M${P(s[k])}L${P(w[k])}"/>`).join("")
    : "";
  const edges = ["UL", "UR", "B"].map((k, i) => `<path${a("draw", (1.08 + i * 0.07).toFixed(2), ";--dur:.45s", true)} pathLength="1" fill="none" stroke="${pal.fg}" stroke-width="1.5" stroke-linecap="round" d="M${P(w.C)}L${P(w[k])}"/>`).join("");
  const hidden = ["T", "LL", "LR"].map((k) => `M${P(w.C)}L${P(w[k])}`).join("");
  return `
  <defs><clipPath id="cl${uid}"><path d="${hexD(s)}"/></clipPath></defs>
  <path${a("draw", ".85", ";--dur:.85s", true)} pathLength="1" fill="none" stroke="${pal.fg}" stroke-width="1.5" stroke-linejoin="round" d="${hexD(w)}"/>
  ${edges}
  <path${a("fade", "1.35", "", true)} fill="none" stroke="${pal.fg}" stroke-width=".9" stroke-dasharray="1.6 1.8" opacity=".55" d="${hidden}"/>
  <g transform="${faceM(w, "right")}"><path${a("draw", "1.45", ";--dur:.7s", true)} pathLength="1" fill="none" stroke="${pal.fg}" stroke-width="6" stroke-linejoin="round" d="${LETTER.D}"/></g>
  <path${a("fade", ".2")} fill="none" stroke="${pal.gap}" stroke-width="4" stroke-linejoin="round" d="${hexD(s)}"/>
  <g${a("face", "0", ";--tx:0px;--ty:-7px")}><path fill="${pal.top}" d="M${P(s.T)}L${P(s.UR)}L${P(s.C)}L${P(s.UL)}Z"/></g>
  <g${a("face", ".08", ";--tx:-7px;--ty:4px")}><path fill="${pal.left}" d="M${P(s.UL)}L${P(s.C)}L${P(s.B)}L${P(s.LL)}Z"/></g>
  <g${a("face", ".16", ";--tx:7px;--ty:4px")}><path fill="${pal.right}" d="M${P(s.C)}L${P(s.UR)}L${P(s.LR)}L${P(s.B)}Z"/></g>
  <g transform="${faceM(s, "left")}"><path${a("draw", ".55", ";--dur:.55s")} pathLength="1" fill="none" stroke="${pal.inkL}" stroke-width="14" stroke-linejoin="round" d="${LETTER.C}"/></g>
  <g clip-path="url(#cl${uid})"><path${animate ? ` class="sheen" style="--d:1.9s"` : ` opacity="0"`} fill="${pal.sheen}" d="M0 0H9L-1 64H-10Z"/></g>
  ${rays}${dots}`;
}

/** Keyframes for logoMark({ animate: true }). */
export const LOGO_CSS = `
  :root { --ease: cubic-bezier(.2,.8,.2,1); --spring: cubic-bezier(.2,.9,.3,1.2); }
  .face { animation: face .7s var(--spring) var(--d) both; }
  @keyframes face { from { transform: translate(var(--tx), var(--ty)); opacity: 0; } 40% { opacity: 1; } }
  .draw { stroke-dasharray: 1; animation: draw var(--dur, .8s) var(--ease) var(--d) both; }
  @keyframes draw { from { stroke-dashoffset: 1; } to { stroke-dashoffset: 0; } }
  .proj { opacity: 0; stroke-dasharray: 1; animation: proj 1.15s var(--ease) var(--d) both; }
  @keyframes proj { 0% { stroke-dashoffset: 1; opacity: 1; } 50% { stroke-dashoffset: 0; opacity: 1; } 100% { stroke-dashoffset: -1; opacity: 0; } }
  .dot { opacity: 0; transform-box: fill-box; transform-origin: center; animation: dot 1.7s var(--ease) var(--d) both; }
  @keyframes dot { 0% { opacity: 0; transform: scale(0); } 12% { opacity: 1; transform: scale(1.7); } 25%, 70% { opacity: 1; transform: scale(1); } 100% { opacity: 0; transform: scale(0); } }
  .fade { animation: fade .5s ease var(--d) both; }
  @keyframes fade { from { opacity: 0; } }
  .sheen { transform: translateX(-40px); animation: sheen 9s cubic-bezier(.5,0,.3,1) var(--d) infinite; }
  @keyframes sheen { 0% { transform: translateX(-40px); } 11%, 100% { transform: translateX(72px); } }
  @media (prefers-reduced-motion: reduce) { * { animation: none !important; } .dot, .proj { opacity: 0; } }
`;

/**
 * With logoMark({ animate: true, loop: true }): after the build-in the twin
 * fades, the projection rays fire again and the wireframe redraws, every
 * 4.8 s. Add after LOGO_CSS.
 */
export const LOOP_CSS = `
  .tw.draw { animation: draw var(--dur, .8s) var(--ease) var(--d) both, tw-redraw 4.8s var(--ease) calc(var(--d) + 2.2s) infinite; }
  @keyframes tw-redraw { 0%, 6% { stroke-dashoffset: 0; opacity: 1; } 14% { stroke-dashoffset: 0; opacity: 0; } 15% { stroke-dashoffset: 1; opacity: 1; } 45%, 100% { stroke-dashoffset: 0; opacity: 1; } }
  .tw.fade { animation: fade .5s ease var(--d) both, tw-blink 4.8s ease calc(var(--d) + 2.2s) infinite; }
  @keyframes tw-blink { 0%, 6% { opacity: .55; } 14%, 40% { opacity: 0; } 55%, 100% { opacity: .55; } }
  .tw.proj { animation: proj 1.15s var(--ease) var(--d) both, tw-proj 4.8s var(--ease) calc(var(--d) + 2.4s) infinite; }
  @keyframes tw-proj { 0%, 10% { stroke-dashoffset: 1; opacity: 0; } 11% { stroke-dashoffset: 1; opacity: 1; } 22% { stroke-dashoffset: 0; opacity: 1; } 34%, 100% { stroke-dashoffset: -1; opacity: 0; } }
  .tw.dot { animation: dot 1.7s var(--ease) var(--d) both, tw-dot 4.8s var(--ease) calc(var(--d) + 2.4s) infinite; }
  @keyframes tw-dot { 0%, 18% { opacity: 0; transform: scale(0); } 24% { opacity: 1; transform: scale(1.7); } 30%, 50% { opacity: 1; transform: scale(1); } 62%, 100% { opacity: 0; transform: scale(0); } }
`;
