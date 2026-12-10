"use client";

import { useEffect, useState, type ReactNode } from "react";
import { Check, FileCode, Server } from "lucide-react";
import {
  Button,
  Callout,
  cn,
  EmptyState,
  ErrorNotice,
  MetaList,
  Sheet,
  SheetContent,
  Skeleton,
} from "@cyberditto/ui";
import { api, ApiError, type Asset, type SnapshotSummary } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { announceWork } from "@/lib/background";

const STEPS = ["Asset", "Snapshot", "Review"] as const;

function Stepper({ step }: { step: number }) {
  return (
    <ol className="flex items-center gap-2 border-b border-line px-5 py-3 text-xs" aria-label="Steps">
      {STEPS.map((label, i) => {
        const done = i < step;
        const current = i === step;
        return (
          <li key={label} className="flex items-center gap-2" aria-current={current ? "step" : undefined}>
            {i > 0 && <span aria-hidden className="h-px w-6 bg-line-strong" />}
            <span
              className={cn(
                "inline-flex size-5 items-center justify-center rounded-full border font-mono text-2xs",
                done && "border-fg bg-fg text-bg",
                current && "border-fg text-fg",
                !done && !current && "border-line-strong text-faint",
              )}
            >
              {done ? <Check className="size-3" aria-hidden /> : i + 1}
            </span>
            <span className={cn(current ? "font-medium text-fg" : "text-subtle")}>{label}</span>
          </li>
        );
      })}
    </ol>
  );
}

function OptionButton({ selected, onClick, children }: { selected: boolean; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={selected}
      onClick={onClick}
      className={cn(
        "flex w-full items-center gap-3 rounded-md border px-3 py-2.5 text-left text-sm transition-colors duration-100",
        selected ? "border-fg/40 bg-active" : "border-line hover:border-line-strong hover:bg-hover",
      )}
    >
      <span className={cn("inline-flex size-3.5 shrink-0 rounded-full border", selected ? "border-[4px] border-fg" : "border-line-strong")} aria-hidden />
      <span className="min-w-0 flex-1">{children}</span>
    </button>
  );
}

/**
 * Guided "build a twin" flow: pick an asset, pick one of its snapshots,
 * review, build. Uses the same list/create calls as the asset page.
 */
export function TwinBuilder({ open, onOpenChange, onBuilt }: { open: boolean; onOpenChange: (open: boolean) => void; onBuilt: () => void }) {
  const [step, setStep] = useState(0);
  const [assets, setAssets] = useState<Asset[] | null>(null);
  const [assetId, setAssetId] = useState("");
  const [snapshots, setSnapshots] = useState<SnapshotSummary[] | null>(null);
  const [snapshotId, setSnapshotId] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [building, setBuilding] = useState(false);

  useEffect(() => {
    if (!open) return;
    let cancelled = false;
    api
      .listAssets()
      .then((r) => {
        if (!cancelled) setAssets(r.assets);
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof ApiError ? err.message : "Could not load assets.");
      });
    return () => {
      cancelled = true;
    };
  }, [open]);

  useEffect(() => {
    if (!assetId) return;
    let cancelled = false;
    api
      .listSnapshots(assetId)
      .then((r) => {
        if (cancelled) return;
        setSnapshots(r.snapshots);
        setSnapshotId(r.snapshots[0]?.id ?? "");
      })
      .catch((err) => {
        if (!cancelled) setError(err instanceof ApiError ? err.message : "Could not load snapshots.");
      });
    return () => {
      cancelled = true;
    };
  }, [assetId]);

  function reset(nextOpen: boolean) {
    if (!nextOpen) {
      setStep(0);
      setAssetId("");
      setSnapshots(null);
      setSnapshotId("");
      setError(null);
    }
    onOpenChange(nextOpen);
  }

  async function onBuild() {
    setBuilding(true);
    setError(null);
    try {
      await api.createTwin(snapshotId);
      announceWork();
      onBuilt();
      reset(false);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not build a twin.");
    } finally {
      setBuilding(false);
    }
  }

  const asset = assets?.find((a) => a.id === assetId);
  const snapshot = snapshots?.find((s) => s.id === snapshotId);

  return (
    <Sheet open={open} onOpenChange={reset}>
      <SheetContent title="Build a twin" description="An isolated lab copy of a machine, built from one of its snapshots." size="md">
        <div className="flex h-full flex-col">
          <Stepper step={step} />
          <div className="flex-1 overflow-y-auto px-5 py-4">
            {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

            {step === 0 &&
              (assets === null ? (
                <div className="space-y-2">
                  <Skeleton className="h-11" />
                  <Skeleton className="h-11" />
                </div>
              ) : assets.length === 0 ? (
                <EmptyState compact className="px-0" icon={<Server />} title="No assets" description="Add an asset and upload a snapshot first." />
              ) : (
                <div role="radiogroup" aria-label="Asset" className="space-y-1.5">
                  {assets.map((a) => (
                    <OptionButton
                      key={a.id}
                      selected={a.id === assetId}
                      onClick={() => {
                        setSnapshots(null);
                        setSnapshotId("");
                        setAssetId(a.id);
                      }}
                    >
                      <span className="block font-medium text-fg">{a.name}</span>
                      <span className="block font-mono text-2xs text-subtle">{a.id}</span>
                    </OptionButton>
                  ))}
                </div>
              ))}

            {step === 1 &&
              (snapshots === null ? (
                <div className="space-y-2">
                  <Skeleton className="h-11" />
                </div>
              ) : snapshots.length === 0 ? (
                <EmptyState compact className="px-0" icon={<FileCode />} title="No snapshots for this asset" description="Upload one from the asset's page, then come back." />
              ) : (
                <div role="radiogroup" aria-label="Snapshot" className="space-y-1.5">
                  {snapshots.map((s) => (
                    <OptionButton key={s.id} selected={s.id === snapshotId} onClick={() => setSnapshotId(s.id)}>
                      <span className="flex items-baseline justify-between gap-2">
                        <span className="font-mono text-fg">v{s.version}</span>
                        <span className="text-xs text-subtle">{formatDateTime(s.created_at)}</span>
                      </span>
                      <span className="block truncate font-mono text-2xs text-subtle">sha256 {s.sha256.slice(0, 24)}…</span>
                    </OptionButton>
                  ))}
                </div>
              ))}

            {step === 2 && asset && snapshot && (
              <div className="space-y-4">
                <MetaList
                  items={[
                    { label: "Asset", value: asset.name },
                    { label: "Snapshot", value: <span className="font-mono">v{snapshot.version}</span> },
                    { label: "Captured", value: formatDateTime(snapshot.created_at) },
                    { label: "SHA-256", value: <span className="break-all font-mono text-xs">{snapshot.sha256}</span> },
                  ]}
                />
                <Callout>
                  The lab provider images, provisions, applies the snapshot&apos;s configuration and verifies the twin. Progress
                  streams live on the Twins page.
                </Callout>
              </div>
            )}
          </div>
          <div className="flex items-center justify-between gap-2 border-t border-line px-5 py-3">
            <Button variant="ghost" onClick={() => (step === 0 ? reset(false) : setStep(step - 1))}>
              {step === 0 ? "Cancel" : "Back"}
            </Button>
            {step < 2 ? (
              <Button variant="primary" disabled={step === 0 ? !assetId : !snapshotId} onClick={() => setStep(step + 1)}>
                Continue
              </Button>
            ) : (
              <Button variant="primary" loading={building} onClick={onBuild}>
                {building ? "Building..." : "Build twin"}
              </Button>
            )}
          </div>
        </div>
      </SheetContent>
    </Sheet>
  );
}
