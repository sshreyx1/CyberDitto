// Draws the README banner: the animated CyberDitto mark, wordmark and
// tagline, with a transparent background so it sits on GitHub's own page.
//
//   node scripts/readme-media/banner.mjs
//
// Writes docs/images/banner-dark.svg (GitHub dark mode, the default) and
// banner-light.svg. GitHub plays CSS animations inside SVG images.
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { LOGO, LOGO_CSS, logoMark } from "./logo.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "../..");
// The words, outlined in the site's fonts (see glyphs.py): GitHub shows
// README images as <img>, which can't load web fonts.
const G = JSON.parse(readFileSync(path.join(here, "glyphs.json"), "utf8"));

const TEXT = {
  dark: { fg: "#f1f2ee", muted: "#b9c0ba", subtle: "#7d857f", line: "#2c333a", accent: "#b3ee55" },
  light: { fg: "#131a15", muted: "#3d4740", subtle: "#6b736d", line: "#d5d9d3", accent: "#4d8a00" },
};

/** One outlined run at a font size, baseline at (x, y). */
const glyphs = (key, x, y, size, attrs = "") =>
  `<path transform="translate(${x.toFixed(1)} ${y}) scale(${size / 1000})" d="${G[key].d}" ${attrs}/>`;
const width = (key, size) => (G[key].width * size) / 1000;

// The loop, as the site, the sign-in page and the console name it.
const STEPS = ["collect", "twin", "assess", "attack", "fix", "re-test"];
const CYCLE = 6.4; // seconds for one pass along the step rail
const RAIL_START = 2.5; // after the mark and wordmark have built in
const RAIL_DRAW = 0.7; // share of the cycle the pulse takes to cross

export function bannerSVG(theme) {
  const pal = LOGO[theme], t = TEXT[theme];
  const W = 930, H = 340;

  // Wordmark, as the site sets it: "Cyber" 600, "Ditto" 800.
  const X = 316, WM = 96;
  const dittoX = X + width("cyber", WM) - 0.045 * WM;

  // The loop as a rail under the whole lockup: a pulse crosses it and lights
  // each step in turn. It spans the banner from the mark's left edge to the
  // same margin on the right, so all six labels have room at README width.
  // Each label is centred under its dot, the first and last inset to fit.
  const M = 34, NS = 13, LS = 16, NG = 8;
  const labelW = (i) => width(String(i + 1).padStart(2, "0"), NS) + NG + width(STEPS[i], LS);
  const x0 = M + labelW(0) / 2, x1 = W - M - labelW(STEPS.length - 1) / 2, ry = 290;
  const gap = (x1 - x0) / (STEPS.length - 1);
  let nodes = "", keys = "";
  STEPS.forEach((k, i) => {
    const cx = x0 + i * gap;
    const n = String(i + 1).padStart(2, "0");
    const lw = labelW(i);
    const lx = Math.min(Math.max(cx - lw / 2, M), W - M - lw);
    const label = (fill, nfill) => `${glyphs(n, lx, ry + 32, NS, `fill="${nfill}"`)}${glyphs(k, lx + width(n, NS) + NG, ry + 32, LS, `fill="${fill}"`)}`;
    const on = ((RAIL_DRAW * i) / (STEPS.length - 1)) * 100;
    keys += `@keyframes n${i} { 0%, ${on.toFixed(1)}% { opacity: 0; } ${(on + 3).toFixed(1)}%, 86% { opacity: 1; } 95%, 100% { opacity: 0; } }
  .n${i} { opacity: 0; animation: n${i} ${CYCLE}s linear ${RAIL_START}s infinite; }\n  `;
    nodes += `
  <g><circle cx="${cx}" cy="${ry}" r="5" fill="${pal.gap}" stroke="${t.subtle}" stroke-width="1.5"/>${label(t.muted, t.subtle)}</g>
  <g class="n${i}"><circle cx="${cx}" cy="${ry}" r="12" fill="${t.accent}" opacity=".18"/><circle cx="${cx}" cy="${ry}" r="5.5" fill="${t.accent}"/>${label(t.fg, t.accent)}</g>`;
  });

  return `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="CyberDitto: attack your twin, not your production. Collect, twin, assess, attack, fix, re-test.">
<style>${LOGO_CSS}
  .wm-c { animation: rise .7s var(--ease) 1.3s both; }
  /* "Ditto" is the twin, so it is built like one: its outline is traced,
     then it fills, once, as in the brand study (docs/brand/logo-cube-twin.html). */
  .wm-d .fill { fill: ${t.fg}; fill-opacity: 0; animation: twinfill .6s ease 2.6s both; }
  .wm-d .edge { fill: none; stroke: ${t.fg}; stroke-dasharray: 1; stroke-dashoffset: 1; animation: twintrace 1.6s cubic-bezier(.45,0,.25,1) 1.55s both; }
  @keyframes twintrace { 0% { stroke-dashoffset: 1; stroke-opacity: 1; } 65% { stroke-dashoffset: 0; stroke-opacity: 1; } 100% { stroke-dashoffset: 0; stroke-opacity: 0; } }
  @keyframes twinfill { to { fill-opacity: 1; } }
  @keyframes rise { from { opacity: 0; transform: translateY(10px); } }
  .tag { animation: rise .7s var(--ease) 1.9s both; }
  .rail { animation: fade .6s ease 2.2s both; }
  .pulse { stroke-dasharray: 1; stroke-dashoffset: 1; animation: pulse ${CYCLE}s cubic-bezier(.45,0,.25,1) ${RAIL_START}s infinite; }
  @keyframes pulse { 0% { stroke-dashoffset: 1; opacity: 1; } ${RAIL_DRAW * 100}% { stroke-dashoffset: 0; opacity: 1; } 86% { stroke-dashoffset: 0; opacity: 1; } 95%, 100% { stroke-dashoffset: 0; opacity: 0; } }
  ${keys}@media (prefers-reduced-motion: reduce) { .wm-d .fill { animation: none; fill-opacity: 1; } .wm-d .edge { animation: none; stroke-opacity: 0; } ${STEPS.map((_, i) => `.n${i}`).join(", ")} { opacity: 1; } .pulse { stroke-dashoffset: 0; } }
</style>
<svg x="34" y="36" width="228" height="228" viewBox="0 0 64 64" overflow="visible">${logoMark(pal, { uid: theme, animate: true })}</svg>
<g class="wm-c">${glyphs("cyber", X, 140, WM, `fill="${t.fg}"`)}</g>
<g class="wm-d" transform="translate(${dittoX.toFixed(1)} 140) scale(${WM / 1000})" stroke-width="${(1.4 / (WM / 1000)).toFixed(1)}" stroke-linejoin="round">
  <path class="fill" d="${G.ditto.d}"/>
  ${G.ditto.d.split(/(?=M)/).map((sub) => `<path class="edge" pathLength="1" d="${sub}"/>`).join("")}
</g>
<g class="tag">${glyphs("tagline", X + 3, 186, 25, `fill="${t.muted}"`)}</g>
<g class="rail">
  <path d="M${x0} ${ry}H${x1}" stroke="${t.line}" stroke-width="1.5"/>
  <path class="pulse" pathLength="1" d="M${x0} ${ry}H${x1}" stroke="${t.accent}" stroke-width="2" stroke-linecap="round"/>${nodes}
</g>
</svg>`;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = path.join(root, "docs/images");
  mkdirSync(out, { recursive: true });
  for (const theme of ["dark", "light"]) writeFileSync(path.join(out, `banner-${theme}.svg`), bannerSVG(theme));
  // The console's favicon: the mark alone on a transparent background, so
  // it sits seamlessly on any tab bar. Where the front cube overlaps the
  // back one, the back lines are masked out (not painted over), and the
  // wireframe follows the browser's light or dark theme.
  const GAP = "#ff00ff";
  const mark = logoMark({ ...LOGO.dark, fg: "currentColor", gap: GAP }, { uid: "i" });
  const gapRe = new RegExp(`<path[^>]*stroke="${GAP}"[^>]*d="([^"]+)"[^>]*/>`);
  const m = mark.match(gapRe);
  if (!m) throw new Error("favicon: the gap outline was not found in the mark");
  const defsEnd = mark.indexOf("</defs>") + "</defs>".length;
  const back = mark.slice(defsEnd, m.index);
  const front = mark.slice(m.index + m[0].length);
  const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><style>svg{color:${LOGO.light.fg}}@media (prefers-color-scheme:dark){svg{color:${LOGO.dark.fg}}}</style>${mark.slice(0, defsEnd).replace("</defs>", `<mask id="igap" maskUnits="userSpaceOnUse" x="0" y="0" width="64" height="64"><rect width="64" height="64" fill="#fff"/><path d="${m[1]}" fill="#000" stroke="#000" stroke-width="4" stroke-linejoin="round"/></mask></defs>`)}<g mask="url(#igap)">${back}</g>${front}</svg>`;
  writeFileSync(path.join(root, "apps/web/app/icon.svg"), icon);
  console.log("wrote docs/images/banner-dark.svg, banner-light.svg and apps/web/app/icon.svg");
}
