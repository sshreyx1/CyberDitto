"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { ClipboardCheck, Gauge, Layers, Play, Plus, Square, Trash2 } from "lucide-react";
import {
  Badge,
  Button,
  cn,
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  EmptyState,
  ErrorNotice,
  Panel,
  ScoreGauge,
  Skeleton,
  toast,
} from "@cyberditto/ui";
import { api, ApiError, type Twin, type TwinState } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import { TWIN_BUILD_STATES, TwinStatePill } from "@/lib/status";
import { IdText, Page, PageHeader } from "@/components/page";
import { TwinBuilder } from "@/components/twin-builder";
import { FidelityReportSheet } from "@/components/fidelity-report";
import { TwinName } from "@/components/twin-name";

// States in which the lab provider is still stepping a twin toward
// Ready, and so is still worth an SSE subscription for (docs/MASTER_PLAN.md
// §5.7). Terminal/steady states (ready, running, stopped, failed,
// destroyed) have nothing more to stream.
const BUILD_STATES: ReadonlySet<TwinState> = new Set(TWIN_BUILD_STATES);
const PIPELINE: TwinState[] = [...TWIN_BUILD_STATES, "ready"];

function BuildPipeline({ state }: { state: TwinState }) {
  const current = PIPELINE.indexOf(state);
  return (
    <ol className="flex items-center gap-1" aria-label={`Build progress: ${state}`}>
      {PIPELINE.map((s, i) => (
        <li
          key={s}
          title={s}
          className={cn(
            "h-1 w-6 rounded-full",
            i < current ? "bg-fg/60" : i === current ? "animate-shimmer bg-accent" : "bg-active",
          )}
        />
      ))}
    </ol>
  );
}

export default function TwinsPage() {
  const [twins, setTwins] = useState<Twin[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busyId, setBusyId] = useState<string | null>(null);
  const [builderOpen, setBuilderOpen] = useState(false);
  const [confirmDestroy, setConfirmDestroy] = useState<Twin | null>(null);
  const [reportFor, setReportFor] = useState<string | null>(null);
  // Per twin: build log lines keyed by event sequence, so a reconnecting
  // stream (which replays from the start) can't duplicate lines.
  const [logs, setLogs] = useState<Record<string, Record<number, string>>>({});
  const router = useRouter();

  const refresh = useCallback(async () => {
    try {
      const { twins: list } = await api.listTwins();
      setTwins(list);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Could not load twins.");
    }
  }, []);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    refresh();
    const interval = setInterval(refresh, 2000);
    return () => clearInterval(interval);
  }, [refresh]);

  // One SSE subscription per twin still building, closed the moment the
  // set of building twin ids changes (a build finished, or a new twin
  // started one) rather than left to leak.
  const buildingIds = (twins ?? [])
    .filter((t) => BUILD_STATES.has(t.state))
    .map((t) => t.id)
    .join(",");

  useEffect(() => {
    if (!buildingIds) return;
    const sources = buildingIds.split(",").map((id) => {
      const source = new EventSource(api.twinEventsUrl(id), { withCredentials: true });
      source.onmessage = (event) => {
        const payload = JSON.parse(event.data) as { sequence: number; state: string; message: string };
        setLogs((prev) => ({
          ...prev,
          [id]: { ...(prev[id] ?? {}), [payload.sequence]: `${payload.state}: ${payload.message}` },
        }));
      };
      return source;
    });
    return () => sources.forEach((s) => s.close());
  }, [buildingIds]);

  async function onAction(id: string, action: "start" | "stop" | "destroy") {
    setBusyId(id);
    setError(null);
    try {
      if (action === "start") await api.startTwin(id);
      if (action === "stop") await api.stopTwin(id);
      if (action === "destroy") await api.destroyTwin(id);
      await refresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : `Could not ${action} the twin.`);
    } finally {
      setBusyId(null);
    }
  }

  async function onAssess(id: string) {
    setBusyId(id);
    setError(null);
    try {
      const a = await api.runAssessment({ twin_id: id });
      router.push(`/assessments/${a.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not assess the twin.");
      setBusyId(null);
    }
  }

  return (
    <Page>
      <PageHeader
        title="Twins"
        description={
          <>
            Isolated lab copies of your assets: a Windows VM configured to match a snapshot, on a network that reaches nothing.
            Build one here or from an{" "}
            <Link href="/assets" className="text-muted underline underline-offset-2 hover:text-fg">
              asset&apos;s snapshot list
            </Link>
            .
          </>
        }
        actions={
          <Button variant="primary" leadingIcon={<Plus />} onClick={() => setBuilderOpen(true)}>
            New twin
          </Button>
        }
      />

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      {twins === null ? (
        error ? null : (
          <div className="space-y-3">
            <Skeleton className="h-[104px] rounded-lg" />
            <Skeleton className="h-[104px] rounded-lg" />
          </div>
        )
      ) : twins.length === 0 ? (
        <Panel>
          <EmptyState
            icon={<Layers />}
            title="No twins yet"
            description="A twin is where attack emulation runs. Build one from an asset snapshot."
            action={
              <Button variant="primary" leadingIcon={<Plus />} onClick={() => setBuilderOpen(true)}>
                New twin
              </Button>
            }
          />
        </Panel>
      ) : (
        <ul className="space-y-3">
          {twins.map((t) => {
            const twinLogs = Object.entries(logs[t.id] ?? {})
              .sort(([a], [b]) => Number(a) - Number(b))
              .map(([, line]) => line);
            const built = t.state === "ready" || t.state === "running" || t.state === "stopped";
            const building = BUILD_STATES.has(t.state);
            return (
              <li key={t.id}>
                <Panel className={cn(t.state === "destroyed" && "bg-inset")} aria-label={t.name || `Twin ${t.id.slice(0, 8)}`}>
                  <div className="flex flex-wrap items-center gap-4 p-4">
                    <ScoreGauge
                      value={t.fidelity_score}
                      size={56}
                      label="Fidelity"
                      tone={t.fidelity_score === null ? "neutral" : undefined}
                    />
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <TwinName twin={t} onRenamed={(n) => setTwins((list) => list?.map((x) => (x.id === n.id ? n : x)) ?? list)} />
                        <TwinStatePill state={t.state} />
                        <Badge tone="outline" size="sm">
                          {t.provider}
                        </Badge>
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1">
                        <IdText label="twin" id={t.id} />
                        <IdText label="snapshot" id={t.snapshot_id} />
                        <span className="text-xs text-subtle" title={formatDateTime(t.created_at)}>
                          created {formatRelative(t.created_at)}
                        </span>
                        <span className="text-xs text-subtle">
                          fidelity{" "}
                          {t.fidelity_report
                            ? `${t.fidelity_report.matched}/${t.fidelity_report.compared} settings matched`
                            : t.fidelity_score === null
                              ? "not measured"
                              : `${t.fidelity_score}`}
                        </span>
                      </div>
                      {building && (
                        <div className="mt-2">
                          <BuildPipeline state={t.state} />
                        </div>
                      )}
                    </div>
                    <div className="flex flex-wrap gap-1.5">
                      {t.fidelity_report && (
                        <Button size="sm" variant="ghost" onClick={() => setReportFor(t.id)} leadingIcon={<Gauge />}>
                          Fidelity
                        </Button>
                      )}
                      <Button size="sm" disabled={busyId === t.id || !built} onClick={() => onAssess(t.id)} leadingIcon={<ClipboardCheck />}>
                        Assess
                      </Button>
                      <Button
                        size="sm"
                        disabled={busyId === t.id || !(t.state === "ready" || t.state === "stopped")}
                        onClick={() => onAction(t.id, "start")}
                        leadingIcon={<Play />}
                      >
                        Start
                      </Button>
                      <Button size="sm" disabled={busyId === t.id || t.state !== "running"} onClick={() => onAction(t.id, "stop")} leadingIcon={<Square />}>
                        Stop
                      </Button>
                      <Button
                        size="sm"
                        variant="danger-outline"
                        disabled={busyId === t.id || t.state === "destroyed"}
                        onClick={() => setConfirmDestroy(t)}
                        leadingIcon={<Trash2 />}
                      >
                        Destroy
                      </Button>
                    </div>
                  </div>
                  {twinLogs.length > 0 && (
                    <div className="border-t border-line bg-inset px-4 py-3">
                      <p className="mb-1.5 text-2xs font-medium uppercase tracking-[0.06em] text-faint">Build log</p>
                      <ol className="space-y-0.5 font-mono text-xs text-muted" aria-live="polite">
                        {twinLogs.map((line, i) => (
                          <li key={i} className="flex gap-3">
                            <span className="w-5 shrink-0 select-none text-right text-faint">{i + 1}</span>
                            <span className="min-w-0 break-words">{line}</span>
                          </li>
                        ))}
                      </ol>
                    </div>
                  )}
                </Panel>
              </li>
            );
          })}
        </ul>
      )}

      <TwinBuilder
        open={builderOpen}
        onOpenChange={setBuilderOpen}
        onBuilt={() => {
          toast.success("Twin build started", { description: "Progress streams below." });
          refresh();
        }}
      />

      <FidelityReportSheet twin={twins?.find((t) => t.id === reportFor) ?? null} onClose={() => setReportFor(null)} />

      <Dialog open={confirmDestroy !== null} onOpenChange={(o) => !o && setConfirmDestroy(null)}>
        <DialogContent>
          <DialogHeader title="Destroy this twin?" description="The lab copy is torn down and cannot be started again." />
          <DialogBody>
            <p className="font-mono text-sm text-muted">{confirmDestroy?.id}</p>
          </DialogBody>
          <DialogFooter>
            <Button variant="ghost" onClick={() => setConfirmDestroy(null)}>
              Cancel
            </Button>
            <Button
              variant="danger"
              onClick={() => {
                const t = confirmDestroy;
                setConfirmDestroy(null);
                if (t) onAction(t.id, "destroy");
              }}
            >
              Destroy twin
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Page>
  );
}
