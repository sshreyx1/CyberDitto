// Draws docs/images/architecture.svg: the deployed system, animated.
// A scan travels through it step by step with a caption, an API replica
// fails and the load balancer routes around it, the worker's lease beats,
// and the lab's isolation boundary marches. GitHub plays SMIL and CSS
// animation inside SVG images. A static PNG is written too.
//
//   node scripts/readme-media/architecture.mjs
//
// Colours are the console's dark palette (packages/ui), on GitHub's dark
// page colour so the diagram sits on the README.
import { writeFileSync, mkdirSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { LOGO, logoMark } from "./logo.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "../..");
const require = createRequire(path.join(root, "apps/web/package.json"));

// sharp ships with Next.js; load it from the workspace without adding a
// dependency.
export function loadSharp() {
  try {
    return require("sharp");
  } catch {
    const store = path.join(root, "node_modules/.pnpm");
    const dir = readdirSync(store).find((d) => d.startsWith("sharp@"));
    if (!dir) throw new Error("sharp not found: run pnpm install first");
    return createRequire(path.join(store, dir, "node_modules/sharp/package.json"))("sharp");
  }
}

export const C = {
  bg: "#0d1117",
  panel: "#10161a",
  card: "#151c1d",
  card2: "#1a2322",
  line: "#253030",
  lineStrong: "#36463f",
  fg: "#f1f2ee",
  muted: "#b9c0ba",
  subtle: "#8f9892",
  lime: "#b3ee55",
  limeSoft: "rgba(179,238,85,0.12)",
  red: "#fa676e",
  redSoft: "rgba(250,103,110,0.10)",
  amber: "#eebb58",
  amberSoft: "rgba(238,187,88,0.16)",
  blue: "#60bdeb",
  blueSoft: "rgba(96,189,235,0.10)",
};
export const SANS = "'Segoe UI', Inter, 'Helvetica Neue', Arial, sans-serif";
export const MONO = "'Cascadia Mono', 'SF Mono', Consolas, monospace";

export const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

export function text(x, y, s, { size = 14, fill = C.fg, weight = 400, anchor = "start", font = SANS, opacity = 1, extra = "" } = {}) {
  return `<text x="${x}" y="${y}" font-family="${font}" font-size="${size}" font-weight="${weight}" fill="${fill}" text-anchor="${anchor}"${opacity !== 1 ? ` opacity="${opacity}"` : ""}${extra}>${esc(s)}</text>`;
}

export function box(x, y, w, h, { fill = C.card, stroke = C.line, r = 12, dash = "", sw = 1.2, extra = "" } = {}) {
  return `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}" stroke="${stroke}" stroke-width="${sw}"${dash ? ` stroke-dasharray="${dash}"` : ""}${extra}/>`;
}

// ---- icons (24x24 line glyphs) ----
const ICON = {
  browser: "M3 5h18v14H3zM3 9h18M6 7h.01M8.5 7h.01",
  pc: "M3 4h18v12H3zM8 20h8M12 16v4",
  person: "M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21a8 8 0 0 1 16 0",
  lb: "M12 3v6M12 9l-7 6M12 9l7 6M12 9v6M3 15h4v5H3zM10 15h4v5h-4zM17 15h4v5h-4z",
  web: "M4 4h16v16H4zM4 9h16M9 9v11",
  db: "M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3zM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3",
  lab: "M12 3l8 4.5v9L12 21l-8-4.5v-9zM12 12l8-4.5M12 12v9M12 12L4 7.5",
  vm: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z",
  spark: "M12 3v4M12 17v4M3 12h4M17 12h4M6 6l2.5 2.5M15.5 15.5L18 18M6 18l2.5-2.5M15.5 8.5L18 6",
  lock: "M6 11h12v10H6zM9 11V7a3 3 0 0 1 6 0v4",
};
const icon = (name, x, y, color, size = 22) =>
  `<g transform="translate(${x} ${y}) scale(${size / 24})"><path d="${ICON[name]}" fill="none" stroke="${color}" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></g>`;

// A node card: icon, title, short lines.
function node(x, y, w, h, ic, title, lines, color, { fill = C.card } = {}) {
  let s = box(x, y, w, h, { fill });
  s += `<rect x="${x + 14}" y="${y + 14}" width="38" height="38" rx="10" fill="${color}" fill-opacity=".12"/>`;
  s += icon(ic, x + 22, y + 22, color);
  s += text(x + 64, y + 32, title, { size: 15.5, weight: 600 });
  lines.forEach((l, i) => (s += text(x + 64, y + 52 + i * 18, l, { size: 12.5, fill: C.muted })));
  return s;
}

function wire(id, d, color = C.lineStrong, { dash = "" } = {}) {
  return `<path id="${id}" d="${d}" fill="none" stroke="${color}" stroke-width="1.6"${dash ? ` stroke-dasharray="${dash}"` : ""}/>`;
}

const T = 14; // seconds in one loop of the story
const kt = (t) => (Math.min(Math.max(t, 0.001), T - 0.001) / T).toFixed(4);

// A packet that travels path id between t0 and t1 of each loop.
function packet(id, t0, t1, color, { reverse = false, r = 5 } = {}) {
  const keyPoints = reverse ? "1;1;0;0" : "0;0;1;1";
  const times = `0;${kt(t0)};${kt(t1)};1`;
  const vis = `0;${kt(t0 - 0.01)};${kt(t0)};${kt(t1)};${kt(t1 + 0.01)};1`;
  const motion = `<animateMotion dur="${T}s" repeatCount="indefinite" calcMode="linear" keyPoints="${keyPoints}" keyTimes="${times}"><mpath href="#${id}"/></animateMotion>`;
  const fade = `<animate attributeName="opacity" dur="${T}s" repeatCount="indefinite" values="0;0;1;1;0;0" keyTimes="${vis}"/>`;
  return `<g opacity="0"><circle r="${r * 2.4}" fill="${color}" opacity=".22"/><circle r="${r}" fill="${color}"/>${motion}${fade}</g>`;
}

// Visible only between t0 and t1 of each loop.
const during = (t0, t1) =>
  `<animate attributeName="opacity" dur="${T}s" repeatCount="indefinite" values="0;0;1;1;0;0" keyTimes="0;${kt(t0 - 0.15)};${kt(t0)};${kt(t1)};${kt(t1 + 0.15)};1"/>`;

// The story: [start, end, path, colour, reverse, caption].
const STORY = [
  [0.3, 1.3, "pPC", C.blue, false, "1   A read-only collector uploads the PC's security settings over HTTPS"],
  [1.3, 2.0, "pLB2", C.lime, false, null],
  [2.0, 2.8, "pAPI", C.amber, false, "2   Any API replica stores the scan under row-level security and enqueues a job"],
  [2.8, 3.6, "pClaim", C.amber, false, "3   A worker claims the job with a renewable lease (SKIP LOCKED)"],
  [3.6, 5.6, "pLab", C.red, false, "4   It sends labd an Ed25519-signed job over mutual TLS"],
  [5.6, 6.2, "pTwin", C.red, false, null],
  [7.8, 8.4, "pTwin", C.red, true, "6   Evidence comes back and the twin is reverted to its sealed disk"],
  [8.4, 10.4, "pLab", C.red, true, null],
  [10.4, 11.2, "pClaim", C.amber, true, null],
  [11.2, 11.9, "pAPI", C.amber, true, "7   Results are stored and the console streams them live"],
  [11.9, 12.5, "pLB2", C.lime, true, null],
  [12.5, 13.3, "pBR", C.lime, true, null],
];

export function architectureSVG({ animate = true } = {}) {
  const W = 1600, H = 920;
  let s = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="CyberDitto deployed architecture">`;
  s += `<style>
    .march { animation: march 1.2s linear infinite; }
    @keyframes march { to { stroke-dashoffset: -24; } }
    .beat { transform-box: fill-box; transform-origin: center; animation: beat 1.6s ease-out infinite; }
    @keyframes beat { 0% { transform: scale(.6); opacity: .9; } 100% { transform: scale(2.6); opacity: 0; } }
    .attack { opacity: 0; animation: attack ${T}s linear infinite; }
    @keyframes attack { 0%, 44% { opacity: 0; } 45%, 54% { opacity: 1; } 47%, 51% { opacity: .35; } 55%, 100% { opacity: 0; } }
    @media (prefers-reduced-motion: reduce) { * { animation: none !important; } }
  </style>`;
  s += box(0.5, 0.5, W - 1, H - 1, { fill: C.bg, stroke: C.line, r: 20 });

  // Header.
  s += `<svg x="40" y="28" width="58" height="58" viewBox="0 0 64 64" overflow="visible">${logoMark({ ...LOGO.dark, gap: C.bg }, { uid: "arch" })}</svg>`;
  s += text(114, 60, "How CyberDitto is deployed", { size: 28, weight: 700 });
  s += text(114, 86, "Scan a real PC, rebuild it as an isolated twin, attack the twin, prove the fix. Attack tooling never touches the real machine.", { size: 14.5, fill: C.muted });

  // Lanes.
  const lanes = [
    [40, 260, "PEOPLE AND MACHINES"],
    [320, 250, "EDGE"],
    [590, 330, "CONTROL PLANE · STATELESS"],
    [940, 280, "DATA"],
    [1240, 320, "ISOLATED LAB HOST · KVM"],
  ];
  for (const [x, w, label] of lanes) {
    s += box(x, 120, w, 640, { fill: C.panel, stroke: C.line, r: 16 });
    s += text(x + 18, 150, label, { size: 11.5, fill: C.subtle, weight: 600, font: MONO, extra: ` letter-spacing="1"` });
  }

  // Wires first, so cards sit on top of them.
  s += wire("pBR", "M270 222 C 300 222 310 300 340 300");
  s += wire("pPC", "M270 392 C 305 392 305 320 340 320");
  s += wire("pAP", "M270 562 C 305 562 305 340 340 340");
  s += wire("pWeb", "M270 238 C 300 238 310 520 340 520", C.line);
  s += wire("pLB1", "M560 300 C 590 300 590 222 610 222");
  s += wire("pLB2", "M560 310 C 590 310 590 284 610 284");
  s += wire("pLB3", "M560 320 C 590 320 590 346 610 346");
  s += wire("pAPI", "M900 284 C 930 284 930 240 960 240");
  s += wire("pClaim", "M960 470 C 930 470 930 492 900 492");
  s += wire("pLab", "M900 554 H 925 Q 935 554 935 564 V 772 Q 935 782 945 782 H 1555 Q 1565 782 1565 772 V 250 Q 1565 240 1555 240 H 1540", C.red);
  s += wire("pTwin", "M1400 296 V 414", C.red);
  s += wire("pModel", "M900 300 C 925 300 930 690 960 690", C.line, { dash: "4 5" });

  // People and machines.
  s += node(60, 176, 210, 92, "browser", "Browser", ["Console and site", "HttpOnly __Host- cookie"], C.blue);
  s += node(60, 346, 210, 92, "pc", "Windows PC", ["collector.exe, read-only", "~950 settings, no content"], C.blue);
  s += node(60, 516, 210, 92, "person", "Approver", ["Only role that can attack", "Kill switch any time"], C.blue);
  s += text(60, 650, "Owner setup needs a one-time code;", { size: 12, fill: C.subtle });
  s += text(60, 668, "AI clients (MCP) get read-only tokens.", { size: 12, fill: C.subtle });

  // Edge.
  s += node(340, 256, 220, 112, "lb", "Load balancer", ["TLS 1.3 + HSTS", "Only /readyz-healthy", "replicas get traffic"], C.lime);
  s += node(340, 470, 220, 100, "web", "Console", ["Next.js, strict CSP", "Same origin as /api"], C.lime);

  // Control plane: API replicas and workers.
  s += text(610, 186, "API  ×  N", { size: 13, weight: 600, fill: C.lime, font: MONO });
  s += text(900, 186, "autoscaled 2–6", { size: 12, fill: C.subtle, anchor: "end" });
  for (let i = 0; i < 3; i++) {
    const y = 198 + i * 62;
    const down = i === 2 && animate;
    const dim = down ? `<animate attributeName="opacity" dur="${T}s" repeatCount="indefinite" values="1;1;.35;.35;1;1" keyTimes="0;${kt(3)};${kt(3.3)};${kt(8.5)};${kt(8.8)};1"/>` : "";
    s += `<g>${dim}`;
    s += box(610, y, 290, 50, { fill: C.card });
    s += text(630, y + 30, `api-${i + 1}`, { size: 13.5, font: MONO, weight: 600 });
    s += text(700, y + 30, "RBAC · preflight · enqueue", { size: 12, fill: C.muted });
    s += `<circle cx="884" cy="${y + 25}" r="5" fill="${C.lime}">${down ? `<animate attributeName="fill" dur="${T}s" repeatCount="indefinite" values="${C.lime};${C.lime};${C.red};${C.red};${C.lime};${C.lime}" keyTimes="0;${kt(3)};${kt(3.05)};${kt(8.5)};${kt(8.55)};1"/>` : ""}</circle>`;
    s += `</g>`;
  }
  if (animate) {
    s += `<g opacity="0">${during(3.3, 8.5)}`;
    s += box(712, 386, 188, 24, { fill: C.redSoft, stroke: "none", r: 12 });
    s += text(806, 402, "api-3 down: routed around", { size: 11.5, fill: C.red, anchor: "middle", font: MONO });
    s += `</g>`;
  }
  s += text(610, 448, "Worker  ×  M", { size: 13, weight: 600, fill: C.lime, font: MONO });
  s += text(900, 448, "90 s renewable lease", { size: 12, fill: C.subtle, anchor: "end" });
  for (let i = 0; i < 2; i++) {
    const y = 462 + i * 62;
    s += box(610, y, 290, 50, { fill: C.card });
    s += text(630, y + 30, `worker-${i + 1}`, { size: 13.5, font: MONO, weight: 600 });
    s += text(730, y + 30, "builds twins · runs attacks", { size: 12, fill: C.muted });
    s += `<circle cx="884" cy="${y + 25}" r="5" fill="${C.lime}"/>`;
    if (animate) s += `<circle class="beat" style="animation-delay:${i * 0.8}s" cx="884" cy="${y + 25}" r="5" fill="none" stroke="${C.lime}" stroke-width="1.5"/>`;
  }
  s += box(610, 600, 290, 140, { fill: C.limeSoft, stroke: "none" });
  s += text(628, 626, "How it fails safely", { size: 14, weight: 600, fill: C.lime });
  [
    "Replica dies: balancer routes around it",
    "Worker dies: lease lapses, twin reverted,",
    "   and the attack is never re-run by itself",
    "Deploy: jobs drain, then stop and revert",
    "Lab not isolated: preflight fails closed",
  ].forEach((l, i) => (s += text(628, 650 + i * 19, l, { size: 12.2, fill: C.fg })));

  // Data.
  s += node(960, 176, 240, 110, "db", "PostgreSQL", ["Single source of truth", "Row-level security per", "workspace"], C.amber);
  s += box(960, 306, 240, 222, { fill: C.card });
  s += text(978, 334, "jobs  (the queue)", { size: 13, font: MONO, weight: 600, fill: C.amber });
  ["twin.build", "emulation.run", "twin.build", "verify.fix"].forEach((name, i) => {
    const y = 350 + i * 42;
    const anim = animate && i === 0
      ? `<animate attributeName="fill" dur="${T}s" repeatCount="indefinite" values="${C.card2};${C.card2};${C.amberSoft};${C.amberSoft};${C.card2};${C.card2}" keyTimes="0;${kt(2.6)};${kt(2.8)};${kt(3.5)};${kt(3.7)};1"/>`
      : "";
    s += `<rect x="976" y="${y}" width="208" height="32" rx="8" fill="${C.card2}" stroke="${C.line}">${anim}</rect>`;
    s += text(990, y + 21, name, { size: 12, font: MONO, fill: C.fg });
    s += text(1172, y + 21, ["claimed", "queued", "done", "queued"][i], { size: 11, fill: C.subtle, anchor: "end" });
  });
  s += node(960, 646, 240, 92, "spark", "Ollama, local", ["Ditto's model; data", "never leaves the host"], C.subtle, { fill: C.panel });

  // Lab.
  s += node(1260, 186, 280, 110, "lab", "labd", ["Mutual TLS + bearer token", "Pinned job-signing key", "Reachable only by workers"], C.red);
  s += `<rect x="1256" y="380" width="288" height="246" rx="16" fill="${C.redSoft}" stroke="${C.red}" stroke-width="1.5" stroke-dasharray="7 5"${animate ? ` class="march"` : ""}/>`;
  s += node(1274, 414, 252, 120, "vm", "Twin VM", ["Windows 11, Secure Boot,", "vTPM, rebuilt from the scan", "Signed jobs only"], C.red);
  s += text(1274, 404, "NO NETWORK · NO EGRESS", { size: 11, fill: C.red, weight: 600, font: MONO, extra: ` letter-spacing="1"` });
  if (animate) {
    s += `<g class="attack"><rect x="1274" y="414" width="252" height="120" rx="12" fill="none" stroke="${C.red}" stroke-width="3"/>`;
    s += box(1300, 550, 200, 26, { fill: C.red, stroke: "none", r: 13 });
    s += text(1400, 568, "5  attacking the twin", { size: 12, weight: 700, fill: C.bg, anchor: "middle", font: MONO });
    s += `</g>`;
  }
  s += text(1274, 608, "Reverted to a sealed disk after every run", { size: 12, fill: C.muted });
  s += box(1260, 650, 280, 88, { fill: C.panel, stroke: C.line });
  s += icon("lock", 1276, 668, C.red);
  s += text(1310, 682, "Attack tooling runs only here", { size: 13.5, weight: 600, fill: C.red });
  s += text(1310, 702, "never on the PC, never on", { size: 12, fill: C.muted });
  s += text(1310, 720, "production, never on the host", { size: 12, fill: C.muted });

  // Packets and captions.
  if (animate) {
    for (const [t0, t1, id, color, reverse] of STORY) s += packet(id, t0, t1, color, { reverse });
    // Other users' traffic keeps flowing through the healthy replicas.
    s += packet("pLB1", 4.2, 4.9, C.lime);
    s += packet("pLB1", 6.6, 7.3, C.lime);
    s += packet("pLB3", 0.6, 1.3, C.lime);
    s += packet("pLB3", 10.6, 11.3, C.lime);
    const caps = STORY.filter((st) => st[5]).map((st) => [st[0], st[5]]);
    caps.splice(4, 0, [6.2, "5   The attack runs inside the twin only; its outcome comes from the twin's own logs"]);
    caps.forEach(([t0, cap], i) => {
      const t1 = i + 1 < caps.length ? caps[i + 1][0] : T - 0.3;
      s += `<g opacity="0">${during(t0, t1 - 0.2)}${text(W / 2, 836, cap, { size: 17, weight: 600, anchor: "middle" })}</g>`;
    });
  } else {
    s += text(W / 2, 836, "Scan → store and enqueue → worker claims → signed job to labd → attack the twin → evidence back, twin reverted", { size: 16, weight: 600, anchor: "middle" });
  }

  // Legend.
  const legend = [[C.blue, "people and machines"], [C.lime, "web and control plane"], [C.amber, "data and jobs"], [C.red, "isolated lab"]];
  let lx = W / 2 - 360;
  for (const [color, label] of legend) {
    s += `<circle cx="${lx}" cy="880" r="5" fill="${color}"/>`;
    s += text(lx + 12, 885, label, { size: 12.5, fill: C.muted });
    lx += 190;
  }
  s += `</svg>`;
  return s;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const sharp = loadSharp();
  const out = path.join(root, "docs/images");
  mkdirSync(out, { recursive: true });
  writeFileSync(path.join(out, "architecture.svg"), architectureSVG());
  await sharp(Buffer.from(architectureSVG({ animate: false })), { density: 144 }).png({ compressionLevel: 9 }).toFile(path.join(out, "architecture.png"));
  console.log("wrote docs/images/architecture.svg (animated) and architecture.png (static)");
}
