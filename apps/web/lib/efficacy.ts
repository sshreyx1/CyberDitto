import type { Execution, Outcome } from "@/lib/api";

/**
 * How well a twin's defences did against a set of attacks, split the way a
 * defender owns them: prevention (did a control stop it), alerting (would
 * anyone be told) and visibility (did anything record it at all). Only
 * conclusive results count: errors, skips and tests that never ran are left
 * out of the denominator rather than read as a pass or a fail.
 */
export interface Efficacy {
  conclusive: number;
  inconclusive: number;
  blocked: number;
  alerted: number;
  visible: number;
  blind: number;
}

const CONCLUSIVE: Outcome[] = ["blocked", "detected", "logged", "missed"];

export function efficacy(executions: Execution[]): Efficacy {
  const done = executions.filter((e) => CONCLUSIVE.includes(e.outcome));
  const n = (o: Outcome[]) => done.filter((e) => o.includes(e.outcome)).length;
  return {
    conclusive: done.length,
    inconclusive: executions.length - done.length,
    blocked: n(["blocked"]),
    alerted: n(["blocked", "detected"]),
    visible: n(["blocked", "detected", "logged"]),
    blind: n(["missed"]),
  };
}

export const pct = (part: number, whole: number) => (whole === 0 ? 0 : Math.round((part / whole) * 100));

/** The log sources that would have recorded an attack the twin missed, and the control that turns each one on. */
export const LOG_SOURCES = [
  {
    control: "CD-AUD-001",
    name: "Process creation with command lines",
    event: "Security 4688",
    why: "records every program the attack started and its arguments",
  },
  {
    control: "CD-LOG-001",
    name: "PowerShell script block logging",
    event: "PowerShell 4104",
    why: "records the PowerShell code itself, even when it is obfuscated",
  },
] as const;

/** The ATT&CK page for a technique ID, whose Detection section lists the data sources and analytics for it. */
export function attackUrl(techniqueId: string): string {
  const [base, sub] = techniqueId.toUpperCase().split(".");
  return `https://attack.mitre.org/techniques/${base}/${sub ? `${sub}/` : ""}`;
}
