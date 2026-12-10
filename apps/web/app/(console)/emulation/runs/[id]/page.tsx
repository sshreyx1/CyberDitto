"use client";

import { useParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { ChevronRight, CircleCheck, CircleX, Info, OctagonX, SquareTerminal } from "lucide-react";
import {
  Button,
  Callout,
  cn,
  ErrorNotice,
  MetaList,
  Panel,
  PanelHeader,
  Skeleton,
  Tooltip,
} from "@cyberditto/ui";
import { api, ApiError, type EmulationRun, type Execution, type Outcome } from "@/lib/api";
import { formatDateTime, formatDuration } from "@/lib/format";
import { OUTCOME, OutcomePill, RunStatusPill } from "@/lib/status";
import { OutcomeSummary } from "@/components/outcome-summary";
import { ExecutionEvidenceSheet } from "@/components/execution-evidence";
import { IdText, Page } from "@/components/page";
import { useCrumb } from "@/components/shell/shell-context";
import { VerificationView } from "@/components/verification-view";
import { RunStages } from "@/components/run-stages";
import { EfficacyPanel } from "@/components/efficacy-panel";
import { DetectionHint } from "@/components/detection-hint";
import { RunFixPlan } from "@/components/run-fix-plan";
import { NextTests } from "@/components/next-tests";
import { RunDetections } from "@/components/run-detections";
import { AttackPath } from "@/components/attack-path";

const OUTCOME_TEXT: Record<Outcome, string> = {
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
  not_executed: "text-subtle",
  error: "text-danger",
  skipped: "text-subtle",
};

function time(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "--:--:--" : d.toLocaleTimeString(undefined, { hour12: false });
}

interface Line {
  t: string;
  tag: string;
  tagClass: string;
  text: string;
  dim?: boolean;
}

/** Everything the API returned about the run, as a chronological log. */
function buildLines(run: EmulationRun): Line[] {
  const lines: Line[] = [
    {
      t: time(run.created_at),
      tag: "run",
      tagClass: "text-subtle",
      text: `${run.id} · scenario ${run.scenario_id || "custom"} · ${run.test_guids.length} tests · twin ${run.twin_id.slice(0, 8)} · provider ${run.provider}`,
    },
    { t: time(run.created_at), tag: "catalog", tagClass: "text-subtle", text: `${run.catalog_source}@${run.catalog_commit.slice(0, 12)}`, dim: true },
  ];
  run.preflight.forEach((c) =>
    lines.push({
      t: time(run.created_at),
      tag: c.passed ? "pass" : "FAIL",
      tagClass: c.passed ? "text-blocked" : "text-missed",
      text: `${c.name}${c.detail ? ` — ${c.detail}` : ""}`,
    }),
  );
  if (run.authorisation_statement) {
    lines.push({ t: time(run.created_at), tag: "auth", tagClass: "text-subtle", text: `acknowledged by ${run.authorised_by}`, dim: true });
  }
  let phase: string | undefined;
  run.executions.forEach((e) => {
    if (run.verify_fixes && e.phase !== phase) {
      phase = e.phase;
      lines.push({
        t: time(e.started_at),
        tag: e.phase === "after" ? "after" : "before",
        tagClass: "text-accent",
        text: e.phase === "after" ? "fixes applied inside the twin; the same attacks again" : "attacks against the twin as copied",
      });
    }
    lines.push({
      t: time(e.started_at),
      tag: OUTCOME[e.outcome].label.toLowerCase(),
      tagClass: OUTCOME_TEXT[e.outcome],
      text: `${e.technique_id} ${e.test_name}${e.detail ? ` — ${e.detail}` : ""}`,
    });
  });
  if (run.status !== "running") {
    lines.push({
      t: run.finished_at ? time(run.finished_at) : "--:--:--",
      tag: run.status.replace("_", " "),
      tagClass: run.status === "completed" ? "text-fg" : "text-missed",
      text: run.detail || "",
    });
  }
  return lines;
}

function RunConsole({ run }: { run: EmulationRun }) {
  const lines = buildLines(run);
  const scroller = useRef<HTMLDivElement>(null);
  const count = lines.length;
  // Follow the tail like a terminal, scrolling the console only (never the page).
  useEffect(() => {
    const el = scroller.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [count]);

  return (
    // The console is always dark, in either theme: data-theme scopes the
    // dark token values to this subtree so outcome colours keep contrast.
    <div data-theme="dark" className="overflow-hidden rounded-lg border border-line bg-inset text-fg">
      <div className="flex items-center justify-between border-b border-line px-3 py-2">
        <span className="inline-flex items-center gap-2 text-xs text-muted">
          <SquareTerminal className="size-3.5" aria-hidden />
          Run console
        </span>
        <span className="font-mono text-2xs text-subtle">{lines.length} lines</span>
      </div>
      <div ref={scroller} role="log" aria-live="polite" aria-label="Run log" tabIndex={0} className="max-h-[460px] overflow-y-auto py-2 font-mono text-xs leading-6">
        <ol>
          {lines.map((l, i) => (
            <li key={i} className={cn("grid grid-cols-[2.5rem_4.5rem_6.5rem_1fr] gap-3 px-3 hover:bg-hover", l.dim && "text-muted")}>
              <span className="select-none text-right text-faint">{i + 1}</span>
              <span className="text-subtle">{l.t}</span>
              <span className={cn("truncate font-medium", l.tagClass)}>{l.tag}</span>
              <span className="min-w-0 break-words">{l.text}</span>
            </li>
          ))}
          {run.status === "running" && (
            <li className="grid grid-cols-[2.5rem_4.5rem_6.5rem_1fr] gap-3 px-3">
              <span />
              <span />
              <span className="text-detected">running</span>
              <span className="inline-flex items-center gap-1 text-muted">
                waiting for results
                <span className="inline-block h-3.5 w-1.5 animate-shimmer bg-fg" aria-hidden />
              </span>
            </li>
          )}
        </ol>
      </div>
    </div>
  );
}

export default function RunDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [run, setRun] = useState<EmulationRun | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [aborting, setAborting] = useState(false);
  const [inspect, setInspect] = useState<Execution | null>(null);

  useCrumb(id, run ? run.scenario_id || "custom run" : null);

  const load = useCallback(async () => {
    try {
      setRun(await api.getRun(id));
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? "Run not found." : "Could not load the run.");
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    load();
  }, [load]);

  // Poll while the run is in progress (a verifying run's slow steps, the
  // fixes and the second collection, don't need a 1 s poll).
  useEffect(() => {
    if (run?.status !== "running") return;
    const t = setInterval(load, run.verify_fixes ? 3000 : 1000);
    return () => clearInterval(t);
  }, [run?.status, run?.verify_fixes, load]);

  async function onAbort() {
    setAborting(true);
    try {
      setRun(await api.abortRun(id));
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Abort failed.");
    } finally {
      setAborting(false);
    }
  }

  if (error && !run) {
    return (
      <Page>
        <ErrorNotice>{error}</ErrorNotice>
      </Page>
    );
  }
  if (!run) {
    return (
      <Page wide>
        <div role="status" aria-label="Loading run">
          <Skeleton className="mb-6 h-14 rounded-lg" />
          <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
            <Skeleton className="h-96 rounded-lg" />
            <Skeleton className="h-72 rounded-lg" />
          </div>
        </div>
      </Page>
    );
  }

  const running = run.status === "running";
  const allNotExecuted = run.executions.length > 0 && run.executions.every((e) => e.outcome === "not_executed");
  const passed = run.preflight.filter((c) => c.passed).length;

  return (
    <Page wide>
      {/* Control bar: the kill switch is always on screen, enabled only while the run is live. */}
      <div className="sticky top-12 z-20 -mx-4 mb-5 border-b border-line bg-bg/95 px-4 py-3 backdrop-blur-sm lg:-mx-8 lg:px-8">
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-lg font-semibold tracking-tight text-fg">Run: {run.scenario_id || "custom"}</h1>
              <RunStatusPill status={run.status} />
            </div>
            <p className="mt-0.5 text-sm text-subtle">{run.detail}</p>
          </div>
          <OutcomeSummary executions={run.executions} />
          <Tooltip content={running ? "Abort the run, revert and power off the twin" : "Available while a run is in progress"}>
            <span tabIndex={running ? -1 : 0}>
              <Button variant="danger" size="lg" onClick={onAbort} loading={aborting} disabled={!running} leadingIcon={<OctagonX />}>
                {aborting ? "Stopping..." : "Kill switch: abort and revert"}
              </Button>
            </span>
          </Tooltip>
        </div>
      </div>

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      <RunStages run={run} />

      <VerificationView run={run} />

      <AttackPath run={run} />

      <RunFixPlan run={run} />
      <NextTests run={run} />

      {(run.provider === "fake" || allNotExecuted) && run.status !== "preflight_failed" && (
        <Callout icon={<Info />} className="mb-4">
          Nothing was actually executed. This instance uses the fake lab provider, which has no virtual machine, so every test
          is recorded as <code className="text-fg">not_executed</code> rather than guessed. Real outcomes (blocked, detected,
          logged, missed) need the QEMU lab provider (docs/lab.md).
        </Callout>
      )}

      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="space-y-4">
          <EfficacyPanel
            executions={run.executions.filter((e) => e.phase !== "after")}
            title={run.verify_fixes ? "How the twin's defences held up, before the fixes" : "How the twin's defences held up"}
          />
          {run.verify_fixes && run.executions.some((e) => e.phase === "after") && (
            <EfficacyPanel executions={run.executions.filter((e) => e.phase === "after")} title="After the fixes: the same attacks again" />
          )}
          <RunDetections run={run} />
          <RunConsole run={run} />

          <Panel aria-labelledby="tests-h">
            <PanelHeader id="tests-h" title="Tests" description={`${run.executions.length} of ${run.test_guids.length} reported`} />
            {run.executions.length === 0 ? (
              <p className="px-4 py-6 text-sm text-subtle">
                {run.status === "preflight_failed" ? "Preflight refused the run; nothing ran." : "No results yet."}
              </p>
            ) : (
              <ol className="relative px-4 py-3">
                {run.executions.map((e, i) => (
                  <li key={`${e.test_guid}-${i}`} className="relative flex gap-3 pb-4 last:pb-0">
                    {i < run.executions.length - 1 && <span aria-hidden className="absolute left-[7px] top-5 h-[calc(100%-1rem)] w-px bg-line-strong" />}
                    <span aria-hidden className={cn("relative mt-1 size-[15px] shrink-0 rounded-full border-2 border-current bg-bg", OUTCOME_TEXT[e.outcome])} />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-xs text-muted">{e.technique_id}</span>
                        <span className="text-sm text-fg">{e.test_name}</span>
                        <OutcomePill outcome={e.outcome} />
                        <span className="text-xs text-faint">{e.risk_tier}</span>
                        {run.verify_fixes && (
                          <span className="rounded-full border border-line px-1.5 text-2xs text-subtle">{e.phase === "after" ? "after fixes" : "before fixes"}</span>
                        )}
                      </div>
                      {e.detail && <p className="mt-0.5 text-xs text-subtle">{e.detail}</p>}
                      {e.phase !== "after" && run.status !== "running" && <DetectionHint execution={e} controls={run.verification?.controls} />}
                      <p className="mt-0.5 font-mono text-2xs text-faint">
                        {time(e.started_at)} · {formatDuration(e.started_at, e.finished_at)}
                      </p>
                    </div>
                    {e.evidence && (
                      <Button size="sm" variant="ghost" onClick={() => setInspect(e)} aria-label={`Evidence for ${e.test_name}`}>
                        Evidence
                        <ChevronRight aria-hidden />
                      </Button>
                    )}
                  </li>
                ))}
              </ol>
            )}
          </Panel>
        </div>

        <div className="space-y-4">
          <Panel aria-labelledby="pre-h">
            <PanelHeader id="pre-h" title="Preflight" description={`${passed} of ${run.preflight.length} checks passed`} />
            <ul className="divide-y divide-line">
              {run.preflight.map((c) => (
                <li key={c.id} className="flex gap-2.5 px-4 py-2.5">
                  {c.passed ? (
                    <CircleCheck className="mt-0.5 size-4 shrink-0 text-blocked" aria-hidden />
                  ) : (
                    <CircleX className="mt-0.5 size-4 shrink-0 text-missed" aria-hidden />
                  )}
                  <div className="min-w-0">
                    <p className="text-sm text-fg">
                      <span className="sr-only">{c.passed ? "Passed: " : "Failed: "}</span>
                      {c.name}
                    </p>
                    {c.detail && <p className="text-xs text-subtle">{c.detail}</p>}
                  </div>
                </li>
              ))}
            </ul>
            {run.authorisation_statement && (
              <p className="border-t border-line px-4 py-3 text-xs text-subtle">
                Acknowledged by {run.authorised_by}: “{run.authorisation_statement}”
              </p>
            )}
          </Panel>

          <Panel aria-labelledby="meta-h">
            <PanelHeader id="meta-h" title="Details" />
            <div className="p-4">
              <MetaList
                items={[
                  { label: "Twin", value: <IdText id={run.twin_id} full /> },
                  { label: "Provider", value: run.provider },
                  { label: "Catalog", value: <span className="font-mono text-xs">{`${run.catalog_source}@${run.catalog_commit.slice(0, 12)}`}</span> },
                  { label: "Started", value: formatDateTime(run.created_at) },
                  { label: "Finished", value: run.finished_at ? formatDateTime(run.finished_at) : "—" },
                  { label: "Duration", value: formatDuration(run.created_at, run.finished_at) },
                ]}
              />
            </div>
          </Panel>
        </div>
      </div>

      <ExecutionEvidenceSheet execution={inspect} onClose={() => setInspect(null)} />
    </Page>
  );
}
