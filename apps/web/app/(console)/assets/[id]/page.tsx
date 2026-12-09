"use client";

import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type ChangeEvent } from "react";
import { ClipboardCheck, FileCode, GitCompareArrows, History, Layers, Upload } from "lucide-react";
import {
  Badge,
  Button,
  CodeBlock,
  EmptyState,
  ErrorNotice,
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
} from "@cyberditto/ui";
import { api, ApiError, type Asset, type Assessment, type SnapshotSummary } from "@/lib/api";
import { formatDateTime, formatRelative, formatScore, plural } from "@/lib/format";
import { IdText, Page, PageHeader } from "@/components/page";
import { EnrolMachine, ScanThisPC, useScanStatus } from "@/components/scan-actions";
import { useCrumb } from "@/components/shell/shell-context";

const COLLECTOR_COMMAND = "collector --consent --output snapshot.json";

export default function AssetDetailPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const [asset, setAsset] = useState<Asset | null>(null);
  const [snapshots, setSnapshots] = useState<SnapshotSummary[] | null>(null);
  const [history, setHistory] = useState<Assessment[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);
  const scan = useScanStatus();
  const [enrolOpen, setEnrolOpen] = useState(false);

  useCrumb(id, asset?.name);

  const refresh = useCallback(async () => {
    try {
      const [a, s, h] = await Promise.all([api.getAsset(id), api.listSnapshots(id), api.listAssetAssessments(id)]);
      setAsset(a);
      setSnapshots(s.snapshots);
      setHistory(h.assessments);
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? "Asset not found." : "Could not load the asset.");
    }
  }, [id]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    refresh();
  }, [refresh]);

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
      {(scan?.local_scan || scan?.collector_available) && <ScanThisPC assetId={id} status={scan} variant="primary" onScanned={() => refresh()} />}
      <Button variant="secondary" onClick={() => setEnrolOpen(true)}>
        Scan from that machine
      </Button>
      <Button variant={scan?.local_scan || scan?.collector_available ? "ghost" : "primary"} leadingIcon={<Upload />} loading={busy} onClick={() => fileInput.current?.click()}>
        Upload snapshot
      </Button>
      <EnrolMachine open={enrolOpen} onOpenChange={setEnrolOpen} assetId={id} assetName={asset?.name} onArrived={() => refresh()} />
    </>
  );

  return (
    <Page>
      <PageHeader
        title={asset ? asset.name : error ? "Asset" : <Skeleton className="h-6 w-48" />}
        description={<IdText label="asset" id={id} full />}
        actions={uploadButton}
      />

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      <div className="grid gap-4">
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
                      </TD>
                      <TD className="text-muted" title={formatDateTime(s.created_at)}>
                        {formatRelative(s.created_at)}
                      </TD>
                      <TD className="font-mono text-xs text-subtle" title={s.sha256}>
                        {s.sha256.slice(0, 16)}…
                      </TD>
                      <TD className="text-right">
                        <div className="inline-flex gap-1.5">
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
