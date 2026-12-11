import type { EmulationRun } from "@/lib/api";

/**
 * Where "Run again" / "Re-test with fixes" lead: Attack & verify with the
 * same twin and the same scenarios or campaign preselected. An approver
 * still reviews and starts it there.
 */
export function rerunHref(run: EmulationRun, verify = run.verify_fixes): string {
  const q = new URLSearchParams({ twin: run.twin_id });
  if (run.chain) {
    q.set("campaign", run.chain.campaign_id);
  } else {
    // A baseline test records its scenarios as "baseline+a+b".
    const scenarios = (run.scenario_id || "").split("+").filter((s) => s && s !== "baseline");
    if (scenarios.length) q.set("scenario", scenarios.join(","));
  }
  if (verify) q.set("verify", "1");
  return `/emulation?${q.toString()}`;
}

/** A run's name as a person would say it. */
export function runTitle(run: EmulationRun): string {
  if (run.chain?.name) return run.chain.name;
  const parts = (run.scenario_id || "").split("+").filter(Boolean);
  if (parts[0] === "baseline") return parts.length > 1 ? `Baseline test: ${parts.slice(1).join(" + ")}` : "Baseline test";
  return parts.length ? parts.join(" + ") : "Custom run";
}
