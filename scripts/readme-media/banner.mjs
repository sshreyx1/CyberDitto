// Draws the README banner: the animated CyberDitto mark, wordmark and
// tagline, with a transparent background so it sits on GitHub's own page.
//
//   node scripts/readme-media/banner.mjs
//
// Writes docs/images/banner-dark.svg (GitHub dark mode, the default) and
// banner-light.svg. GitHub plays CSS animations inside SVG images.
import { writeFileSync, mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { LOGO, LOGO_CSS, logoMark } from "./logo.mjs";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");
const SANS = "'Segoe UI', 'Inter', 'Helvetica Neue', Arial, sans-serif";
const MONO = "'Cascadia Mono', 'SF Mono', Consolas, monospace";

const TEXT = {
  dark: { fg: "#f1f2ee", muted: "#b9c0ba", subtle: "#99a19b", accent: "#b3ee55", chip: "rgba(179,238,85,0.10)", chipLine: "rgba(179,238,85,0.35)" },
  light: { fg: "#131a15", muted: "#3d4740", subtle: "#555d57", accent: "#3f7a00", chip: "rgba(87,148,0,0.08)", chipLine: "rgba(87,148,0,0.35)" },
};

export function bannerSVG(theme) {
  const pal = LOGO[theme], t = TEXT[theme];
  const W = 930, H = 300;
  const steps = ["Scan", "Twin", "Attack", "Fix", "Re-test"];
  let chips = "", x = 352;
  steps.forEach((s, i) => {
    const w = s.length * 8.6 + 26;
    chips += `<g class="chip" style="--d:${(2.3 + i * 0.12).toFixed(2)}s">
      <rect x="${x}" y="214" width="${w}" height="28" rx="14" fill="${t.chip}" stroke="${t.chipLine}"/>
      <text x="${x + w / 2}" y="233" text-anchor="middle" font-family="${MONO}" font-size="13" fill="${t.accent}">${s}</text></g>`;
    if (i < steps.length - 1) chips += `<text class="chip" style="--d:${(2.36 + i * 0.12).toFixed(2)}s" x="${x + w + 9}" y="233" font-family="${MONO}" font-size="13" fill="${t.subtle}" text-anchor="middle">→</text>`;
    x += w + 18;
  });
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="CyberDitto: attack the twin, not your production">
<style>${LOGO_CSS}
  .wm-c { animation: rise .6s var(--ease) 1.5s both; }
  .wm-d { animation: twinfill 1.1s var(--ease) 1.7s both; }
  @keyframes rise { from { opacity: 0; transform: translateX(-10px); } }
  @keyframes twinfill {
    0% { opacity: 0; fill: transparent; stroke: ${t.fg}; }
    45% { opacity: 1; fill: transparent; stroke: ${t.fg}; }
    100% { fill: ${t.fg}; stroke: transparent; }
  }
  .tag { animation: rise .7s var(--ease) 2s both; }
  .chip { animation: fade .5s ease var(--d) both; }
</style>
<svg x="40" y="34" width="232" height="232" viewBox="0 0 64 64" overflow="visible">${logoMark(pal, { uid: theme, animate: true })}</svg>
<text x="342" y="138" font-family="${SANS}" font-size="78" font-weight="700" letter-spacing="-2.5">
  <tspan class="wm-c" fill="${t.fg}">Cyber</tspan><tspan class="wm-d" fill="${t.fg}" stroke-width="1.2">Ditto</tspan>
</text>
<text class="tag" x="346" y="184" font-family="${SANS}" font-size="25" fill="${t.muted}">Attack the twin, not your production.</text>
${chips}
</svg>`;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = path.join(root, "docs/images");
  mkdirSync(out, { recursive: true });
  for (const theme of ["dark", "light"]) writeFileSync(path.join(out, `banner-${theme}.svg`), bannerSVG(theme));
  // The console's favicon: the mark on a rounded ink square.
  const ink = "#0a0e0c";
  const icon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><rect width="64" height="64" rx="14" fill="${ink}"/><svg x="5" y="5" width="54" height="54" viewBox="0 0 64 64">${logoMark({ ...LOGO.dark, gap: ink }, { uid: "i" })}</svg></svg>`;
  writeFileSync(path.join(root, "apps/web/app/icon.svg"), icon);
  console.log("wrote docs/images/banner-dark.svg, banner-light.svg and apps/web/app/icon.svg");
}
