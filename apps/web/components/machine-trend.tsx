"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { LineChart } from "lucide-react";
import { EmptyState, Panel, PanelHeader, SkeletonRows, Sparkline } from "@cyberditto/ui";
import { api, type Assessment, type EmulationRun, type SnapshotSummary, type Twin } from "@/lib/api";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { machineTwinIds, rateTrend, scoreTrend, type RatePoint } from "@/lib/trend";
import { useInfoToggle } from "@/components/info-toggle";

type Tone = "fg" | "blocked" | "detected" | "logged";

function Series({
  label,
  hint,
  values,
  unit,
  tone,
  domain,
}: {
  label: string;
  hint: string;
  values: number[];
  unit: string;
  tone: Tone;
  domain: [number, number];
}) {
  const last = values.at(-1);
  const first = values[0];
  const delta = last !== undefined && first !== undefined && values.length > 1 ? last - first : null;
  return (
    <div className="flex items-center gap-3 rounded-md border border-line px-3 py-2">
      <div className="min-w-0 flex-1">
        <p className="text-xs font-medium text-fg">{label}</p>
        <p className="text-2xs text-subtle">{hint}</p>
      </div>
      {values.length > 1 ? (
        <Sparkline values={values} width={112} height={28} tone={tone} domain={domain} label={`${label}: ${values.map((v) => `${v}${unit}`).join(", ")}, oldest first`} />
      ) : (
        <span className="text-2xs text-faint">one point so far</span>
      )}
      <span className="w-16 text-right">
        <span className="block font-mono text-sm tabular-nums text-fg">{last === undefined ? "–" : `${last}${unit}`}</span>
        {delta !== null && delta !== 0 && (
          <span className={`block text-2xs tabular-nums ${delta > 0 ? "text-blocked" : "text-missed"}`}>
            {delta > 0 ? "+" : ""}
            {delta}
            {unit}
          </span>
        )}
      </span>
    </div>
  );
}

/**
 * "Trend" on a machine's page: posture score across its scans, and how its
 * twins' defences did across attack runs (prevented, alerted, visible: the
 * same counting as a run's efficacy panel), oldest to newest.
 */
export function MachineTrend({ history, snapshots }: { history: Assessment[] | null; snapshots: SnapshotSummary[] | null }) {
  const [runs, setRuns] = useState<EmulationRun[] | null>(null);
  const [twins, setTwins] = useState<Twin[] | null>(null);
  const info = useInfoToggle(
    "How the trend is counted",
    <>
      <p>
        <span className="font-medium text-fg">Posture score</span> is the score of each scan of this machine (checks of a twin are left out).
      </p>
      <p>
        <span className="font-medium text-fg">Prevented, alerted and visible</span> come from attack runs on twins of this machine, counted as
        on a run&apos;s page: of the attacks with a clear result, the share stopped; stopped or raised an alert; and stopped, alerted or at least
        recorded in Windows&apos; logs. Each run counts its first pass, on the twin as copied. Passes after fixes were applied are shown
        separately, so the line follows the machine as it is.
      </p>
    </>,
  );

  useEffect(() => {
    let cancelled = false;
    Promise.all([api.listRuns(), api.listTwins()])
      .then(([r, t]) => {
        if (cancelled) return;
        setRuns(r.runs);
        setTwins(t.twins);
      })
      .catch(() => {
        if (cancelled) return;
        setRuns([]);
        setTwins([]);
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const scores = useMemo(() => (history ? scoreTrend(history) : null), [history]);
  const rates = useMemo(() => {
    if (!runs || !twins || !snapshots) return null;
    return rateTrend(runs, machineTwinIds(twins, snapshots));
  }, [runs, twins, snapshots]);

  const loading = scores === null || rates === null;
  const empty = !loading && scores.length === 0 && rates.asFound.length === 0;
  const lastRun: RatePoint | undefined = rates?.asFound.at(-1);
  const lastAfter: RatePoint | undefined = rates?.afterFixes.at(-1);

  return (
    <Panel aria-labelledby="trend-h">
      <PanelHeader
        id="trend-h"
        title="Trend"
        description={
          loading || empty
            ? "Posture score across scans, and how the twin's defences did across attack runs."
            : `${plural(scores.length, "scan")} and ${plural(rates.asFound.length, "attack run")}, oldest to newest.`
        }
        actions={info.button}
      />
      {info.panel}
      {loading ? (
        <SkeletonRows rows={2} />
      ) : empty ? (
        <EmptyState compact icon={<LineChart />} title="Nothing to trend yet" description="Scan this machine and run attacks on its twin; each scan and run adds a point." />
      ) : (
        <div className="grid gap-2 px-4 py-4 sm:grid-cols-2">
          <Series label="Posture score" hint="Each scan of this machine" values={scores.map((s) => s.score)} unit="" tone="fg" domain={[0, 100]} />
          <Series label="Prevented" hint="Attacks stopped" values={rates.asFound.map((r) => r.prevented)} unit="%" tone="blocked" domain={[0, 100]} />
          <Series label="Alerted" hint="Stopped or raised an alert" values={rates.asFound.map((r) => r.alerted)} unit="%" tone="detected" domain={[0, 100]} />
          <Series label="Visible" hint="Stopped, alerted or recorded" values={rates.asFound.map((r) => r.visible)} unit="%" tone="logged" domain={[0, 100]} />
          {lastRun && (
            <p className="text-2xs text-subtle sm:col-span-2">
              Latest run{" "}
              <Link href={`/emulation/runs/${lastRun.runId}`} className="underline underline-offset-2 hover:text-fg" title={formatDateTime(lastRun.at)}>
                {formatRelative(lastRun.at)}
              </Link>
              , {plural(lastRun.conclusive, "attack")} with a clear result.
              {lastAfter && (
                <>
                  {" "}
                  With its fixes applied, the twin prevented {lastAfter.prevented}%, alerted on {lastAfter.alerted}% and saw {lastAfter.visible}%.
                </>
              )}
            </p>
          )}
        </div>
      )}
    </Panel>
  );
}
