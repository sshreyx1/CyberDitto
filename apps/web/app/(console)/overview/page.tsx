"use client";

import Link from "next/link";
import { useEffect, useState, type ReactNode } from "react";
import {
  ArrowRight,
  CircleCheck,
  CircleDashed,
  CircleMinus,
  CircleQuestionMark,
  CircleX,
  ClipboardCheck,
  Crosshair,
  Layers,
  Radar,
  ScrollText,
  Server,
  ShieldCheck,
  ShieldX,
  Target,
} from "lucide-react";
import {
  Badge,
  Button,
  EmptyState,
  ErrorNotice,
  Panel,
  PanelHeader,
  ScoreGauge,
  Skeleton,
  Sparkline,
  StackedBar,
  Stat,
} from "@cyberditto/ui";
import { api, ApiError, type Asset, type Assessment, type EmulationRun, type GapsResult, type Twin } from "@/lib/api";
import { formatDateTime, formatRelative, formatScore, newestFirst, plural } from "@/lib/format";
import { RunStatusPill, SeverityLabel, TWIN_BUILD_STATES } from "@/lib/status";
import { countOutcomes, OutcomeSummary } from "@/components/outcome-summary";
import { Page, PageHeader } from "@/components/page";

interface Data {
  assets: Asset[] | null;
  twins: Twin[] | null;
  assessments: Assessment[] | null;
  runs: EmulationRun[] | null;
  errors: string[];
}

const RECENT_RUNS = 5;
const TOP_GAPS = 5;

function value<T>(r: PromiseSettledResult<T>, errors: string[], what: string): T | null {
  if (r.status === "fulfilled") return r.value;
  errors.push(`${what}: ${r.reason instanceof ApiError ? r.reason.message : "could not load"}`);
  return null;
}

function NextAction({ data, gaps }: { data: Data; gaps: GapsResult | null }) {
  let text: ReactNode = null;
  let href = "";
  let cta = "";
  if (data.assets && data.assets.length === 0) {
    text = "Add the first machine you want to assess.";
    href = "/assets";
    cta = "Add an asset";
  } else if (data.assessments && data.assessments.length === 0) {
    text = "Upload a collector snapshot to an asset and assess it to get a posture score.";
    href = "/assets";
    cta = "Open assets";
  } else if (data.twins && data.twins.filter((t) => t.state !== "destroyed").length === 0) {
    text = "Build a twin so attack techniques have somewhere safe to run.";
    href = "/twins";
    cta = "Build a twin";
  } else if (data.runs && data.runs.length === 0) {
    text = "Run an emulation scenario against a twin to collect attack evidence.";
    href = "/emulation";
    cta = "Start a run";
  } else if (gaps && gaps.gaps[0]) {
    const g = gaps.gaps[0];
    text = (
      <>
        Top gap: <span className="font-mono text-xs text-muted">{g.control_id}</span> {g.title}
      </>
    );
    href = `/assessments/${gaps.assessment_id}`;
    cta = "Review gaps";
  }
  if (!text) return null;
  return (
    <div className="mb-4 flex flex-wrap items-center gap-3 rounded-lg border border-line bg-surface px-4 py-3">
      <span className="text-2xs font-medium uppercase tracking-[0.06em] text-faint">Next</span>
      <span className="min-w-0 flex-1 text-sm text-fg">{text}</span>
      <Button asChild size="sm">
        <Link href={href}>
          {cta}
          <ArrowRight aria-hidden />
        </Link>
      </Button>
    </div>
  );
}

function PosturePanel({ assessments }: { assessments: Assessment[] | null }) {
  if (assessments === null) return <Skeleton className="h-full min-h-56 rounded-lg" />;
  const ordered = newestFirst(assessments);
  const latest = ordered[0];
  if (!latest) {
    return (
      <Panel className="h-full">
        <PanelHeader title="Posture" />
        <EmptyState compact icon={<ClipboardCheck />} title="No assessments yet" description="Assess a snapshot or a twin to get a posture score." />
      </Panel>
    );
  }
  const previous = ordered[1];
  const trend = [...ordered]
    .reverse()
    .slice(-20)
    .map((a) => a.score)
    .filter((s): s is number => s !== null);
  const delta = previous && previous.score !== null && latest.score !== null ? latest.score - previous.score : null;

  return (
    <Panel className="h-full" aria-labelledby="posture-h">
      <PanelHeader
        id="posture-h"
        title="Posture"
        description={
          <>
            Latest assessment,{" "}
            <Link href={`/assessments/${latest.id}`} className="underline-offset-2 hover:text-fg hover:underline">
              {formatRelative(latest.created_at)}
            </Link>
          </>
        }
        actions={<Badge tone="outline">{latest.twin_id ? "twin" : "snapshot"}</Badge>}
      />
      <div className="flex flex-wrap items-center gap-6 p-4">
        <ScoreGauge value={latest.score} label="Latest posture score" caption="of 100" size={128} />
        <div className="min-w-[220px] flex-1">
          <div className="flex items-end gap-4">
            <div>
              <p className="text-xs text-subtle">Change vs previous</p>
              <p className="mt-0.5 text-lg font-medium tabular-nums text-fg">
                {delta === null ? "—" : `${delta > 0 ? "+" : ""}${formatScore(delta)}`}
              </p>
            </div>
            {trend.length >= 2 && (
              <div className="ml-auto text-right">
                <Sparkline values={trend} domain={[0, 100]} label={`Score across the last ${trend.length} assessments`} width={132} height={32} />
                <p className="text-2xs text-faint">last {trend.length} assessments</p>
              </div>
            )}
          </div>
          <StackedBar
            className="mt-4"
            label="Latest control results"
            segments={[
              { key: "pass", label: "Passed", value: latest.counts.passed, tone: "blocked", icon: <CircleCheck /> },
              { key: "fail", label: "Failed", value: latest.counts.failed, tone: "missed", icon: <CircleX /> },
              { key: "unknown", label: "Unknown", value: latest.counts.unknown, tone: "logged", icon: <CircleQuestionMark /> },
              { key: "na", label: "N/A", value: latest.counts.not_applicable, tone: "neutral", icon: <CircleMinus /> },
            ]}
          />
        </div>
      </div>
    </Panel>
  );
}

function InventoryPanel({ assets, twins, runs }: { assets: Asset[] | null; twins: Twin[] | null; runs: EmulationRun[] | null }) {
  if (assets === null && twins === null) return <Skeleton className="h-full min-h-56 rounded-lg" />;
  const live = (twins ?? []).filter((t) => t.state !== "destroyed");
  const ready = live.filter((t) => t.state === "ready" || t.state === "running" || t.state === "stopped").length;
  const building = live.filter((t) => TWIN_BUILD_STATES.includes(t.state)).length;
  const failed = live.filter((t) => t.state === "failed").length;
  const providers = [...new Set([...(twins ?? []).map((t) => t.provider), ...(runs ?? []).map((r) => r.provider)])];

  return (
    <Panel className="h-full" aria-labelledby="inv-h">
      <PanelHeader id="inv-h" title="Inventory and lab" />
      <div className="grid grid-cols-2 gap-5 p-4">
        <Stat icon={<Server aria-hidden />} label="Assets" value={assets?.length ?? "—"} />
        <Stat
          icon={<Layers aria-hidden />}
          label="Twins"
          value={live.length}
          hint={live.length > 0 ? [`${ready} built`, building > 0 && `${building} building`, failed > 0 && `${failed} failed`].filter(Boolean).join(" · ") : undefined}
        />
      </div>
      <div className="border-t border-line px-4 py-3">
        <p className="text-xs text-subtle">Lab provider</p>
        {providers.length === 0 ? (
          <p className="mt-1 text-sm text-muted">None in use yet</p>
        ) : (
          <div className="mt-1.5 flex flex-wrap gap-1.5">
            {providers.map((p) => (
              <Badge key={p} tone={p === "fake" ? "outline" : "neutral"}>
                {p}
              </Badge>
            ))}
          </div>
        )}
        {providers.includes("fake") && <p className="mt-1.5 text-xs text-faint">The fake provider has no VM: tests are recorded, not executed.</p>}
      </div>
    </Panel>
  );
}

function EmulationPanel({ runs }: { runs: EmulationRun[] | null }) {
  if (runs === null) return <Skeleton className="h-full min-h-56 rounded-lg" />;
  const executions = runs.flatMap((r) => r.executions);
  const c = countOutcomes(executions);
  return (
    <Panel className="h-full" aria-labelledby="emu-h">
      <PanelHeader id="emu-h" title="Attack evidence" description={`${plural(runs.length, "run")} · ${plural(executions.length, "test result")}`} />
      {executions.length === 0 ? (
        <EmptyState compact icon={<Crosshair />} title="No test results yet" description="Outcomes appear once a run reports them." />
      ) : (
        <div className="p-4">
          <StackedBar
            label="Outcomes across all runs"
            segments={[
              { key: "blocked", label: "Blocked", value: c.blocked ?? 0, tone: "blocked", icon: <ShieldCheck /> },
              { key: "detected", label: "Detected", value: c.detected ?? 0, tone: "detected", icon: <Radar /> },
              { key: "logged", label: "Logged", value: c.logged ?? 0, tone: "logged", icon: <ScrollText /> },
              { key: "missed", label: "Missed", value: c.missed ?? 0, tone: "missed", icon: <ShieldX /> },
              { key: "not_executed", label: "Not executed", value: (c.not_executed ?? 0) + (c.skipped ?? 0) + (c.error ?? 0), tone: "neutral", icon: <CircleDashed /> },
            ]}
          />
        </div>
      )}
    </Panel>
  );
}

function TopGaps({ latest, gaps, error }: { latest: Assessment | undefined; gaps: GapsResult | null; error: string | null }) {
  return (
    <Panel aria-labelledby="gaps-h">
      <PanelHeader
        id="gaps-h"
        title="Top gaps"
        description="Failed controls from the latest assessment, ranked by attack evidence"
        actions={
          latest && (
            <Button asChild size="sm" variant="ghost">
              <Link href={`/assessments/${latest.id}`}>
                View all <ArrowRight aria-hidden />
              </Link>
            </Button>
          )
        }
      />
      {!latest ? (
        <EmptyState compact icon={<Target />} title="No assessment yet" description="Gaps are computed from an assessment's failed controls." />
      ) : error ? (
        <ErrorNotice className="m-4">{error}</ErrorNotice>
      ) : gaps === null ? (
        <div className="space-y-2 p-4">
          {Array.from({ length: 4 }, (_, i) => (
            <Skeleton key={i} className="h-9" />
          ))}
        </div>
      ) : gaps.gaps.length === 0 ? (
        <EmptyState compact icon={<CircleCheck />} title="No gaps" description="The latest assessment has no failed controls." />
      ) : (
        <ol className="divide-y divide-line">
          {gaps.gaps.slice(0, TOP_GAPS).map((g, i) => (
            <li key={g.control_id} className="grid grid-cols-[1.5rem_3rem_1fr_auto] items-center gap-3 px-4 py-2.5">
              <span className="font-mono text-xs text-faint">{i + 1}</span>
              <span className="font-medium tabular-nums text-fg">{g.priority}</span>
              <span className="min-w-0">
                <span className="block truncate text-sm text-fg">{g.title}</span>
                <span className="font-mono text-2xs text-subtle">{g.control_id}</span>
              </span>
              <SeverityLabel severity={g.severity} />
            </li>
          ))}
        </ol>
      )}
    </Panel>
  );
}

function RecentRuns({ runs }: { runs: EmulationRun[] | null }) {
  const recent = runs ? newestFirst(runs).slice(0, RECENT_RUNS) : null;
  return (
    <Panel aria-labelledby="runs-h">
      <PanelHeader
        id="runs-h"
        title="Recent runs"
        actions={
          <Button asChild size="sm" variant="ghost">
            <Link href="/emulation">
              Emulation <ArrowRight aria-hidden />
            </Link>
          </Button>
        }
      />
      {recent === null ? (
        <div className="space-y-2 p-4">
          <Skeleton className="h-9" />
          <Skeleton className="h-9" />
        </div>
      ) : recent.length === 0 ? (
        <EmptyState compact icon={<Crosshair />} title="No runs yet" description="Start an emulation run against a built twin." />
      ) : (
        <ul className="divide-y divide-line">
          {recent.map((r) => (
            <li key={r.id}>
              <Link href={`/emulation/runs/${r.id}`} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2.5 hover:bg-hover">
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm text-fg">{r.scenario_id || "custom"}</span>
                  <span className="text-2xs text-subtle" title={formatDateTime(r.created_at)}>
                    {formatRelative(r.created_at)} · twin <span className="font-mono">{r.twin_id.slice(0, 8)}</span>
                  </span>
                </span>
                <OutcomeSummary executions={r.executions} />
                <RunStatusPill status={r.status} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  );
}

export default function OverviewPage() {
  const [data, setData] = useState<Data>({ assets: null, twins: null, assessments: null, runs: null, errors: [] });
  const [gaps, setGaps] = useState<GapsResult | null>(null);
  const [gapsError, setGapsError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([api.listAssets(), api.listTwins(), api.listAssessments(), api.listRuns()]).then(([a, t, s, r]) => {
      if (cancelled) return;
      const errors: string[] = [];
      const next: Data = {
        assets: value(a, errors, "Assets")?.assets ?? null,
        twins: value(t, errors, "Twins")?.twins ?? null,
        assessments: value(s, errors, "Assessments")?.assessments ?? null,
        runs: value(r, errors, "Runs")?.runs ?? null,
        errors,
      };
      setData(next);
      const latest = next.assessments ? newestFirst(next.assessments)[0] : undefined;
      if (latest) {
        api
          .getGaps(latest.id)
          .then((g) => !cancelled && setGaps(g))
          .catch((err) => !cancelled && setGapsError(err instanceof ApiError ? err.message : "Could not load gaps."));
      }
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const latest = data.assessments ? newestFirst(data.assessments)[0] : undefined;
  const loaded = data.assets !== null || data.errors.length > 0;

  return (
    <Page wide>
      <PageHeader title="Overview" description="Posture, attack evidence and lab state for this workspace." />
      {data.errors.length > 0 && (
        <ErrorNotice className="mb-4" title="Some data could not be loaded">
          {data.errors.join(" · ")}
        </ErrorNotice>
      )}
      {loaded && <NextAction data={data} gaps={gaps} />}
      <div className="grid gap-4 lg:grid-cols-12">
        <div className="lg:col-span-5">
          <PosturePanel assessments={data.assessments ?? (loaded ? [] : null)} />
        </div>
        <div className="lg:col-span-3">
          <InventoryPanel assets={data.assets} twins={data.twins} runs={data.runs} />
        </div>
        <div className="lg:col-span-4">
          <EmulationPanel runs={data.runs ?? (loaded ? [] : null)} />
        </div>
        <div className="lg:col-span-7">
          <TopGaps latest={latest} gaps={gaps} error={gapsError} />
        </div>
        <div className="lg:col-span-5">
          <RecentRuns runs={data.runs ?? (loaded ? [] : null)} />
        </div>
      </div>
    </Page>
  );
}
