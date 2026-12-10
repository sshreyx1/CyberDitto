"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type ChangeEvent, type FormEvent } from "react";
import { Check, ClipboardCheck, FileCode, GitCompareArrows, History, KeyRound, Layers, MonitorSmartphone, Pencil, Trash2, Upload, X } from "lucide-react";
import {
  Badge,
  type BadgeTone,
  Button,
  CodeBlock,
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  EmptyState,
  ErrorNotice,
  IconButton,
  Input,
  Panel,
  PanelHeader,
  Skeleton,
  SkeletonRows,
  Sparkline,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  toast,
} from "@cyberditto/ui";
import { api, ApiError, type Asset, type Assessment, type SnapshotSignature, type SnapshotSummary } from "@/lib/api";
import { formatDateTime, formatRelative, formatScore, plural } from "@/lib/format";
import { IdText, Page, PageHeader } from "@/components/page";
import { EnrolPanel, ScanProgress, ScanThisPC, useScanStatus } from "@/components/scan-actions";
import { announceScan, useMachineScan } from "@/lib/scans";
import { useCrumb, useShell } from "@/components/shell/shell-context";
import { announceWork } from "@/lib/background";
import { DriftPanel } from "@/components/drift-panel";
import { MachineTrend } from "@/components/machine-trend";
import { ScanSchedulePanel } from "@/components/scan-schedule-panel";
import { StandingAuthorisationPanel } from "@/components/standing-authorisation-panel";

const COLLECTOR_COMMAND = "collector --consent --output snapshot.json";

const SIGNATURE_BADGE: Record<SnapshotSignature, { label: string; tone: BadgeTone; title: string }> = {
  verified: { label: "verified", tone: "blocked", title: "Signed by the key this machine's first signed snapshot pinned." },
  key_changed: {
    label: "key changed",
    tone: "danger",
    title: "Signed by a different key than before: the machine was reinstalled, or this snapshot came from somewhere else.",
  },
  unsigned: { label: "unsigned", tone: "outline", title: "Not signed (an older collector, or a run without administrator rights)." },
};

function SignatureBadge({ signature }: { signature?: SnapshotSignature }) {
  if (!signature) return null;
  const b = SIGNATURE_BADGE[signature];
  return (
    <Badge size="sm" tone={b.tone} className="ml-2" title={b.title}>
      {b.label}
    </Badge>
  );
}

export default function AssetDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [asset, setAsset] = useState<Asset | null>(null);
  const [snapshots, setSnapshots] = useState<SnapshotSummary[] | null>(null);
  const [history, setHistory] = useState<Assessment[]>([]);
  const [historyLoaded, setHistoryLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const scan = useScanStatus();
  const [enrolOpen, setEnrolOpen] = useState(false);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState<string | null>(null);
  const [dismissed, setDismissed] = useState<string | null>(null);
  const { me } = useShell();
  const canTrustKeys = me?.role === "owner" || me?.role === "admin";
  const [trustSnap, setTrustSnap] = useState<SnapshotSummary | null>(null);
  const [trusting, setTrusting] = useState(false);
  const [trustError, setTrustError] = useState<string | null>(null);

  useCrumb(id, asset?.name);

  const refresh = useCallback(async () => {
    try {
      const [a, s, h] = await Promise.all([api.getAsset(id), api.listSnapshots(id), api.listAssetAssessments(id)]);
      setAsset(a);
      setSnapshots(s.snapshots);
      setHistory(h.assessments);
      setHistoryLoaded(true);
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? "Asset not found." : "Could not load the asset.");
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    refresh();
  }, [refresh]);

  // The latest background scan of this machine; a finished one refreshes
  // the snapshots and history.
  const machineScan = useMachineScan(id, () => void refresh());
  const [openedAt] = useState(() => Date.now());
  // A successful scan stays on show only if it finished recently.
  const showScan =
    machineScan && machineScan.id !== dismissed && (machineScan.status !== "succeeded" || openedAt - new Date(machineScan.finished_at ?? 0).getTime() < 10 * 60_000);

  async function onRetryScan() {
    try {
      const s = await api.scanLocal(id);
      announceScan(s);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.detail || err.message : "The scan could not start.");
    }
  }

  async function onDelete() {
    setDeleting(true);
    setDeleteError(null);
    try {
      await api.deleteAsset(id);
      toast.success(`${asset?.name ?? "The machine"} was deleted`);
      router.push("/assets");
    } catch (err) {
      setDeleteError(err instanceof ApiError ? err.detail || err.message : "Could not delete the machine.");
      setDeleting(false);
    }
  }

  async function onTrustKey() {
    if (!trustSnap) return;
    setTrusting(true);
    setTrustError(null);
    try {
      await api.trustSnapshotKey(id, trustSnap.id);
      toast.success(`v${trustSnap.version}'s key is now trusted for ${asset?.name ?? "this machine"}`);
      setTrustSnap(null);
      await refresh();
    } catch (err) {
      setTrustError(err instanceof ApiError ? err.detail || err.message : "Could not trust the key.");
    } finally {
      setTrusting(false);
    }
  }

  async function onUpload(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = "";
    if (!file) return;
    setBusy(true);
    setError(null);
    try {
      await api.uploadSnapshot(id, file);
      await refresh();
    } catch (err) {
      setError(err instanceof ApiError ? `${err.message}${err.detail ? `: ${err.detail}` : ""}` : "Upload failed.");
    } finally {
      setBusy(false);
    }
  }

  async function onBuildTwin(snapshotId: string) {
    setBusy(true);
    setError(null);
    try {
      await api.createTwin(snapshotId);
      announceWork();
      router.push("/twins");
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not build a twin.");
      setBusy(false);
    }
  }

  async function onAssess(snapshotId: string) {
    setBusy(true);
    setError(null);
    try {
      const a = await api.runAssessment({ snapshot_id: snapshotId });
      router.push(`/assessments/${a.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not run the assessment.");
      setBusy(false);
    }
  }

  const trend = [...history]
    .reverse()
    .map((a) => a.score)
    .filter((s): s is number => s !== null);

  const uploadButton = (
    <>
      <input ref={fileInput} type="file" accept="application/json,.json" onChange={onUpload} disabled={busy} aria-label="Snapshot file" className="sr-only" tabIndex={-1} />
      <ScanThisPC compact assetId={id} status={scan} variant="primary" label="Scan now" onStarted={() => setDismissed(null)} />
      <Button variant="secondary" leadingIcon={<MonitorSmartphone />} onClick={() => setEnrolOpen((o) => !o)} aria-expanded={enrolOpen}>
        Scan from that machine
      </Button>
      <Button variant="ghost" leadingIcon={<Upload />} loading={busy} onClick={() => fileInput.current?.click()}>
        Upload snapshot
      </Button>
      <Button variant="ghost" leadingIcon={<Trash2 />} onClick={() => setDeleteOpen(true)} aria-label="Delete this machine">
        Delete
      </Button>
    </>
  );

  return (
    <Page>
      <PageHeader
        title={asset ? <MachineName asset={asset} onRenamed={setAsset} /> : error ? "Asset" : <Skeleton className="h-6 w-48" />}
        description={<IdText label="asset" id={id} full />}
        actions={uploadButton}
      />

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      {showScan && machineScan && (
        <div className="mb-4">
          <ScanProgress scan={machineScan} status={scan} assetName={asset?.name} onRetry={onRetryScan} onDismiss={() => setDismissed(machineScan.id)} />
        </div>
      )}
      {enrolOpen && (
        <div className="mb-4">
          <EnrolPanel
            assetId={id}
            assetName={asset?.name}
            onClose={() => setEnrolOpen(false)}
            onArrived={() => {
              setEnrolOpen(false);
              void refresh();
            }}
          />
        </div>
      )}

      <Dialog open={deleteOpen} onOpenChange={(o) => !deleting && setDeleteOpen(o)}>
        <DialogContent>
          <DialogHeader
            title={`Delete ${asset?.name ?? "this machine"}?`}
            description="Its snapshots, checks and attack results are deleted with it. This can't be undone. The real machine is not touched."
          />
          {deleteError && (
            <DialogBody>
              <ErrorNotice>{deleteError}</ErrorNotice>
            </DialogBody>
          )}
          <DialogFooter>
            <Button variant="ghost" onClick={() => setDeleteOpen(false)} disabled={deleting}>
              Cancel
            </Button>
            <Button variant="danger" onClick={onDelete} loading={deleting} leadingIcon={<Trash2 />}>
              Delete machine
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <Dialog open={trustSnap !== null} onOpenChange={(o) => !trusting && !o && setTrustSnap(null)}>
        <DialogContent>
          <DialogHeader
            title={`Trust the key that signed v${trustSnap?.version ?? ""}?`}
            description="Do this only if you know the machine was reinstalled or its collector key was reset. Later scans signed by this key count as verified, and scans signed by the old key are flagged instead. A snapshot made on another machine looks exactly the same, so check first. This is recorded in the audit log."
          />
          {trustError && (
            <DialogBody>
              <ErrorNotice>{trustError}</ErrorNotice>
            </DialogBody>
          )}
          <DialogFooter>
            <Button variant="ghost" onClick={() => setTrustSnap(null)} disabled={trusting}>
              Cancel
            </Button>
            <Button variant="primary" onClick={onTrustKey} loading={trusting} leadingIcon={<KeyRound />}>
              Trust this key
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <div className="grid gap-4">
        {!error && <DriftPanel assetId={id} history={historyLoaded ? history : null} snapshots={snapshots} />}
        {!error && <MachineTrend history={historyLoaded ? history : null} snapshots={snapshots} />}
        {!error && <StandingAuthorisationPanel assetId={id} me={me} />}
        {!error && <ScanSchedulePanel assetId={id} canEdit={!!me && me.role !== "viewer"} />}

        <Panel aria-labelledby="snapshots-h">
          <PanelHeader
            id="snapshots-h"
            title="Snapshots"
            description="Each upload is a new version. Assess a snapshot directly, or build a twin from it."
          />
          {snapshots === null ? (
            error ? null : <SkeletonRows rows={3} />
          ) : snapshots.length === 0 ? (
            <EmptyState
              icon={<FileCode />}
              title="No snapshots yet"
              description={
                <>
                  <p>Run the collector on the machine and upload the file it writes.</p>
                  <CodeBlock className="mt-3">{COLLECTOR_COMMAND}</CodeBlock>
                </>
              }
            />
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH className="w-20">Version</TH>
                    <TH>Uploaded</TH>
                    <TH>SHA-256</TH>
                    <TH className="text-right">
                      <span className="sr-only">Actions</span>
                    </TH>
                  </TR>
                </THead>
                <TBody>
                  {snapshots.map((s, i) => (
                    <TR key={s.id}>
                      <TD>
                        <span className="font-mono text-sm text-fg">v{s.version}</span>
                        {i === 0 && (
                          <Badge size="sm" className="ml-2">
                            latest
                          </Badge>
                        )}
                        <SignatureBadge signature={s.signature} />
                      </TD>
                      <TD className="text-muted" title={formatDateTime(s.created_at)}>
                        {formatRelative(s.created_at)}
                      </TD>
                      <TD className="font-mono text-xs text-subtle" title={s.sha256}>
                        {s.sha256.slice(0, 16)}…
                      </TD>
                      <TD className="text-right">
                        <div className="inline-flex gap-1.5">
                          {s.signature === "key_changed" && canTrustKeys && (
                            <Button
                              size="sm"
                              variant="ghost"
                              onClick={() => {
                                setTrustError(null);
                                setTrustSnap(s);
                              }}
                              leadingIcon={<KeyRound />}
                            >
                              Trust key
                            </Button>
                          )}
                          <Button size="sm" onClick={() => onAssess(s.id)} disabled={busy} leadingIcon={<ClipboardCheck />}>
                            Assess
                          </Button>
                          <Button size="sm" onClick={() => onBuildTwin(s.id)} disabled={busy} leadingIcon={<Layers />}>
                            Build twin
                          </Button>
                        </div>
                      </TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </Panel>

        <Panel aria-labelledby="history-h">
          <PanelHeader
            id="history-h"
            title="Assessment history"
            description={history.length > 0 ? plural(history.length, "assessment") : undefined}
            actions={trend.length >= 2 ? <Sparkline values={trend} domain={[0, 100]} label={`Score trend over ${trend.length} assessments`} width={140} /> : undefined}
          />
          {snapshots === null && !error ? (
            <SkeletonRows rows={2} />
          ) : history.length === 0 ? (
            <EmptyState compact icon={<History />} title="No assessments yet" description="Assess a snapshot above to get a posture score." />
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>When</TH>
                    <TH>Snapshot</TH>
                    <TH>Target</TH>
                    <TH className="text-right">Score</TH>
                    <TH className="text-right">Failed</TH>
                    <TH className="text-right">
                      <span className="sr-only">Compare</span>
                    </TH>
                  </TR>
                </THead>
                <TBody>
                  {history.map((a, i) => {
                    const previous = history[i + 1];
                    const version = snapshots?.find((s) => s.id === a.snapshot_id)?.version;
                    return (
                      <TR key={a.id}>
                        <TD>
                          <Link href={`/assessments/${a.id}`} className="text-fg hover:underline">
                            {formatDateTime(a.created_at)}
                          </Link>
                        </TD>
                        <TD className="font-mono text-xs text-muted">{version ? `v${version}` : "—"}</TD>
                        <TD>
                          <Badge size="sm" tone="outline">
                            {a.twin_id ? "twin" : "snapshot"}
                          </Badge>
                        </TD>
                        <TD className="text-right font-medium tabular-nums">{formatScore(a.score)}</TD>
                        <TD className="text-right tabular-nums text-muted">{a.counts.failed}</TD>
                        <TD className="text-right">
                          {previous && previous.engine_version === a.engine_version && (
                            <Link
                              href={`/assessments/${a.id}/diff?against=${previous.id}`}
                              className="inline-flex items-center gap-1 text-xs text-subtle hover:text-fg"
                            >
                              <GitCompareArrows className="size-3.5" aria-hidden />
                              Compare with previous
                            </Link>
                          )}
                        </TD>
                      </TR>
                    );
                  })}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </Panel>
      </div>
    </Page>
  );
}

/**
 * The machine's name, with a pencil to rename it in place. A machine "Scan
 * this PC" made takes the computer's name from its first scan; this is for
 * anything clearer ("Finance laptop").
 */
function MachineName({ asset, onRenamed }: { asset: Asset; onRenamed: (a: Asset) => void }) {
  const [editing, setEditing] = useState(false);
  const [value, setValue] = useState(asset.name);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  function start() {
    setValue(asset.name);
    setError(null);
    setEditing(true);
  }

  async function save(e?: FormEvent) {
    e?.preventDefault();
    const name = value.trim();
    if (!name || name === asset.name) {
      setEditing(false);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const a = await api.renameAsset(asset.id, name);
      onRenamed(a);
      setEditing(false);
      toast.success(`Renamed to ${a.name}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not rename the machine.");
    } finally {
      setSaving(false);
    }
  }

  if (!editing) {
    return (
      <span className="group inline-flex items-center gap-1.5">
        <span className="break-all">{asset.name}</span>
        <IconButton size="sm" aria-label="Rename this machine" title="Rename" onClick={start} className="text-subtle opacity-70 group-hover:opacity-100">
          <Pencil />
        </IconButton>
      </span>
    );
  }
  return (
    <form onSubmit={save} className="flex flex-wrap items-center gap-1.5 text-base font-normal">
      <Input
        autoFocus
        aria-label="Machine name"
        value={value}
        maxLength={200}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => e.key === "Escape" && setEditing(false)}
        className="h-9 w-[min(22rem,70vw)] text-lg font-semibold"
        aria-invalid={error ? true : undefined}
      />
      <IconButton type="submit" aria-label="Save name" title="Save" disabled={saving}>
        <Check />
      </IconButton>
      <IconButton type="button" aria-label="Cancel renaming" title="Cancel" onClick={() => setEditing(false)} disabled={saving}>
        <X />
      </IconButton>
      {error && <p role="alert" className="basis-full text-sm text-danger">{error}</p>}
    </form>
  );
}
