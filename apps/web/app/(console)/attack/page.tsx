"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useMemo, useState } from "react";
import { CircleDashed, Download, ExternalLink, Grid3x3, ShieldCheck, TriangleAlert } from "lucide-react";
import { EfficacyPanel } from "@/components/efficacy-panel";
import {
  Badge,
  Button,
  Checkbox,
  CodeBlock,
  NativeSelect,
  cn,
  EmptyState,
  ErrorNotice,
  Panel,
  Segmented,
  Sheet,
  SheetContent,
  SheetSection,
  Skeleton,
  toast,
  type BadgeTone,
} from "@cyberditto/ui";
import { api, ApiError, type Assessment, type Asset, type AttackCatalog, type CatalogTest, type EmulationRun, type GapsResult, type Outcome, type Severity } from "@/lib/api";
import { attackUrl, tacticsFor, TACTICS, techniqueName, UNMAPPED_TACTIC, type Tactic } from "@/lib/attack";
import { formatDateTime, formatRelative, newestFirst, plural } from "@/lib/format";
import { OUTCOME, OUTCOME_RANK, OutcomePill, SeverityLabel } from "@/lib/status";
import { downloadReport } from "@/components/report-export";
import { Page, PageHeader } from "@/components/page";
import { CoverageTabs } from "@/components/coverage-tabs";

interface Observation {
  runId: string;
  testName: string;
  outcome: Outcome;
  at: string;
}

interface TechniqueCell {
  id: string;
  name: string;
  tactics: string[];
  tests: CatalogTest[];
  observations: Observation[];
  gaps: { control_id: string; title: string; severity: Severity }[];
  best: Outcome | null;
}

type Layer = "outcome" | "exposure";

const CELL_TONE: Record<BadgeTone, string> = {
  blocked: "border-blocked/35 bg-blocked/[0.12]",
  detected: "border-detected/35 bg-detected/[0.12]",
  logged: "border-logged/35 bg-logged/[0.12]",
  missed: "border-missed/40 bg-missed/[0.14]",
  neutral: "border-line-strong bg-active",
  danger: "border-danger/40 bg-danger/[0.12]",
  outline: "border-line-strong bg-hover",
  accent: "border-accent/35 bg-accent-soft",
};

const ICON_TONE: Record<BadgeTone, string> = {
  blocked: "text-blocked",
  detected: "text-detected",
  logged: "text-logged",
  missed: "text-missed",
  neutral: "text-subtle",
  danger: "text-danger",
  outline: "text-subtle",
  accent: "text-accent",
};

function buildCells(catalog: AttackCatalog | null, runs: EmulationRun[], gaps: GapsResult | null): TechniqueCell[] {
  const cells = new Map<string, TechniqueCell>();
  const get = (id: string, name?: string): TechniqueCell => {
    let c = cells.get(id);
    if (!c) {
      c = { id, name: techniqueName(id, name), tactics: tacticsFor(id), tests: [], observations: [], gaps: [], best: null };
      cells.set(id, c);
    } else if (name && c.name === id) {
      c.name = name;
    }
    return c;
  };
  catalog?.tests.forEach((t) => get(t.technique_id, t.technique_name).tests.push(t));
  // Only the twin as copied: a fix-verifying run's second pass attacked the
  // twin with fixes the real machine doesn't have yet.
  runs.forEach((r) =>
    r.executions
      .filter((e) => e.phase !== "after")
      .forEach((e) => get(e.technique_id).observations.push({ runId: r.id, testName: e.test_name, outcome: e.outcome, at: e.started_at })),
  );
  gaps?.gaps.forEach((g) => g.techniques.forEach((t) => get(t.technique_id).gaps.push({ control_id: g.control_id, title: g.title, severity: g.severity })));
  cells.forEach((c) => {
    const ranks = c.observations.map((o) => OUTCOME_RANK.indexOf(o.outcome));
    c.best = ranks.length ? (OUTCOME_RANK[Math.min(...ranks)] ?? null) : null;
  });
  return [...cells.values()].sort((a, b) => a.id.localeCompare(b.id));
}

function exposureTone(n: number): BadgeTone {
  if (n === 0) return "outline";
  if (n >= 3) return "missed";
  return "logged";
}

function cellTone(cell: TechniqueCell, layer: Layer): BadgeTone {
  if (layer === "exposure") return exposureTone(cell.gaps.length);
  return cell.best ? OUTCOME[cell.best].tone : "outline";
}

/** Worst outcome first, then failed controls, then untested; ties by ID. */
const CONCERN: Record<string, number> = { missed: 0, logged: 1, detected: 2, blocked: 3, error: 4, skipped: 5, not_executed: 6 };
function concern(c: TechniqueCell): number {
  if (c.best) return CONCERN[c.best] ?? 6;
  return c.gaps.length > 0 ? 7 : 8;
}
function byConcern(a: TechniqueCell, b: TechniqueCell): number {
  return concern(a) - concern(b) || a.id.localeCompare(b.id);
}

/**
 * A column folds its untested techniques: everything tested or exposed by
 * a failed control shows, then untested ones up to three cells in all.
 */
const MIN_CELLS = 3;
function visibleCells(list: TechniqueCell[]): TechniqueCell[] {
  const known = list.filter((c) => c.best !== null || c.gaps.length > 0);
  return list.slice(0, Math.max(known.length, Math.min(MIN_CELLS, list.length)));
}

const BAR_TONE: Record<string, string> = { blocked: "bg-blocked", detected: "bg-detected", logged: "bg-logged", missed: "bg-missed" };

/** The column's outcomes as one thin stacked bar; untested is the track. */
function OutcomeBar({ cells }: { cells: TechniqueCell[] }) {
  if (cells.length === 0) return null;
  const counts = (["missed", "logged", "detected", "blocked"] as const).map((o) => [o, cells.filter((c) => c.best === o).length] as const);
  return (
    <div aria-hidden className="mt-1.5 flex h-1 overflow-hidden rounded-full bg-active">
      {counts.map(([o, n]) => (n > 0 ? <span key={o} className={BAR_TONE[o]} style={{ width: `${(n / cells.length) * 100}%` }} /> : null))}
    </div>
  );
}

function Cell({ cell, layer, onOpen }: { cell: TechniqueCell; layer: Layer; onOpen: () => void }) {
  const tone = cellTone(cell, layer);
  const status =
    layer === "exposure"
      ? cell.gaps.length > 0
        ? `${plural(cell.gaps.length, "failed control")}`
        : "No failed controls"
      : cell.best
        ? OUTCOME[cell.best].label
        : "Untested";
  const icon = layer === "exposure" ? (cell.gaps.length > 0 ? <TriangleAlert /> : null) : cell.best ? OUTCOME[cell.best].icon : <CircleDashed />;
  return (
    <button
      type="button"
      onClick={onOpen}
      className={cn(
        "group w-full rounded-md border px-2 py-1.5 text-left transition-[border-color,filter] duration-100 hover:brightness-110 hover:border-fg/40",
        CELL_TONE[tone],
      )}
    >
      <span className="flex items-center justify-between gap-1">
        <span className="font-mono text-2xs text-muted">{cell.id}</span>
        <span className={cn("inline-flex [&_svg]:size-3", ICON_TONE[tone])} aria-hidden>
          {icon}
        </span>
      </span>
      <span className="mt-0.5 line-clamp-2 block text-xs leading-snug text-fg">{cell.name}</span>
      <span className="sr-only">: {status}.</span>
      <span className="mt-1 flex items-center gap-2 text-2xs text-subtle">
        {cell.observations.length > 0 && <span>{plural(cell.observations.length, "result")}</span>}
        {cell.gaps.length > 0 && layer === "outcome" && (
          <span className="inline-flex items-center gap-0.5 text-logged">
            <TriangleAlert className="size-2.5" aria-hidden />
            {cell.gaps.length}
          </span>
        )}
      </span>
    </button>
  );
}

function Legend({ layer }: { layer: Layer }) {
  const items: { tone: BadgeTone; icon: React.ReactNode; label: string }[] =
    layer === "outcome"
      ? [
          ...(["blocked", "detected", "logged", "missed", "not_executed"] as Outcome[]).map((o) => ({ tone: OUTCOME[o].tone, icon: OUTCOME[o].icon, label: OUTCOME[o].label })),
          { tone: "outline", icon: <CircleDashed />, label: "Untested" },
        ]
      : [
          { tone: "missed", icon: <TriangleAlert />, label: "3+ failed controls" },
          { tone: "logged", icon: <TriangleAlert />, label: "1–2 failed controls" },
          { tone: "outline", icon: null, label: "None" },
        ];
  return (
    <ul className="flex flex-wrap items-center gap-x-4 gap-y-1.5" aria-label="Legend">
      {items.map((i) => (
        <li key={i.label} className="flex items-center gap-1.5 text-xs text-muted">
          <span className={cn("inline-flex size-4 items-center justify-center rounded-[4px] border [&_svg]:size-2.5", CELL_TONE[i.tone], ICON_TONE[i.tone])} aria-hidden>
            {i.icon}
          </span>
          {i.label}
        </li>
      ))}
    </ul>
  );
}

function TechniqueDrawer({ cell, latestAssessmentId, onClose }: { cell: TechniqueCell | null; latestAssessmentId?: string; onClose: () => void }) {
  return (
    <Sheet open={cell !== null} onOpenChange={(o) => !o && onClose()}>
      {cell && (
        <SheetContent
          size="lg"
          title={cell.name}
          meta={
            <>
              <Badge tone="outline">
                <span className="font-mono">{cell.id}</span>
              </Badge>
              {cell.best ? <OutcomePill outcome={cell.best} /> : <Badge tone="outline">Untested</Badge>}
            </>
          }
          description={
            cell.tactics.length > 0
              ? cell.tactics.map((t) => TACTICS.find((x) => x.shortname === t)?.name ?? t).join(" · ")
              : "Tactic not in the local reference table"
          }
        >
          <SheetSection title={`Results (${cell.observations.length})`}>
            {cell.observations.length === 0 ? (
              <p className="text-sm text-subtle">No run has executed a test for this technique yet.</p>
            ) : (
              <ul className="divide-y divide-line">
                {newestFirst(cell.observations.map((o) => ({ ...o, created_at: o.at }))).map((o, i) => (
                  <li key={`${o.runId}-${i}`} className="flex items-center gap-3 py-2 text-sm">
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-fg">{o.testName}</span>
                      <Link href={`/emulation/runs/${o.runId}`} className="text-xs text-subtle hover:text-fg hover:underline">
                        run <span className="font-mono">{o.runId.slice(0, 8)}</span> · {formatRelative(o.at)}
                      </Link>
                    </span>
                    <OutcomePill outcome={o.outcome} />
                  </li>
                ))}
              </ul>
            )}
          </SheetSection>
          <SheetSection title={`Failed controls that enable it (${cell.gaps.length})`}>
            {cell.gaps.length === 0 ? (
              <p className="text-sm text-subtle">None in the latest assessment.</p>
            ) : (
              <ul className="space-y-1.5">
                {cell.gaps.map((g) => (
                  <li key={g.control_id} className="flex items-center gap-2 text-sm">
                    <span className="font-mono text-xs text-subtle">{g.control_id}</span>
                    {latestAssessmentId ? (
                      <Link href={`/assessments/${latestAssessmentId}`} className="min-w-0 flex-1 truncate text-fg hover:underline">
                        {g.title}
                      </Link>
                    ) : (
                      <span className="min-w-0 flex-1 truncate text-fg">{g.title}</span>
                    )}
                    <SeverityLabel severity={g.severity} />
                  </li>
                ))}
              </ul>
            )}
          </SheetSection>
          <SheetSection title={`Catalog tests (${cell.tests.length})`}>
            {cell.tests.length === 0 ? (
              <p className="text-sm text-subtle">The pinned catalog has no curated test for this technique.</p>
            ) : (
              <div className="space-y-4">
                {cell.tests.map((t) => (
                  <div key={t.guid}>
                    <p className="flex flex-wrap items-center gap-2 text-sm text-fg">
                      {t.name}
                      <Badge size="sm" tone={t.risk_tier === "intrusive" ? "logged" : "outline"}>
                        {t.risk_tier}
                      </Badge>
                      {t.elevation_required && (
                        <Badge size="sm" tone="outline">
                          elevated
                        </Badge>
                      )}
                    </p>
                    {t.description && <p className="mt-1 text-xs text-subtle">{t.description}</p>}
                    <CodeBlock className="mt-2" caption={`${t.executor} command`}>
                      {t.command}
                    </CodeBlock>
                  </div>
                ))}
              </div>
            )}
          </SheetSection>
          <SheetSection title="Reference">
            <a href={attackUrl(cell.id)} target="_blank" rel="noreferrer noopener" className="inline-flex items-center gap-1.5 text-sm text-fg hover:underline">
              {cell.id} on attack.mitre.org
              <ExternalLink className="size-3.5 text-subtle" aria-hidden />
              <span className="sr-only">(opens in a new tab)</span>
            </a>
          </SheetSection>
        </SheetContent>
      )}
    </Sheet>
  );
}

function AttackMatrix() {
  const router = useRouter();
  const params = useSearchParams();
  const selectedId = params.get("technique");
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [runs, setRuns] = useState<EmulationRun[] | null>(null);
  const [gaps, setGaps] = useState<GapsResult | null>(null);
  const [latestId, setLatestId] = useState<string | undefined>();
  const [latestAt, setLatestAt] = useState<string | undefined>();
  const [errors, setErrors] = useState<string[]>([]);
  const [layer, setLayer] = useState<Layer>("outcome");
  const [showEmpty, setShowEmpty] = useState(false);
  const [showUntested, setShowUntested] = useState(false);
  const [openCols, setOpenCols] = useState<Set<string>>(() => new Set());
  const [exporting, setExporting] = useState(false);
  const [assessments, setAssessments] = useState<Assessment[]>([]);
  const [machines, setMachines] = useState<Asset[]>([]);
  // Which machine each snapshot and twin belongs to, to filter by machine.
  const [snapAsset, setSnapAsset] = useState<Map<string, string>>(() => new Map());
  const [twinSnap, setTwinSnap] = useState<Map<string, string>>(() => new Map());
  const machine = params.get("machine") ?? "all";

  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([api.getAttackCatalog(), api.listRuns(), api.listAssessments(), api.listTwins(), api.listAssets()]).then(async ([c, r, a, t, m]) => {
      if (cancelled) return;
      const errs: string[] = [];
      if (c.status === "fulfilled") setCatalog(c.value);
      else errs.push("Catalog could not be loaded");
      if (r.status === "fulfilled") setRuns(r.value.runs);
      else {
        setRuns([]);
        errs.push("Runs could not be loaded");
      }
      if (a.status === "fulfilled") setAssessments(a.value.assessments);
      else errs.push("Assessments could not be loaded");
      if (t.status === "fulfilled") setTwinSnap(new Map(t.value.twins.map((tw) => [tw.id, tw.snapshot_id])));
      setErrors(errs);
      if (m.status === "fulfilled") {
        setMachines(m.value.assets);
        const lists = await Promise.allSettled(m.value.assets.map((as) => api.listSnapshots(as.id).then((x) => ({ id: as.id, snaps: x.snapshots }))));
        if (cancelled) return;
        const map = new Map<string, string>();
        for (const l of lists) if (l.status === "fulfilled") for (const sn of l.value.snaps) map.set(sn.id, l.value.id);
        setSnapAsset(map);
      }
    });
    return () => {
      cancelled = true;
    };
  }, []);

  // Exposure comes from the chosen machine's latest check (with all
  // machines: the newest check of any machine).
  const latest = useMemo(
    () => newestFirst(assessments).find((x) => machine === "all" || snapAsset.get(x.snapshot_id) === machine),
    [assessments, machine, snapAsset],
  );
  const latestMachine = latest ? machines.find((x) => x.id === snapAsset.get(latest.snapshot_id)) : undefined;
  useEffect(() => {
    let cancelled = false;
    /* eslint-disable react-hooks/set-state-in-effect -- follows the chosen machine's latest assessment */
    setLatestId(latest?.id);
    setLatestAt(latest?.created_at);
    setGaps(null);
    /* eslint-enable react-hooks/set-state-in-effect */
    if (latest) {
      api
        .getGaps(latest.id)
        .then((g) => !cancelled && setGaps(g))
        .catch(() => !cancelled && setErrors((e) => [...e, "Gaps could not be loaded"]));
    }
    return () => {
      cancelled = true;
    };
  }, [latest]);

  const machineRuns = useMemo(
    () => (runs ?? []).filter((r) => machine === "all" || snapAsset.get(twinSnap.get(r.twin_id) ?? "") === machine),
    [runs, machine, snapAsset, twinSnap],
  );
  const cells = useMemo(() => buildCells(catalog, machineRuns, gaps), [catalog, machineRuns, gaps]);
  const loading = runs === null;

  const columns = useMemo(() => {
    const cols: { tactic: Tactic; cells: TechniqueCell[] }[] = TACTICS.map((t) => ({
      tactic: t,
      cells: cells.filter((c) => c.tactics.includes(t.shortname)).sort(byConcern),
    }));
    const unmapped = cells.filter((c) => c.tactics.length === 0).sort(byConcern);
    if (unmapped.length) cols.push({ tactic: UNMAPPED_TACTIC, cells: unmapped });
    return showEmpty ? cols : cols.filter((c) => c.cells.length > 0);
  }, [cells, showEmpty]);

  const selected = selectedId ? (cells.find((c) => c.id === selectedId) ?? null) : null;
  const tested = cells.filter((c) => c.best !== null).length;

  function go(next: { technique?: string | null; machine?: string }) {
    const q = new URLSearchParams();
    const m = next.machine ?? machine;
    if (m !== "all") q.set("machine", m);
    const t = next.technique === undefined ? selectedId : next.technique;
    if (params.get("view") === "matrix") q.set("view", "matrix");
    if (t) q.set("technique", t);
    const qs = q.toString();
    router.replace(qs ? `/attack?${qs}` : "/attack", { scroll: false });
  }
  const open = (id: string | null) => go({ technique: id });

  async function onExport() {
    if (!latestId) return;
    setExporting(true);
    try {
      await downloadReport(latestId, "navigator");
    } catch (err) {
      toast.error("Export failed", { description: err instanceof ApiError ? err.message : undefined });
    } finally {
      setExporting(false);
    }
  }

  const view = params.get("view") === "matrix" ? "matrix" : "overview";
  const missed = cells.filter((c) => c.best === "missed");
  const logged = cells.filter((c) => c.best === "logged");
  const exposed = cells.filter((c) => c.gaps.length > 0);
  const gotThrough = [...missed, ...logged].sort(byConcern);
  const machineName = machine === "all" ? null : (machines.find((x) => x.id === machine)?.name ?? "this machine");

  return (
    <Page wide>
      <PageHeader
        title="Coverage map"
        description={
          loading
            ? "Loading…"
            : `Which attacker techniques ${machineName ? `${machineName}'s twins` : "your twins"} stopped, caught or missed, mapped to MITRE ATT&CK.`
        }
        actions={
          <>
            <label className="flex items-center gap-2 text-xs text-muted">
              Machine
              <NativeSelect value={machine} onChange={(e) => go({ machine: e.target.value, technique: null })} className="h-8 w-48 text-sm">
                <option value="all">All machines</option>
                {machines.map((m) => (
                  <option key={m.id} value={m.id}>
                    {m.name}
                  </option>
                ))}
              </NativeSelect>
            </label>
            <Button onClick={onExport} disabled={!latestId} loading={exporting} leadingIcon={<Download />} title={latestId ? "Navigator layer for the latest assessment" : "Needs an assessment"}>
              Navigator layer
            </Button>
          </>
        }
      />

      <CoverageTabs />
      {errors.length > 0 && <ErrorNotice className="mb-4">{errors.join(" · ")}</ErrorNotice>}

      {loading ? (
        <div className="grid gap-4 lg:grid-cols-2" role="status" aria-label="Loading coverage">
          <Skeleton className="h-28 rounded-lg lg:col-span-2" />
          <Skeleton className="h-72 rounded-lg" />
          <Skeleton className="h-72 rounded-lg" />
        </div>
      ) : view === "overview" ? (
        <div className="space-y-4">
          <Panel aria-label="Coverage in numbers">
            <dl className="grid grid-cols-2 divide-line sm:grid-cols-4 sm:divide-x">
              {[
                { label: "Techniques the catalog can test", value: cells.length, hint: "From the pinned attack catalog" },
                {
                  label: "Tested on a twin",
                  value: tested,
                  hint: cells.length ? `${Math.round((tested / cells.length) * 100)}% of them` : "—",
                },
                { label: "Got through unseen", value: missed.length, hint: "Missed: no block, alert or record", tone: missed.length ? "text-missed" : undefined },
                { label: "Exposed by failed checks", value: exposed.length, hint: "From the latest check", tone: exposed.length ? "text-logged" : undefined },
              ].map((s) => (
                <div key={s.label} className="px-4 py-3.5 sm:px-5">
                  <dt className="text-xs text-subtle">{s.label}</dt>
                  <dd className={cn("mt-1 text-2xl font-semibold tabular-nums", s.tone ?? "text-fg")}>{s.value}</dd>
                  <dd className="mt-0.5 text-2xs text-faint">{s.hint}</dd>
                </div>
              ))}
            </dl>
          </Panel>

          <div className="grid items-start gap-4 xl:grid-cols-2">
            <EfficacyPanel
              title={machine === "all" ? "How your machines' defences held up, before any fix" : "How this machine's defences held up, before any fix"}
              executions={machineRuns.flatMap((r) => r.executions.filter((e) => e.phase !== "after"))}
            />

            <Panel aria-labelledby="through-h">
              <header className="flex items-start justify-between gap-3 border-b border-line px-4 py-3 sm:px-5">
                <div>
                  <h2 id="through-h" className="text-sm font-medium text-fg">
                    Where attacks got through
                  </h2>
                  <p className="mt-0.5 text-xs text-subtle">Missed first, then recorded without an alert. Open one for its results and fixes.</p>
                </div>
              </header>
              {gotThrough.length === 0 ? (
                <EmptyState
                  compact
                  icon={<ShieldCheck />}
                  title={tested ? "Nothing got through" : "Nothing tested yet"}
                  description={tested ? "Every tested technique was blocked or raised an alert." : "Run attacks on a twin to fill this in."}
                />
              ) : (
                <ul className="divide-y divide-line">
                  {gotThrough.slice(0, 8).map((c) => (
                    <li key={c.id}>
                      <button
                        type="button"
                        onClick={() => open(c.id)}
                        className="flex w-full items-center gap-3 px-4 py-2.5 text-left outline-none transition-colors hover:bg-hover focus-visible:bg-hover sm:px-5"
                      >
                        <span className="w-20 shrink-0 font-mono text-xs text-muted">{c.id}</span>
                        <span className="min-w-0 flex-1">
                          <span className="block truncate text-sm text-fg">{c.name}</span>
                          <span className="block truncate text-2xs text-subtle">
                            {c.tactics.map((t) => TACTICS.find((x) => x.shortname === t)?.name ?? t).join(", ") || "Unmapped"}
                            {c.gaps.length > 0 && <> · {plural(c.gaps.length, "failed check")}</>}
                          </span>
                        </span>
                        {c.best && <OutcomePill outcome={c.best} />}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
              {gotThrough.length > 8 && (
                <p className="border-t border-line px-4 py-2.5 text-xs text-subtle sm:px-5">
                  {gotThrough.length - 8} more in the{" "}
                  <Link href={machine === "all" ? "/attack?view=matrix" : `/attack?view=matrix&machine=${machine}`} className="underline underline-offset-2 hover:text-fg">
                    technique matrix
                  </Link>
                  .
                </p>
              )}
            </Panel>
          </div>

          <Panel aria-labelledby="tactics-h">
            <header className="flex items-start justify-between gap-3 border-b border-line px-4 py-3 sm:px-5">
              <div>
                <h2 id="tactics-h" className="text-sm font-medium text-fg">
                  Coverage by attack stage
                </h2>
                <p className="mt-0.5 text-xs text-subtle">How many techniques of each ATT&amp;CK tactic were tested, and how they ended.</p>
              </div>
              <Legend layer="outcome" />
            </header>
            <ul className="grid gap-x-8 gap-y-1 px-4 py-3 sm:px-5 md:grid-cols-2 2xl:grid-cols-3">
              {columns
                .filter(({ cells: list }) => list.length > 0)
                .map(({ tactic, cells: list }) => {
                  const ran = list.filter((c) => c.best !== null).length;
                  return (
                    <li key={tactic.shortname} className="py-1.5">
                      <div className="flex items-baseline justify-between gap-3 text-sm">
                        <span className="truncate text-fg">{tactic.name}</span>
                        <span className="shrink-0 text-xs tabular-nums text-subtle">
                          {ran}/{list.length} tested
                        </span>
                      </div>
                      <OutcomeBar cells={list} />
                    </li>
                  );
                })}
            </ul>
            <p className="border-t border-line px-4 py-2.5 text-xs text-subtle sm:px-5">
              See every technique in the{" "}
              <Link href={machine === "all" ? "/attack?view=matrix" : `/attack?view=matrix&machine=${machine}`} className="underline underline-offset-2 hover:text-fg">
                technique matrix
              </Link>
              , or compare with known attackers under{" "}
              <Link href={machine === "all" ? "/attack/groups" : `/attack/groups?machine=${machine}`} className="underline underline-offset-2 hover:text-fg">
                threat groups
              </Link>
              .
            </p>
          </Panel>
        </div>
      ) : (
        <>
          <div className="mb-3 flex flex-wrap items-center gap-x-6 gap-y-3">
            <Segmented<Layer>
              label="Layer"
              value={layer}
              onValueChange={setLayer}
              options={[
                { value: "outcome", label: "Best outcome" },
                { value: "exposure", label: "Exposure" },
              ]}
            />
            <Legend layer={layer} />
            <label className="ml-auto flex items-center gap-2 text-xs text-muted">
              <Checkbox checked={showEmpty} onCheckedChange={(v) => setShowEmpty(v === true)} />
              Show empty tactics
            </label>
            <label className="flex items-center gap-2 text-xs text-muted">
              <Checkbox checked={showUntested} onCheckedChange={(v) => setShowUntested(v === true)} />
              Show all untested
            </label>
          </div>

          {cells.length === 0 ? (
            <Panel>
              <EmptyState icon={<Grid3x3 />} title="No techniques to show" description="Techniques appear from the attack catalog, from runs, and from gaps in the latest assessment." />
            </Panel>
          ) : (
            <div className="relative overflow-x-auto rounded-lg border border-line bg-surface" role="region" aria-label="ATT&CK matrix" tabIndex={0}>
              <div className="flex min-w-max divide-x divide-line">
                {columns.map(({ tactic, cells: list }) => {
                  const shown = showUntested || openCols.has(tactic.shortname) ? list : visibleCells(list);
                  const hidden = list.length - shown.length;
                  const ran = list.filter((c) => c.best !== null).length;
                  return (
                    <section key={tactic.shortname} aria-label={tactic.name} className="w-[168px] shrink-0 bg-surface">
                      <header className="border-b border-line bg-surface px-2.5 py-2">
                        <h2 className="truncate text-xs font-medium text-fg">{tactic.name}</h2>
                        <p className="font-mono text-2xs text-faint">
                          {tactic.id ? `${tactic.id} · ` : ""}
                          {ran}/{list.length} tested
                        </p>
                        <OutcomeBar cells={list} />
                      </header>
                      <ul className="space-y-1.5 p-1.5">
                        {list.length === 0 ? (
                          <li className="px-1 py-2 text-2xs text-faint">—</li>
                        ) : (
                          shown.map((c) => (
                            <li key={c.id}>
                              <Cell cell={c} layer={layer} onOpen={() => open(c.id)} />
                            </li>
                          ))
                        )}
                        {(hidden > 0 || (openCols.has(tactic.shortname) && !showUntested && visibleCells(list).length < list.length)) && (
                          <li>
                            <button
                              type="button"
                              aria-expanded={hidden === 0}
                              onClick={() =>
                                setOpenCols((prev) => {
                                  const next = new Set(prev);
                                  if (next.has(tactic.shortname)) next.delete(tactic.shortname);
                                  else next.add(tactic.shortname);
                                  return next;
                                })
                              }
                              className="w-full rounded-md border border-dashed border-line-strong px-2 py-1.5 text-left text-2xs text-subtle transition-colors hover:border-fg/40 hover:text-fg"
                            >
                              {hidden > 0 ? `+ ${hidden} untested` : "Show fewer"}
                            </button>
                          </li>
                        )}
                      </ul>
                    </section>
                  );
                })}
              </div>
            </div>
          )}
        </>
      )}
      {!loading && gaps && latestAt && (
        <p className="mt-3 text-xs text-subtle">
          Exposure counts failed controls from{" "}
          {latestMachine ? <span className="text-fg">{latestMachine.name}</span> : "the machine"}&apos;s{" "}
          <Link href={`/assessments/${gaps.assessment_id}`} className="underline underline-offset-2 hover:text-fg">
            latest assessment
          </Link>{" "}
          ({formatDateTime(latestAt)}).
        </p>
      )}

      <TechniqueDrawer cell={selected} latestAssessmentId={latestId} onClose={() => open(null)} />
    </Page>
  );
}

export default function AttackPage() {
  return (
    <Suspense
      fallback={
        <Page wide>
          <Skeleton className="h-6 w-48" />
        </Page>
      }
    >
      <AttackMatrix />
    </Suspense>
  );
}
