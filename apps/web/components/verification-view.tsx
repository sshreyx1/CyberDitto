import { ArrowRight, CircleAlert, LoaderCircle, ShieldCheck, TriangleAlert } from "lucide-react";
import { Callout, cn, Panel, PanelHeader, ScoreGauge } from "@cyberditto/ui";
import type { EmulationRun, FindingStatus } from "@/lib/api";
import { formatScore } from "@/lib/format";
import { OutcomePill } from "@/lib/status";

const STATUS_TEXT: Record<FindingStatus | "", string> = {
  pass: "fixed",
  fail: "still failing",
  unknown: "couldn't tell",
  not_applicable: "n/a",
  "": "—",
};

function ControlStatus({ s }: { s: FindingStatus | "" }) {
  return (
    <span
      className={cn(
        "text-xs font-medium",
        s === "pass" ? "text-blocked" : s === "fail" ? "text-missed" : "text-subtle",
      )}
    >
      {STATUS_TEXT[s]}
    </span>
  );
}

/**
 * The fix-and-retest result: the twin's score and each attack's outcome
 * before the fixes and after them. This is the proof that the remediation
 * script does what it says, before anyone runs it on the real machine.
 */
export function VerificationView({ run }: { run: EmulationRun }) {
  if (!run.verify_fixes) return null;
  const v = run.verification;
  if (!v || v.status === "running") {
    return (
      <Callout icon={<LoaderCircle className="animate-spin" />} className="mb-4">
        <span className="font-medium text-fg">Proving the fixes.</span> Attacks run first, then the reviewed fixes are applied inside
        the twin, then the same attacks run again. This page updates on its own.
      </Callout>
    );
  }
  if (v.status !== "completed") {
    return (
      <Callout icon={<CircleAlert />} tone="caution" className="mb-4">
        <span className="font-medium text-fg">The fixes could not be proven in this run.</span> {v.detail}
      </Callout>
    );
  }
  const improved = v.tests.filter((t) => t.improved).length;
  const regressed = v.tests.filter((t) => t.regressed).length;
  const fixed = v.controls.filter((c) => c.before === "fail" && c.after === "pass").length;
  return (
    <Panel className="mb-4" aria-labelledby="verify-h">
      <PanelHeader
        id="verify-h"
        title="Before and after the fixes"
        description={`${v.fixes_applied} fixes applied inside the twin${v.fixes_failed ? `, ${v.fixes_failed} refused by Windows` : ""}.`}
      />
      <div className="grid gap-6 p-4 md:grid-cols-[auto_1fr]">
        <div className="flex items-center gap-3">
          <ScoreGauge value={v.score_before} label="Score before the fixes" caption="before" size={96} />
          <ArrowRight className="size-5 text-faint" aria-hidden />
          <ScoreGauge value={v.score_after} label="Score after the fixes" caption="after" size={96} />
        </div>
        <div className="grid content-center gap-2 text-sm">
          <p className="flex items-center gap-2 text-fg">
            <ShieldCheck className="size-4 text-blocked" aria-hidden />
            {fixed} of {v.controls.length} failing settings fixed ({formatScore(v.score_before)} → {formatScore(v.score_after)})
          </p>
          <p className="flex items-center gap-2 text-fg">
            <ShieldCheck className="size-4 text-blocked" aria-hidden />
            {improved} of {v.tests.length} attacks that got through before were stopped or caught after
          </p>
          {regressed > 0 && (
            <p className="flex items-center gap-2 text-missed">
              <TriangleAlert className="size-4" aria-hidden />
              {regressed} attacks did better after the fixes: review them before applying the script
            </p>
          )}
        </div>
      </div>
      {v.tests.length > 0 && (
        <div className="border-t border-line">
          <p className="px-4 pt-3 text-2xs font-medium uppercase tracking-[0.06em] text-faint">Attacks</p>
          <ul className="divide-y divide-line">
            {v.tests.map((t) => (
              <li key={t.test_guid} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2">
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm text-fg">{t.test_name}</span>
                  <span className="font-mono text-2xs text-subtle">{t.technique_id}</span>
                </span>
                <OutcomePill outcome={t.before} />
                <ArrowRight className="size-3.5 text-faint" aria-hidden />
                <OutcomePill outcome={t.after} />
              </li>
            ))}
          </ul>
        </div>
      )}
      {v.controls.length > 0 && (
        <div className="border-t border-line">
          <p className="px-4 pt-3 text-2xs font-medium uppercase tracking-[0.06em] text-faint">Settings</p>
          <ul className="divide-y divide-line">
            {v.controls.map((c) => (
              <li key={c.control_id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2">
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm text-fg">{c.title}</span>
                  <span className="text-2xs text-subtle">
                    <span className="font-mono">{c.control_id}</span> · {c.automated ? "fixed by the script" : "manual fix, not in the script"}
                  </span>
                </span>
                <ControlStatus s={c.after} />
              </li>
            ))}
          </ul>
        </div>
      )}
      {v.fix_errors && v.fix_errors.length > 0 && (
        <details className="border-t border-line px-4 py-3 text-xs text-subtle">
          <summary className="cursor-pointer">What Windows refused ({v.fix_errors.length})</summary>
          <ul className="mt-2 space-y-1 font-mono text-2xs">
            {v.fix_errors.map((e, i) => (
              <li key={i}>{e}</li>
            ))}
          </ul>
        </details>
      )}
    </Panel>
  );
}
