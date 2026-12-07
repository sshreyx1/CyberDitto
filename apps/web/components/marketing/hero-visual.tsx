"use client";

import { Check, CircleDashed, Cpu, Lock, Network, ShieldCheck } from "lucide-react";
import { cn, ScoreGauge, StatusPill } from "@cyberditto/ui";
import type { Outcome } from "@/lib/api";
import { OUTCOME, TWIN_STATE } from "@/lib/status";
import { useInView, useLoopingStep } from "@/lib/motion";

// The hero: a synthetic machine's settings are copied into its twin, then
// techniques run against the twin and light up an ATT&CK grid. All values
// are the demo fixtures; outcome rules are the documented ones
// (docs/outcome-classification.md).

const SETTINGS = [
  { cat: "security.lsa", key: "RunAsPPL", value: "0" },
  { cat: "security.uac", key: "EnableLUA", value: "1" },
  { cat: "firewall.profiles", key: "Public", value: "off" },
  { cat: "logging.powershell", key: "ScriptBlockLogging", value: "0" },
  { cat: "defender.status", key: "RealTimeProtection", value: "on" },
  { cat: "boot.secure_boot", key: "SecureBoot", value: "on" },
];

type Cell = { id: string; name: string; outcome: Outcome | null; rule?: string };

const COLUMNS: { tactic: string; cells: Cell[] }[] = [
  {
    tactic: "Execution",
    cells: [
      { id: "T1059.001", name: "PowerShell", outcome: "logged", rule: "logged" },
      { id: "T1053.005", name: "Scheduled Task", outcome: "detected", rule: "defender_detect_completed" },
    ],
  },
  { tactic: "Persistence", cells: [{ id: "T1547.001", name: "Run Keys", outcome: null }, { id: "T1543.003", name: "Windows Service", outcome: null }] },
  { tactic: "Privilege Esc.", cells: [{ id: "T1548.002", name: "Bypass UAC", outcome: "missed", rule: "missed" }] },
  {
    tactic: "Defense Evasion",
    cells: [
      { id: "T1562.004", name: "Disable Firewall", outcome: "blocked", rule: "os_denied" },
      { id: "T1070.001", name: "Clear Event Logs", outcome: null },
    ],
  },
  {
    tactic: "Credential Access",
    cells: [
      { id: "T1003.001", name: "LSASS Memory", outcome: "missed", rule: "missed" },
      { id: "T1003.002", name: "SAM", outcome: "detected", rule: "defender_detect_completed" },
    ],
  },
  { tactic: "Discovery", cells: [{ id: "T1087.001", name: "Local Account", outcome: "detected", rule: "defender_detect_completed" }, { id: "T1082", name: "System Info", outcome: null }] },
];

// Order in which tests "run" during the animation.
const RUN_ORDER = ["T1562.004", "T1003.001", "T1003.002", "T1059.001", "T1548.002", "T1053.005", "T1087.001"];
const ALL_CELLS = COLUMNS.flatMap((c) => c.cells);

const CELL_TONE: Record<string, string> = {
  blocked: "border-blocked/40 bg-blocked/[0.13] text-blocked",
  detected: "border-detected/40 bg-detected/[0.13] text-detected",
  // Amber text is too light on a tinted cell in the light theme; the border and fill carry the tone.
    logged: "border-logged/50 bg-logged/[0.13] text-fg",
  missed: "border-missed/45 bg-missed/[0.15] text-missed",
};

// The run log is always rendered dark, where every outcome colour reads.
const LOG_TONE: Record<string, string> = {
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
};

const COPY_STEPS = SETTINGS.length; // phase 1..6: settings copied
const BUILD_STEP = COPY_STEPS + 1; // phase 7: twin ready
const TOTAL = BUILD_STEP + RUN_ORDER.length; // then one test per phase

export interface HeroVisualData {
  snapshotVersion: number;
  snapshotSha256: string;
  twinId: string;
  fidelity: number | null;
}

/** The animated hero. Fixture values come from the (server) page as props. */
export function HeroVisual({ data }: { data: HeroVisualData }) {
  const [ref, inView] = useInView<HTMLDivElement>();
  const phase = useLoopingStep(TOTAL, 520, 3600, inView);
  const copied = Math.min(phase, COPY_STEPS);
  const ready = phase >= BUILD_STEP;
  const ran = new Set(RUN_ORDER.slice(0, Math.max(0, phase - BUILD_STEP)));
  const lastRun = RUN_ORDER[Math.max(0, phase - BUILD_STEP) - 1];
  const log = RUN_ORDER.slice(0, Math.max(0, phase - BUILD_STEP)).slice(-3);

  return (
    <div ref={ref} className="grid gap-px overflow-hidden bg-line lg:grid-cols-[0.95fr_0.95fr_1.3fr]">
      {/* Source */}
      <div className="bg-bg p-4 sm:p-5">
        <div className="flex items-center justify-between">
          <p className="text-xs font-medium text-fg">Source machine</p>
          <span className="font-mono text-2xs text-faint">read-only</span>
        </div>
        <p className="mt-1 font-mono text-2xs text-subtle">
          lab-ws-01 · snapshot v{data.snapshotVersion} · sha256 {data.snapshotSha256.slice(0, 10)}…
        </p>
        <ul className="mt-4 divide-y divide-line rounded-md border border-line bg-surface">
          {SETTINGS.map((s, i) => (
            <li key={s.key} className="flex items-center gap-2 px-2.5 py-[7px]">
              <span className="min-w-0 flex-1">
                <span className="block truncate font-mono text-2xs text-faint">{s.cat}</span>
                <span className="block truncate text-xs text-fg">{s.key}</span>
              </span>
              <span className="font-mono text-xs tabular-nums text-muted">{s.value}</span>
              <span
                aria-hidden
                className={cn(
                  "inline-flex size-4 items-center justify-center rounded-[4px] border transition-colors duration-200",
                  i < copied ? "border-blocked/40 bg-blocked/15 text-blocked" : "border-line text-transparent",
                )}
              >
                <Check className="size-3" />
              </span>
            </li>
          ))}
        </ul>
        <p className="mt-3 text-2xs text-subtle">{copied}/{SETTINGS.length} shown settings applied to the twin</p>
      </div>

      {/* Twin */}
      <div className="relative bg-bg p-4 sm:p-5">
        <div className="flex items-center justify-between">
          <p className="text-xs font-medium text-fg">Twin</p>
          {ready ? (
            <StatusPill tone="blocked" icon={TWIN_STATE.ready.icon} label="Ready" />
          ) : (
            <StatusPill tone="accent" icon={<CircleDashed className="animate-spin" />} label={copied < COPY_STEPS ? "Applying config" : "Verifying"} />
          )}
        </div>
        <p className="mt-1 font-mono text-2xs text-subtle">qemu · {data.twinId.slice(0, 8)} · clean snapshot sealed</p>
        <div className="mt-4 flex items-center gap-4">
          <ScoreGauge value={ready ? data.fidelity : null} size={92} label="Twin fidelity" caption="fidelity" />
          <div className="min-w-0 text-xs text-subtle">
            <p className="text-fg">{ready ? "13 of 14 settings matched" : "Measuring…"}</p>
            <p className="mt-1">Measured inside the twin, setting by setting. Unknowns are excluded, never guessed.</p>
          </div>
        </div>
        <ul className="mt-4 grid grid-cols-2 gap-1.5 text-2xs text-muted">
          {[
            { icon: <Network />, label: "restrict=on" },
            { icon: <Lock />, label: "Secure Boot" },
            { icon: <Cpu />, label: "vTPM 2.0" },
            { icon: <ShieldCheck />, label: "Signed jobs" },
          ].map((c) => (
            <li key={c.label} className="flex items-center gap-1.5 rounded-md border border-line bg-surface px-2 py-1 [&_svg]:size-3 [&_svg]:text-subtle">
              {c.icon}
              <span className="font-mono">{c.label}</span>
            </li>
          ))}
        </ul>
      </div>

      {/* ATT&CK */}
      <div className="bg-bg p-4 sm:p-5">
        <div className="flex items-center justify-between gap-2">
          <p className="text-xs font-medium text-fg">ATT&CK coverage</p>
          <ul className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-2xs text-subtle">
            {(["blocked", "detected", "logged", "missed"] as const).map((o) => (
              <li key={o} className={cn("flex items-center gap-1 [&_svg]:size-3", CELL_TONE[o]?.split(" ").pop())}>
                {OUTCOME[o].icon}
                <span className="text-subtle">{OUTCOME[o].label}</span>
              </li>
            ))}
          </ul>
        </div>
        <div className="mt-4 grid grid-cols-2 gap-x-2 gap-y-3 sm:grid-cols-3">
          {COLUMNS.map((col) => (
            <div key={col.tactic} className="min-w-0">
              <p className="mb-1.5 truncate text-2xs text-subtle" title={col.tactic}>
                {col.tactic}
              </p>
              <ul className="space-y-1.5">
                {col.cells.map((c) => {
                  const lit = c.outcome && ran.has(c.id);
                  const meta = c.outcome ? OUTCOME[c.outcome] : null;
                  return (
                    <li
                      key={c.id}
                      className={cn(
                        "rounded-[5px] border px-1.5 py-1 transition-[background-color,border-color,color] duration-200",
                        lit ? CELL_TONE[c.outcome!] : "border-dashed border-line-strong text-faint",
                        lit && lastRun === c.id && "ring-1 ring-current/40",
                      )}
                    >
                      <span className="flex items-center justify-between gap-1">
                        <span className="font-mono text-2xs">{c.id}</span>
                        <span aria-hidden className="[&_svg]:size-3">
                          {lit ? meta!.icon : null}
                        </span>
                      </span>
                      <span className={cn("block truncate text-2xs", lit ? "text-fg" : "text-subtle")}>{c.name}</span>
                      <span className="sr-only">{lit ? meta!.label : "untested"}</span>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </div>
        <div data-theme="dark" className="mt-4 rounded-md border border-line bg-inset px-3 py-2 font-mono text-2xs leading-5 text-muted" aria-hidden>
          {log.length === 0 ? (
            <p className="text-faint">$ waiting for preflight: twin ready, isolated, catalog verified…</p>
          ) : (
            log.map((id) => {
              const c = ALL_CELLS.find((x) => x.id === id)!;
              const tone = LOG_TONE[c.outcome!];
              return (
                <p key={id} className="truncate">
                  <span className="text-faint">{id.padEnd(10, " ")}</span>
                  <span className={tone}>{c.outcome!.padEnd(9, " ")}</span>
                  <span className="text-subtle">rule={c.rule}</span>
                </p>
              );
            })
          )}
        </div>
      </div>
    </div>
  );
}

