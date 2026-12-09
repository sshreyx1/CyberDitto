// Draws docs/images/flow.gif: one PC's journey through CyberDitto, from
// scan to twin to attack to proven fix, including what happens if the
// worker dies part-way.
//
//   node scripts/readme-media/flow.mjs
import { mkdirSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { C, MONO, SANS, box, text, loadSharp } from "./architecture.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "../..");
const W = 960, H = 540;

const nodes = [
  { id: "pc", label: "Windows PC", sub: "collector.exe", color: C.blue },
  { id: "api", label: "API", sub: "x N replicas", color: C.lime },
  { id: "db", label: "Postgres", sub: "jobs + RLS", color: C.amber },
  { id: "worker", label: "Worker", sub: "90 s lease", color: C.lime },
  { id: "lab", label: "Twin", sub: "QEMU/KVM, no net", color: C.red },
  { id: "report", label: "Report", sub: "proof + fix script", color: C.blue },
];
const NX = (i) => 40 + i * 150, NY = 96, NW = 130, NH = 74;
const center = (id) => {
  const i = nodes.findIndex((n) => n.id === id);
  return [NX(i) + NW / 2, NY + NH / 2];
};

// Each step: which node is active, the packet's path, and what to say.
const steps = [
  { n: 1, active: ["pc"], from: "pc", to: "api", title: "Scan the real PC",
    lines: ["collector.exe reads ~950 security settings, read-only.", "It signs a digest and uploads over HTTPS with an upload-only token."],
    chips: ["read-only", "https", "upload-only token"] },
  { n: 2, active: ["api", "db"], from: "api", to: "db", title: "Store and assess",
    lines: ["The API checks the token and digest and stores the snapshot", "under the workspace's row-level security. Gaps are scored."],
    chips: ["RLS per workspace", "fidelity 92.8%"] },
  { n: 3, active: ["api", "db"], from: "api", to: "db", title: "Ask for a twin: enqueue, don't run",
    lines: ["The API writes a twin.build job to the queue and returns at once.", "Any API replica can take this request."],
    chips: ["jobs table", "stateless API"] },
  { n: 4, active: ["db", "worker"], from: "db", to: "worker", title: "A worker claims the job",
    lines: ["FOR UPDATE SKIP LOCKED: exactly one worker gets it, no coordinator.", "It holds a 90-second lease and renews it every 30 seconds."],
    chips: ["SKIP LOCKED", "lease", "owner token"] },
  { n: 5, active: ["worker", "lab"], from: "worker", to: "lab", title: "Build the twin in the lab",
    lines: ["labd boots Windows with Secure Boot and a vTPM, replays the", "settings, and verifies them. The twin has no network."],
    chips: ["mTLS", "signed jobs", "restrict=on"] },
  { n: 6, active: ["worker", "lab"], from: "worker", to: "lab", title: "Attack the twin, never the PC",
    lines: ["An approver starts the run. Preflight checks isolation first and", "fails closed. Ed25519-signed ATT&CK tests run inside the twin."],
    chips: ["approver gate", "preflight", "evidence"] },
  { n: 7, active: ["lab", "worker"], from: "lab", to: "worker", title: "Prove the fix",
    lines: ["The suggested fixes are applied to the twin and the same tests", "run again: blocked before, blocked after, recorded as evidence."],
    chips: ["before / after", "same tests"] },
  { n: 8, active: ["worker", "report"], from: "worker", to: "report", title: "Revert and report",
    lines: ["The twin is reverted to its clean snapshot. You get the report", "and a reviewed PowerShell script to fix the real PC yourself."],
    chips: ["reverted", "remediation.ps1"] },
  { n: 9, active: ["db", "worker"], from: "db", to: "worker", fail: true, title: "If the worker dies mid-run",
    lines: ["Its lease runs out. Another worker claims the job as recovered,", "reverts the twin and marks the run aborted. Nothing is re-run."],
    chips: ["lease expiry", "safe recovery", "never re-runs"] },
];

function frame(step, t) {
  let s = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}">`;
  s += `<rect width="${W}" height="${H}" fill="${C.bg}"/>`;
  s += text(40, 50, "CyberDitto", { size: 22, weight: 700 });
  s += text(166, 50, "one PC, start to finish", { size: 15, fill: C.subtle });
  s += text(W - 40, 50, `${step.n} / ${steps.length}`, { size: 14, fill: C.subtle, anchor: "end", font: MONO });

  // Edges.
  for (let i = 0; i < nodes.length - 1; i++) {
    const y = NY + NH / 2;
    s += `<line x1="${NX(i) + NW}" y1="${y}" x2="${NX(i + 1)}" y2="${y}" stroke="${C.line}" stroke-width="2"/>`;
  }
  // Nodes.
  nodes.forEach((n, i) => {
    const on = step.active.includes(n.id);
    const dead = step.fail && n.id === "worker" && t > 0.35;
    const stroke = dead ? C.red : on ? n.color : C.line;
    s += box(NX(i), NY, NW, NH, { fill: on ? C.card2 : C.card, stroke, sw: on ? 2 : 1.2 });
    s += text(NX(i) + NW / 2, NY + 32, n.label, { size: 15, weight: 600, anchor: "middle", fill: on ? C.fg : C.muted });
    s += text(NX(i) + NW / 2, NY + 53, dead ? "stopped" : n.sub, { size: 11, anchor: "middle", font: MONO, fill: dead ? C.red : C.subtle });
  });
  // Lab isolation ring.
  const li = nodes.findIndex((n) => n.id === "lab");
  s += box(NX(li) - 8, NY - 8, NW + 16, NH + 16, { fill: "none", stroke: C.red, dash: "5 5", r: 14 });

  // Packet.
  const [x1, y1] = center(step.from), [x2, y2] = center(step.to);
  const e = t < 0.5 ? 2 * t * t : 1 - Math.pow(-2 * t + 2, 2) / 2;
  const px = x1 + (x2 - x1) * Math.min(1, e * 1.25), py = y1 + (y2 - y1) * Math.min(1, e * 1.25);
  const pcolor = step.fail ? C.red : C.lime;
  if (t < 0.85) {
    s += `<circle cx="${px}" cy="${py}" r="13" fill="${pcolor}" opacity="0.18"/>`;
    s += `<circle cx="${px}" cy="${py}" r="6" fill="${pcolor}"/>`;
  }

  // Stage panel.
  s += box(40, 222, W - 80, 230, { fill: C.panel, stroke: C.line, r: 16 });
  s += `<rect x="40" y="246" width="4" height="30" rx="2" fill="${step.fail ? C.red : C.lime}"/>`;
  s += text(64, 270, step.title, { size: 24, weight: 700, fill: step.fail ? C.red : C.fg });
  step.lines.forEach((l, i) => (s += text(64, 314 + i * 28, l, { size: 16.5, fill: C.muted })));
  let cx = 64;
  for (const c of step.chips) {
    const w = c.length * 7.4 + 22;
    s += box(cx, 386, w, 30, { fill: step.fail ? C.redSoft : C.limeSoft, stroke: "none", r: 15 });
    s += text(cx + w / 2, 406, c, { size: 12.5, font: MONO, fill: step.fail ? C.red : C.lime, anchor: "middle", weight: 600 });
    cx += w + 10;
  }

  // Progress.
  steps.forEach((st, i) => {
    const w = (W - 80 - (steps.length - 1) * 6) / steps.length;
    const x = 40 + i * (w + 6);
    const done = st.n < step.n, cur = st.n === step.n;
    const fill = st.fail ? (cur ? C.red : C.line) : done || cur ? C.lime : C.line;
    s += box(x, 486, w, 6, { fill, stroke: "none", r: 3 });
    if (cur) s += box(x, 486, w * t, 6, { fill: C.fg, stroke: "none", r: 3 });
  });
  s += text(40, 522, "Attack tooling runs only inside the isolated twin.", { size: 12.5, fill: C.subtle, font: SANS });
  s += text(W - 40, 522, "github.com/sshreyx1/CyberDitto", { size: 12.5, fill: C.subtle, anchor: "end", font: MONO });
  s += `</svg>`;
  return s;
}

const sharp = loadSharp();
const MOVE = 10; // frames of movement per step
const frames = [], delays = [];
for (const step of steps) {
  for (let f = 0; f <= MOVE; f++) {
    const t = f / MOVE;
    frames.push(await sharp(Buffer.from(frame(step, t))).png().toBuffer());
    delays.push(f === MOVE ? 2600 : 60);
  }
}
mkdirSync(path.join(root, "docs/images"), { recursive: true });
await sharp(frames, { join: { animated: true } })
  .gif({ delay: delays, loop: 0, effort: 8, colours: 64, dither: 0 })
  .toFile(path.join(root, "docs/images/flow.gif"));
// A still of the attack step for places that don't animate.
await sharp(Buffer.from(frame(steps[5], 1))).png().toFile(path.join(root, "docs/images/flow-still.png"));
console.log(`wrote docs/images/flow.gif (${frames.length} frames)`);
