"use client";

import Link from "next/link";
import { useCallback, useEffect, useState, type FormEvent } from "react";
import { CalendarClock, CalendarOff, Pause, Play, Trash2, Upload } from "lucide-react";
import { Badge, type BadgeTone, Button, EmptyState, ErrorNotice, Field, Input, NativeSelect, Panel, PanelHeader, SkeletonRows, toast } from "@cyberditto/ui";
import { ApiError, continuousApi, type ScanCadence, type ScanSchedule, type ScanScheduleView, type ScheduledScanOutcome } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import { useInfoToggle } from "@/components/info-toggle";

const WEEKDAYS = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];

/** The browser's own time zone, so "09:00" means 09:00 where the person is. */
function localZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC";
  } catch {
    return "UTC";
  }
}

export function describeSchedule(s: Pick<ScanSchedule, "cadence" | "weekday" | "time" | "timezone">): string {
  const when = s.cadence === "weekly" && s.weekday !== null ? `Every ${WEEKDAYS[s.weekday]}` : "Every day";
  return `${when} at ${s.time} (${s.timezone})`;
}

const OUTCOME: Record<Exclude<ScheduledScanOutcome, "">, { label: string; tone: BadgeTone }> = {
  no_change: { label: "No setting got worse", tone: "blocked" },
  regressed: { label: "Settings got worse", tone: "missed" },
  undone_alert: { label: "Proven fix undone", tone: "danger" },
  retest_started: { label: "Re-test started", tone: "detected" },
  retest_refused: { label: "Re-test refused", tone: "danger" },
  not_comparable: { label: "Not compared", tone: "outline" },
  scan_failed: { label: "Scan failed", tone: "outline" },
};

/**
 * "Scheduled scans" on a machine's page: re-read the machine's settings on
 * a day and time, with the same read-only collector "Scan this PC" uses,
 * so a setting that changes on its own is caught without anyone
 * remembering to scan. Machines whose scans are uploads can't be scheduled
 * and say so.
 */
export function ScanSchedulePanel({ assetId, canEdit }: { assetId: string; canEdit: boolean }) {
  const [view, setView] = useState<ScanScheduleView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState(false);
  const info = useInfoToggle(
    "How scheduled scans work",
    <>
      <p>
        <span className="font-medium text-fg">What runs.</span> At the time you set, CyberDitto queues the same scan as{" "}
        <span className="text-fg">Scan this PC</span>. The collector only reads settings: it changes nothing on the machine.
      </p>
      <p>
        <span className="font-medium text-fg">Someone still approves it.</span> The collector needs administrator rights, so Windows shows its
        usual prompt on the PC. If nobody approves it, or the PC is off, that scan is recorded as failed and the next one runs on schedule.
      </p>
      <p>
        <span className="font-medium text-fg">What happens after.</span> Each scheduled scan is compared with the scan before it. If it undoes a
        fix a twin proved, you are alerted here and on Home. Under a standing authorisation (below), the fix&apos;s proving attacks are also
        re-run on the twin.
      </p>
      <p>
        <span className="font-medium text-fg">Which machines.</span> Only a machine scanned with Scan this PC (the PC CyberDitto runs on, or the
        PC running its helper). A machine whose scans were uploaded has nothing here that could scan it.
      </p>
    </>,
  );

  const load = useCallback(async () => {
    try {
      setView(await continuousApi.getScanSchedule(assetId));
      setError(null);
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? null : "Could not load the scan schedule.");
      if (err instanceof ApiError && err.status === 404) setView({ schedulable: false, reason: "Scheduled scans are not available on this server.", schedule: null, recent: [] });
    }
  }, [assetId]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    load();
  }, [load]);

  const s = view?.schedule ?? null;

  async function setEnabled(enabled: boolean) {
    if (!s) return;
    try {
      await continuousApi.putScanSchedule(assetId, { cadence: s.cadence, weekday: s.weekday, time: s.time, timezone: s.timezone, enabled });
      toast.success(enabled ? "Scheduled scans resumed" : "Scheduled scans paused");
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.detail || err.message : "Could not change the schedule.");
    }
  }

  async function remove() {
    try {
      await continuousApi.deleteScanSchedule(assetId);
      toast.success("Scan schedule removed");
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.detail || err.message : "Could not remove the schedule.");
    }
  }

  return (
    <Panel aria-labelledby="scan-schedule-h">
      <PanelHeader
        id="scan-schedule-h"
        title="Scheduled scans"
        description="Re-read this machine's settings on a schedule, so a fix that is undone is caught without anyone scanning by hand."
        actions={info.button}
      />
      {info.panel}
      {error ? (
        <ErrorNotice className="m-4">{error}</ErrorNotice>
      ) : view === null ? (
        <SkeletonRows rows={2} />
      ) : !view.schedulable && !s ? (
        <EmptyState
          compact
          icon={<CalendarOff />}
          title="Can't scan on a schedule: upload a new scan"
          description={view.reason}
          action={
            <Button asChild variant="secondary" size="sm" leadingIcon={<Upload />}>
              <Link href="#snapshots-h">Upload a new scan</Link>
            </Button>
          }
        />
      ) : editing || (!s && canEdit) ? (
        <ScheduleForm
          assetId={assetId}
          current={s}
          onSaved={async () => {
            setEditing(false);
            await load();
          }}
          onCancel={s ? () => setEditing(false) : undefined}
        />
      ) : !s ? (
        <EmptyState compact icon={<CalendarClock />} title="No schedule" description="An owner, admin or analyst can set one." />
      ) : (
        <div className="space-y-3 px-4 py-4">
          <div className="flex flex-wrap items-start gap-3">
            <CalendarClock className="mt-0.5 size-5 shrink-0 text-subtle" aria-hidden />
            <div className="min-w-0 flex-1 text-sm">
              <p className="font-medium text-fg">
                {describeSchedule(s)}
                {!s.enabled && (
                  <Badge size="sm" tone="outline" className="ml-2">
                    paused
                  </Badge>
                )}
              </p>
              <p className="mt-0.5 text-xs text-subtle">
                {s.enabled ? <>Next scan {formatRelative(s.next_run_at)} ({formatDateTime(s.next_run_at)}).</> : "No scan is queued while it is paused."}
                {s.last_run_at && (
                  <>
                    {" "}
                    Last due {formatRelative(s.last_run_at)}: {s.last_result === "queued" ? "the scan was queued" : s.last_result}.
                  </>
                )}
              </p>
            </div>
            {canEdit && (
              <div className="flex flex-wrap gap-2">
                <Button size="sm" variant="secondary" onClick={() => setEditing(true)}>
                  Change
                </Button>
                <Button size="sm" variant="ghost" leadingIcon={s.enabled ? <Pause /> : <Play />} onClick={() => setEnabled(!s.enabled)}>
                  {s.enabled ? "Pause" : "Resume"}
                </Button>
                <Button size="sm" variant="ghost" leadingIcon={<Trash2 />} onClick={remove} aria-label="Remove the schedule">
                  Remove
                </Button>
              </div>
            )}
          </div>
          {!view.schedulable && <ErrorNotice>{view.reason}</ErrorNotice>}
          {view.recent.length > 0 && (
            <div>
              <h3 className="text-xs font-medium text-muted">Recent scheduled scans</h3>
              <ul className="mt-1.5 divide-y divide-line rounded-md border border-line" aria-label="Recent scheduled scans">
                {view.recent.map((r) => {
                  const o = r.outcome ? OUTCOME[r.outcome] : null;
                  return (
                    <li key={r.scan_id} className="flex flex-wrap items-start gap-x-3 gap-y-1 px-3 py-2 text-xs">
                      <span className="w-28 shrink-0 text-subtle" title={formatDateTime(r.created_at)}>
                        {formatRelative(r.created_at)}
                      </span>
                      {o ? (
                        <Badge size="sm" tone={o.tone}>
                          {o.label}
                        </Badge>
                      ) : (
                        <Badge size="sm" tone="outline">
                          Waiting for the scan
                        </Badge>
                      )}
                      <span className="min-w-0 flex-1 text-muted">
                        {r.detail}
                        {r.run_id && (
                          <>
                            {" "}
                            <Link href={`/emulation/runs/${r.run_id}`} className="whitespace-nowrap text-fg underline underline-offset-2 hover:text-accent">
                              Open the run
                            </Link>
                          </>
                        )}
                      </span>
                    </li>
                  );
                })}
              </ul>
            </div>
          )}
        </div>
      )}
    </Panel>
  );
}

function ScheduleForm({
  assetId,
  current,
  onSaved,
  onCancel,
}: {
  assetId: string;
  current: ScanSchedule | null;
  onSaved: () => void | Promise<void>;
  onCancel?: () => void;
}) {
  const [cadence, setCadence] = useState<ScanCadence>(current?.cadence ?? "weekly");
  const [weekday, setWeekday] = useState<number>(current?.weekday ?? 1);
  const [time, setTime] = useState(current?.time ?? "09:00");
  const [zone] = useState(() => current?.timezone ?? localZone());
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  async function save(e: FormEvent) {
    e.preventDefault();
    setSaving(true);
    setError(null);
    try {
      await continuousApi.putScanSchedule(assetId, { cadence, weekday: cadence === "weekly" ? weekday : null, time, timezone: zone, enabled: current?.enabled ?? true });
      toast.success("Scan schedule saved");
      await onSaved();
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not save the schedule.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <form onSubmit={save} className="space-y-3 px-4 py-4" aria-label="Scan schedule">
      <div className="grid gap-3 sm:grid-cols-3">
        <Field label="How often">
          {({ id }) => (
            <NativeSelect id={id} value={cadence} onChange={(e) => setCadence(e.target.value as ScanCadence)}>
              <option value="daily">Every day</option>
              <option value="weekly">Every week</option>
            </NativeSelect>
          )}
        </Field>
        {cadence === "weekly" && (
          <Field label="Day">
            {({ id }) => (
              <NativeSelect id={id} value={weekday} onChange={(e) => setWeekday(Number(e.target.value))}>
                {WEEKDAYS.map((d, i) => (
                  <option key={d} value={i}>
                    {d}
                  </option>
                ))}
              </NativeSelect>
            )}
          </Field>
        )}
        <Field label="Time" hint={`Your time zone: ${zone}`}>
          {({ id, describedBy }) => <Input id={id} type="time" required value={time} onChange={(e) => setTime(e.target.value)} aria-describedby={describedBy} />}
        </Field>
      </div>
      <p className="text-xs text-subtle">
        Pick a time someone is usually at the PC: Windows asks them to approve each scan, as it does for Scan this PC.
      </p>
      {error && <ErrorNotice>{error}</ErrorNotice>}
      <div className="flex gap-2">
        <Button type="submit" variant="primary" size="sm" loading={saving} leadingIcon={<CalendarClock />}>
          {current ? "Save schedule" : "Scan on this schedule"}
        </Button>
        {onCancel && (
          <Button type="button" variant="ghost" size="sm" onClick={onCancel}>
            Cancel
          </Button>
        )}
      </div>
    </form>
  );
}
