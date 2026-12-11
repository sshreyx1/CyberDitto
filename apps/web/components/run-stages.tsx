import type { ReactNode } from "react";
import { Check, Circle, LoaderCircle, Minus, X } from "lucide-react";
import { cn } from "@cyberditto/ui";
import type { EmulationRun } from "@/lib/api";
import { plural } from "@/lib/format";

type StageState = "done" | "active" | "pending" | "failed" | "skipped";

interface Stage {
  key: string;
  title: string;
  state: StageState;
  note: string;
}

/** Where a fix-verifying run is, from the step its verification last reported. */
function verifyStep(detail: string | undefined): "assess_before" | "fix" | "recheck" | "retest" | null {
  const d = (detail ?? "").toLowerCase();
  if (d.startsWith("reading the twin")) return "assess_before";
  if (d.startsWith("restoring") || d.startsWith("applying")) return "fix";
  if (d.startsWith("re-reading")) return "recheck";
  if (d.startsWith("running the same")) return "retest";
  return null;
}

/** The run as a handful of plain stages, worked out from what the API reports. */
export function runStages(run: EmulationRun): Stage[] {
  const total = run.test_guids.length;
  const before = run.executions.filter((e) => e.phase !== "after").length;
  const after = run.executions.filter((e) => e.phase === "after").length;
  const running = run.status === "running";
  const refused = run.status === "preflight_failed";
  const v = run.verification;
  const step = running ? verifyStep(v?.detail) : null;
  const ended = !running;

  const stages: Stage[] = [];
  const passed = run.preflight.filter((c) => c.passed).length;
  // Isolation is proven after the run is recorded: the twin boots first.
  const checking = running && run.preflight.some((c) => c.pending);
  stages.push({
    key: "safety",
    title: "Safety checks",
    state: refused ? "failed" : checking ? "active" : "done",
    note: refused
      ? "Refused: nothing ran"
      : checking
        ? "Starting the twin and proving it is sealed off (a few minutes from cold)"
        : `${passed} of ${run.preflight.length} passed, twin sealed off`,
  });

  const attackDone = before >= total || (!running && !refused) || after > 0 || (step !== null && step !== "assess_before");
  stages.push({
    key: "attack",
    title: run.verify_fixes ? "Attack the twin as copied" : "Attack the twin",
    state: refused ? "skipped" : checking ? "pending" : attackDone ? (ended && run.status !== "completed" && before < total ? "failed" : "done") : "active",
    note: refused ? "Not started" : checking ? `${plural(total, "attack")} waiting for the safety checks` : step === "assess_before" ? "Reading its settings first" : `${before} of ${plural(total, "attack")} done`,
  });

  if (run.verify_fixes) {
    const failedAt = ended && v && v.status !== "completed" ? v : null;
    const unsupported = v?.status === "not_supported";
    const order = ["fix", "recheck", "retest"] as const;
    const reached = step ? order.indexOf(step as (typeof order)[number]) : -1;
    const completed = v?.status === "completed";
    const stateFor = (i: number): StageState => {
      if (refused || unsupported) return "skipped";
      if (completed) return "done";
      if (failedAt) return i === 0 ? "failed" : "skipped";
      if (!running) return "skipped";
      if (reached < 0) return "pending";
      return i < reached ? "done" : i === reached ? "active" : "pending";
    };
    stages.push({
      key: "fix",
      title: "Apply the fixes in the twin",
      state: stateFor(0),
      note: unsupported
        ? "This lab has no real machine to fix"
        : failedAt
          ? failedAt.detail || "Stopped"
          : v && v.fixes_applied > 0
            ? `${v.fixes_applied} fix settings applied`
            : "Reviewed fixes for its failed settings",
    });
    stages.push({ key: "recheck", title: "Re-check its settings", state: stateFor(1), note: "Score before and after" });
    stages.push({
      key: "retest",
      title: "Same attacks again",
      state: stateFor(2),
      note: after > 0 || completed ? `${after} of ${plural(total, "attack")} done` : "On the fixed twin",
    });
  }

  const lastBusy = stages.some((s) => s.state === "active");
  stages.push({
    key: "revert",
    title: "Restore the twin",
    state: ended ? (refused ? "skipped" : "done") : lastBusy ? "pending" : "active",
    note: ended ? "Back to its clean state" : "After the last attack",
  });
  return stages;
}

const ICON: Record<StageState, ReactNode> = {
  done: <Check className="size-3.5" strokeWidth={3} />,
  active: <LoaderCircle className="size-3.5 animate-spin" />,
  pending: <Circle className="size-2.5" />,
  failed: <X className="size-3.5" strokeWidth={3} />,
  skipped: <Minus className="size-3.5" />,
};

/** A plain-language progress strip above the technical run console. */
export function RunStages({ run }: { run: EmulationRun }) {
  const stages = runStages(run);
  return (
    <nav aria-label="Run stages" className="mb-4 overflow-hidden rounded-lg border border-line bg-line">
      {/* A grid that wraps rather than scrolls, so no stage is ever cut off. */}
      <ol className={cn("grid gap-px sm:grid-cols-2 md:grid-cols-3", stages.length > 4 ? "xl:grid-cols-6" : "xl:grid-cols-4")}>
        {stages.map((s, i) => (
          <li
            key={s.key}
            aria-current={s.state === "active" ? "step" : undefined}
            className={cn("relative flex min-w-0 gap-2.5 bg-surface px-4 py-3", s.state === "active" && "bg-accent-soft/40")}
          >
            <span
              aria-hidden
              className={cn(
                "mt-0.5 flex size-6 shrink-0 items-center justify-center rounded-full border",
                s.state === "done" && "border-transparent bg-brand text-[oklch(0.2_0.04_140)]",
                s.state === "active" && "border-accent text-accent",
                s.state === "pending" && "border-line-strong text-faint",
                s.state === "failed" && "border-missed bg-missed/15 text-missed",
                s.state === "skipped" && "border-line text-faint",
              )}
            >
              {ICON[s.state]}
            </span>
            <span className="min-w-0">
              <span className={cn("block font-mono text-2xs", s.state === "active" ? "text-muted" : "text-faint")}>
                {String(i + 1).padStart(2, "0")}
                <span className="sr-only"> {s.state}</span>
              </span>
              <span className={cn("block text-sm font-medium", s.state === "pending" || s.state === "skipped" ? "text-subtle" : "text-fg")}>{s.title}</span>
              <span className="block text-2xs leading-snug text-subtle">
                {s.note}
              </span>
            </span>
          </li>
        ))}
      </ol>
    </nav>
  );
}
