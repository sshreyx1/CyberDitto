// Draws docs/images/architecture.svg (and .png): the deployed system, how
// requests are balanced, and how each failure is handled.
//
//   node scripts/readme-media/architecture.mjs
//
// Colours follow the console's ink-and-lime palette (ADR 0016).
import { writeFileSync, mkdirSync, readdirSync } from "node:fs";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";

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
  bg: "#0d1310",
  panel: "#131b17",
  card: "#18221d",
  card2: "#1d2923",
  line: "#2c3a33",
  lineStrong: "#3d4f46",
  fg: "#eef3ea",
  muted: "#b9c4bc",
  subtle: "#8e9b93",
  lime: "#c4ec4f",
  limeSoft: "rgba(196,236,79,0.12)",
  red: "#f0776b",
  redSoft: "rgba(240,119,107,0.12)",
  amber: "#f2c14e",
  blue: "#7cc4f2",
  blueSoft: "rgba(124,196,242,0.10)",
};
export const SANS = "Segoe UI, Inter, Helvetica, Arial, sans-serif";
export const MONO = "Cascadia Mono, Consolas, monospace";

export const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

export function text(x, y, s, { size = 14, fill = C.fg, weight = 400, anchor = "start", font = SANS, opacity = 1 } = {}) {
  return `<text x="${x}" y="${y}" font-family="${font}" font-size="${size}" font-weight="${weight}" fill="${fill}" text-anchor="${anchor}" opacity="${opacity}">${esc(s)}</text>`;
}

export function box(x, y, w, h, { fill = C.card, stroke = C.line, r = 12, dash = "", sw = 1.2 } = {}) {
  return `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${r}" fill="${fill}" stroke="${stroke}" stroke-width="${sw}"${dash ? ` stroke-dasharray="${dash}"` : ""}/>`;
}

function pill(x, y, s, { fill = C.limeSoft, color = C.lime, size = 11 } = {}) {
  const w = s.length * size * 0.62 + 16;
  return `${box(x, y, w, size + 10, { fill, stroke: "none", r: (size + 10) / 2 })}${text(x + w / 2, y + size + 3, s, { size, fill: color, weight: 600, anchor: "middle", font: MONO })}`;
}

// A card: title, optional tag, and bullet lines.
function card(x, y, w, title, lines, { tag, accent = C.lime, fill = C.card, h } = {}) {
  const height = h ?? 44 + lines.length * 19 + 10;
  let s = box(x, y, w, height, { fill });
  s += `<rect x="${x}" y="${y + 14}" width="3" height="18" rx="1.5" fill="${accent}"/>`;
  s += text(x + 16, y + 28, title, { size: 15, weight: 600 });
  if (tag) s += pill(x + w - tag.length * 11 * 0.62 - 28, y + 13, tag);
  lines.forEach((l, i) => {
    s += text(x + 16, y + 52 + i * 19, l, { size: 12.5, fill: C.muted });
  });
  return s;
}

function arrow(x1, y1, x2, y2, { color = C.subtle, label, lx, ly, dash = "", both = false, curve = 0 } = {}) {
  const id = `a${Math.round(x1)}${Math.round(y1)}${Math.round(x2)}${Math.round(y2)}`;
  const mx = (x1 + x2) / 2, my = (y1 + y2) / 2 + curve;
  let s = `<defs><marker id="${id}" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M0,0 L10,5 L0,10 z" fill="${color}"/></marker></defs>`;
  s += `<path d="M${x1},${y1} Q${mx},${my} ${x2},${y2}" fill="none" stroke="${color}" stroke-width="1.6"${dash ? ` stroke-dasharray="${dash}"` : ""} marker-end="url(#${id})"${both ? ` marker-start="url(#${id})"` : ""}/>`;
  if (label) {
    const tx = lx ?? mx, ty = ly ?? my - 6;
    const w = label.length * 6.4 + 12;
    s += box(tx - w / 2, ty - 13, w, 18, { fill: C.bg, stroke: "none", r: 6 });
    s += text(tx, ty, label, { size: 11, fill: color === C.subtle ? C.muted : color, anchor: "middle", font: MONO });
  }
  return s;
}

function stack(x, y, w, h, n) {
  let s = "";
  for (let i = n - 1; i >= 1; i--) s += box(x + i * 7, y - i * 7, w, h, { fill: C.card2, stroke: C.line });
  return s;
}

export function architectureSVG() {
  const W = 1680, H = 1080;
  let s = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">`;
  s += `<rect width="${W}" height="${H}" fill="${C.bg}"/>`;
  s += text(48, 62, "CyberDitto: deployed architecture", { size: 28, weight: 700 });
  s += text(48, 90, "Scan a real Windows PC, rebuild it as an isolated twin, attack the twin, and prove the fixes before they touch the real machine.", { size: 14.5, fill: C.muted });

  // Zone panels.
  const zones = [
    [40, 122, 260, "PEOPLE AND MACHINES"],
    [330, 122, 270, "EDGE (TLS, ONE ORIGIN)"],
    [630, 122, 380, "CONTROL PLANE (STATELESS)"],
    [1040, 122, 280, "DATA"],
    [1350, 122, 290, "ISOLATED LAB HOST (KVM)"],
  ];
  for (const [x, y, w, label] of zones) {
    s += box(x, y, w, 640, { fill: C.panel, stroke: C.line, r: 16 });
    s += text(x + 18, y + 30, label, { size: 11.5, fill: C.subtle, weight: 600, font: MONO });
  }
  s += box(1350, 122, 290, 640, { fill: "none", stroke: C.red, r: 16, dash: "6 6", sw: 1.4 });

  // People and machines.
  s += card(58, 170, 224, "Browser", ["Console + public site", "Session cookie: HttpOnly,", "__Host-, SameSite"], { accent: C.blue });
  s += card(58, 300, 224, "Windows PC", ["collector.exe, read-only", "~950 security settings", "upload-only token, https"], { accent: C.blue });
  s += card(58, 430, 224, "AI client (MCP)", ["Read-only scoped token", "No attack tools exposed"], { accent: C.blue });
  s += card(58, 545, 224, "Operator", ["One-time setup code", "Approver role to attack", "Kill switch any time"], { accent: C.blue });

  // Edge.
  s += card(348, 170, 234, "Vercel CDN", ["Next.js console + site", "Static assets at the edge", "CSP, frame-deny, no-sniff"], { tag: "web" });
  s += card(348, 318, 234, "Load balancer", ["Render / Ingress / Caddy", "TLS 1.3 + HSTS", "Routes /api to healthy", "replicas only (/readyz)", "Edge rate limit, 8 MB body"], { tag: "LB" });
  s += box(348, 500, 234, 110, { fill: C.limeSoft, stroke: "none" });
  s += text(364, 526, "Load balancing", { size: 14, weight: 600, fill: C.lime });
  ["Round-robin over API replicas", "Autoscale 2-6 on CPU (HPA)", "Workers compete for jobs", "(SKIP LOCKED, no coordinator)"].forEach((l, i) => {
    s += text(364, 550 + i * 18, l, { size: 12, fill: C.fg });
  });

  // Control plane.
  s += stack(648, 178, 330, 230, 3);
  s += card(648, 178, 330, "API  x N", [
    "Stateless HTTP (CD_ROLE=api)",
    "Argon2id sign-in, capped concurrency",
    "Failure-only lockouts, shared in DB",
    "RBAC + approver gate, CSRF Origin check",
    "Preflight policy engine (fails closed)",
    "Enqueues builds and runs, never runs them",
    "Graceful drain on SIGTERM",
    "Live progress: SSE, resumable",
  ], { tag: "2-6", h: 230 });
  s += stack(648, 456, 330, 208, 2);
  s += card(648, 456, 330, "Worker  x M", [
    "Claims jobs with a 90 s renewable lease",
    "Builds twins, runs attacks, proves fixes",
    "Kill switch reaches it from any API",
    "On stop: finish, else revert the twin",
    "Dead worker: lease expires, job recovered",
    "Recovery never re-runs an attack",
  ], { tag: "1-N", h: 208 });

  // Data.
  s += card(1058, 178, 244, "PostgreSQL", [
    "Managed, TLS, backups",
    "Row-level security per",
    "workspace; app role can't",
    "bypass it (checked at start)",
  ], { accent: C.amber, h: 128 });
  const tables = [["jobs", "queue + leases"], ["twin_events", "build progress"], ["emulation_runs", "evidence"], ["audit_events", "hash chain"], ["auth_failures", "hashed keys"], ["snapshots", "scans"]];
  tables.forEach(([t, d], i) => {
    const y = 330 + i * 44;
    s += box(1058, y, 244, 36, { fill: C.card2 });
    s += text(1072, y + 23, t, { size: 12.5, font: MONO, fill: C.amber });
    s += text(1290, y + 23, d, { size: 11.5, fill: C.subtle, anchor: "end" });
  });

  // Lab.
  s += card(1368, 178, 254, "labd", ["Bearer token + mutual TLS", "Pinned job-signing key", "Only API + worker can reach", "No egress at all"], { accent: C.red });
  s += stack(1368, 352, 254, 196, 3);
  s += card(1368, 352, 254, "Twin VMs (QEMU/KVM)", [
    "Rebuilt from the scan (92.8%)",
    "Secure Boot + vTPM",
    "Network: restrict=on, none",
    "seccomp sandbox, no caps",
    "Agent runs only Ed25519-",
    "signed, unexpired jobs",
    "Reverted after every run",
  ], { accent: C.red, h: 196 });
  s += box(1368, 600, 254, 64, { fill: C.redSoft, stroke: "none" });
  s += text(1384, 624, "Attack tooling runs only here", { size: 13, weight: 600, fill: C.red });
  s += text(1384, 645, "never on the PC, never on prod", { size: 12, fill: C.fg });

  // Optional model.
  s += box(1058, 612, 244, 52, { fill: C.card, stroke: C.line, dash: "4 4" });
  s += text(1072, 643, "Ollama (optional, local)", { size: 12.5, fill: C.muted });

  // Arrows.
  s += arrow(282, 210, 348, 210, { label: "https", lx: 315, ly: 200 });
  s += arrow(282, 236, 348, 352, { label: "/api", lx: 300, ly: 300, color: C.subtle });
  s += arrow(282, 345, 348, 380, {});
  s += arrow(282, 470, 348, 410, {});
  s += arrow(582, 400, 648, 300, { label: "/readyz", lx: 615, ly: 340, color: C.lime });
  s += arrow(978, 260, 1058, 230, { label: "RLS tx", lx: 1018, ly: 236, both: true });
  s += arrow(978, 520, 1058, 360, { label: "claim/renew", lx: 1022, ly: 430, both: true, color: C.amber });
  s += arrow(978, 330, 1058, 350, { label: "enqueue", lx: 1016, ly: 326, color: C.amber });
  // API and worker -> labd: routed under the data zone.
  s += `<defs><marker id="labhead" viewBox="0 0 10 10" refX="8.5" refY="5" markerWidth="7" markerHeight="7" orient="auto"><path d="M0,0 L10,5 L0,10 z" fill="${C.red}"/></marker></defs>`;
  s += `<path d="M813,664 L813,722 L1620,722 Q1638,722 1638,704 L1638,300 Q1638,282 1622,282" fill="none" stroke="${C.red}" stroke-width="1.6" marker-end="url(#labhead)"/>`;
  {
    const label = "API + worker -> labd: Ed25519-signed jobs over mTLS or a private tunnel";
    const w = label.length * 6.4 + 16;
    s += box(1180 - w / 2, 709, w, 22, { fill: C.bg, stroke: "none", r: 6 });
    s += text(1180, 724, label, { size: 11, fill: C.red, anchor: "middle", font: MONO });
  }
  s += arrow(1495, 300, 1495, 344, { label: "per-twin mTLS socket", lx: 1495, ly: 326, color: C.red });
  s += arrow(978, 640, 1058, 640, { dash: "4 4" });

  // Failure handling.
  s += box(40, 790, 1600, 250, { fill: C.panel, stroke: C.line, r: 16 });
  s += text(58, 822, "WHAT HAPPENS WHEN SOMETHING FAILS", { size: 11.5, fill: C.subtle, weight: 600, font: MONO });
  const fails = [
    ["API replica dies", "The load balancer stops routing to it (/readyz). Open live streams reconnect to another replica and resume from the last event."],
    ["Worker dies mid-run", "Its 90 s lease runs out. Another worker reverts the twin and marks the run aborted. The attack is never re-run on its own."],
    ["Database unreachable", "Every replica answers /readyz 503, so no traffic arrives. Workers keep running jobs and retry lease renewal."],
    ["Lab unreachable or not isolated", "Preflight fails closed: the run is recorded with the failed check and nothing executes."],
    ["Someone presses the kill switch", "Any API replica flags the job. The worker holding it stops at its next renewal, reverts the twin, and the API waits."],
    ["Deploy or scale-down (SIGTERM)", "The API drains requests. Workers stop claiming, let jobs finish within the grace period, then stop and revert."],
  ];
  fails.forEach(([t, d], i) => {
    const col = i % 3, row = Math.floor(i / 3);
    const x = 58 + col * 528, y = 846 + row * 92;
    s += `<circle cx="${x + 10}" cy="${y + 8}" r="10" fill="${C.limeSoft}"/>`;
    s += text(x + 10, y + 12.5, String(i + 1), { size: 11, weight: 700, fill: C.lime, anchor: "middle", font: MONO });
    s += text(x + 30, y + 13, t, { size: 14, weight: 600 });
    const words = d.split(" ");
    let line = "", ly = y + 36;
    for (const w of words) {
      if ((line + " " + w).length > 72) {
        s += text(x + 30, ly, line.trim(), { size: 12.2, fill: C.muted });
        line = "";
        ly += 18;
      }
      line += " " + w;
    }
    s += text(x + 30, ly, line.trim(), { size: 12.2, fill: C.muted });
  });

  s += `</svg>`;
  return s;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const sharp = loadSharp();
  const out = path.join(root, "docs/images");
  mkdirSync(out, { recursive: true });
  const svg = architectureSVG();
  writeFileSync(path.join(out, "architecture.svg"), svg);
  await sharp(Buffer.from(svg), { density: 144 }).png({ compressionLevel: 9 }).toFile(path.join(out, "architecture.png"));
  console.log("wrote docs/images/architecture.svg and architecture.png");
}
