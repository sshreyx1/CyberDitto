"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowRight, Check, ChevronDown, Laptop, MonitorSmartphone, RotateCcw, ShieldCheck, TerminalSquare, TriangleAlert, X } from "lucide-react";
import { Button, Callout, cn, CodeBlock, ErrorNotice, Field, IconButton, Input, toast } from "@cyberditto/ui";
import { api, ApiError, type ScanRequest, type ScanStatus } from "@/lib/api";
import { announceScan, isOpen } from "@/lib/scans";
import { LogoMark } from "@/components/shell/logo";

function message(err: unknown, fallback: string): string {
  return err instanceof ApiError ? err.detail || err.message : fallback;
}

/** Scan availability, refreshed every so often (the helper may start). */
export function useScanStatus(): ScanStatus | null {
  const [status, setStatus] = useState<ScanStatus | null>(null);
  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .scanStatus()
        .then((s) => !cancelled && setStatus(s))
        .catch(() => !cancelled && setStatus({ local_scan: false, local_scan_reason: "the server didn't say", collector_available: false }));
    void load();
    const t = window.setInterval(load, 15000);
    return () => {
      cancelled = true;
      window.clearInterval(t);
    };
  }, []);
  return status;
}

/** Starts a background scan of this PC, creating the machine if needed. */
async function startScan(assetId: string | undefined, name: string): Promise<{ scan: ScanRequest; assetId: string }> {
  const id = assetId ?? (await api.createAsset(name)).id;
  const scan = await api.scanLocal(id);
  announceScan(scan);
  return { scan, assetId: id };
}

/**
 * One click to scan the PC CyberDitto runs for. The scan runs in the
 * background (the API on Windows, or the helper on this PC when the API
 * runs in a container) after the person here approves Windows' prompt;
 * leaving the page doesn't stop it. With no assetId, a machine is created.
 */
export function ScanThisPC({
  assetId,
  defaultName = "This PC",
  status,
  onStarted,
  size = "md",
  variant = "primary",
  label = "Scan this PC",
  compact = false,
}: {
  assetId?: string;
  defaultName?: string;
  status: ScanStatus | null;
  /** Called once the scan is queued; defaults to opening the machine. */
  onStarted?: (scan: ScanRequest, assetId: string) => void;
  size?: "sm" | "md" | "lg";
  variant?: "primary" | "secondary";
  label?: string;
  /** For page headers: no notes under the button, the reason is a tooltip. */
  compact?: boolean;
}) {
  const router = useRouter();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [manual, setManual] = useState(false);

  async function scan() {
    setError(null);
    setBusy(true);
    try {
      const r = await startScan(assetId, defaultName);
      if (onStarted) onStarted(r.scan, r.assetId);
      else router.push(`/assets/${r.assetId}`);
    } catch (err) {
      // A header button has no room for a notice.
      if (compact) toast.error(message(err, "The scan could not start."));
      else setError(message(err, "The scan could not start."));
    } finally {
      setBusy(false);
    }
  }

  const unavailable = status !== null && !status.local_scan;
  const button = (
    <Button
      variant={variant}
      size={size}
      onClick={scan}
      loading={busy}
      disabled={status === null || unavailable}
      title={unavailable ? `One-click scanning is off: ${status.local_scan_reason}` : undefined}
      leadingIcon={<Laptop aria-hidden />}
    >
      {label}
    </Button>
  );
  if (compact) return button;
  return (
    <div className="space-y-2">
      {button}
      {unavailable && (
        <div className="space-y-2 text-xs text-subtle">
          <p>
            One-click scanning is off right now: {status.local_scan_reason}.
            {status.collector_available && (
              <>
                {" "}
                <button type="button" className="text-fg underline underline-offset-2" onClick={() => setManual((m) => !m)}>
                  Use one command instead
                </button>
              </>
            )}
          </p>
          {manual && (
            <EnrolPanel thisPC assetId={assetId} assetName={assetId ? undefined : defaultName} server={status.this_pc_url || undefined} onClose={() => setManual(false)} />
          )}
        </div>
      )}
      {error && <ErrorNotice>{error}</ErrorNotice>}
    </div>
  );
}

/** The current time, ticking every second while running. */
function useNow(running: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!running) return;
    const t = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(t);
  }, [running]);
  return now;
}

function clock(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

const STAGES = ["Sent to this PC", "Approve the prompt", "Reading settings", "Checked"] as const;

function stageOf(scan: ScanRequest, elapsedRunning: number): number {
  if (scan.status === "queued") return 0;
  if (scan.status === "running") return elapsedRunning < 20 ? 1 : 2;
  return 3;
}

/**
 * A scan in progress, finished or failed, in the page. While it runs it
 * says what the person at the PC needs to do; when it fails it offers the
 * one-command route instead.
 */
export function ScanProgress({
  scan,
  status,
  assetName,
  onRetry,
  onDismiss,
}: {
  scan: ScanRequest;
  status: ScanStatus | null;
  assetName?: string;
  onRetry?: () => void;
  onDismiss?: () => void;
}) {
  const open = isOpen(scan);
  const now = useNow(open);
  const elapsed = clock((now - new Date(scan.created_at).getTime()) / 1000);
  const runningFor = scan.started_at ? (now - new Date(scan.started_at).getTime()) / 1000 : 0;
  const stage = stageOf(scan, runningFor);
  const [manual, setManual] = useState(false);
  const failed = scan.status === "failed";

  const title = failed
    ? "The scan didn't finish"
    : scan.status === "succeeded"
      ? "Scan complete"
      : scan.status === "queued"
        ? "Handing the scan to this PC"
        : stage === 1
          ? "Approve the Windows prompt on this PC"
          : "Reading this PC's security settings";
  const body = failed
    ? scan.detail || "Something stopped the scan."
    : scan.status === "succeeded"
      ? scan.score != null
        ? `Stored and checked: ${Math.round(scan.score)}/100.`
        : "Stored as a new snapshot."
      : scan.status === "queued"
        ? "Waiting for the CyberDitto helper on this PC to pick it up. This takes a couple of seconds."
        : stage === 1
          ? "Windows asks “Do you want to allow this app to make changes?” (it may be behind this window). Click Yes; the scan only reads settings and changes nothing."
          : "This takes about a minute. You can leave this page: the scan carries on and you'll get a notification when it's done.";

  return (
    <section
      aria-live="polite"
      aria-label={`Scan of ${assetName ?? "this PC"}`}
      className={cn(
        "relative overflow-hidden rounded-xl border bg-surface",
        failed ? "border-missed/40" : scan.status === "succeeded" ? "border-blocked/40" : "border-accent/35",
      )}
    >
      {open && (
        <div aria-hidden className="absolute inset-x-0 top-0 h-0.5 overflow-hidden bg-active">
          <div className="cd-indeterminate h-full w-1/3 bg-accent" />
        </div>
      )}
      <div className="flex flex-col gap-6 p-6 sm:flex-row sm:items-center sm:p-8">
        <div
          className={cn(
            "flex size-24 shrink-0 items-center justify-center rounded-2xl border bg-inset sm:size-28",
            failed ? "border-missed/30" : scan.status === "succeeded" ? "border-blocked/30" : "border-line",
          )}
        >
          {failed ? (
            <TriangleAlert className="size-9 text-missed" aria-hidden />
          ) : scan.status === "succeeded" ? (
            <Check className="size-10 text-blocked" aria-hidden />
          ) : (
            <LogoMark motion="loop" className="size-16 sm:size-20" />
          )}
        </div>
        <div className="min-w-0 flex-1">
          <p className="font-mono text-2xs uppercase tracking-[0.1em] text-faint">
            {open ? `Scanning ${assetName ?? "this PC"} · ${elapsed}` : failed ? "Scan failed" : "Scan finished"}
          </p>
          <h3 className="mt-1 font-display text-xl font-semibold tracking-tight text-fg sm:text-2xl">{title}</h3>
          <p className="mt-1 max-w-2xl text-sm leading-6 text-muted">{body}</p>
          {(failed || scan.status === "succeeded") && (
            <div className="mt-3 flex flex-wrap items-center gap-2">
              {scan.status === "succeeded" && scan.assessment_id && (
                <Link href={`/assessments/${scan.assessment_id}`} className="inline-flex items-center gap-1 text-sm font-medium text-fg underline-offset-2 hover:underline">
                  See the results <ArrowRight className="size-3.5" aria-hidden />
                </Link>
              )}
              {failed && onRetry && status?.local_scan && (
                <Button size="sm" variant="primary" leadingIcon={<RotateCcw />} onClick={onRetry}>
                  Try again
                </Button>
              )}
              {failed && status?.collector_available && (
                <Button size="sm" variant="secondary" leadingIcon={<TerminalSquare />} onClick={() => setManual((m) => !m)} aria-expanded={manual}>
                  Run it with one command instead
                </Button>
              )}
            </div>
          )}
        </div>
        {!open && onDismiss && (
          <IconButton size="sm" aria-label="Dismiss" className="self-start" onClick={onDismiss}>
            <X />
          </IconButton>
        )}
      </div>
      {open && (
        <ol className="grid grid-cols-2 gap-px border-t border-line bg-line text-xs sm:grid-cols-4" aria-label="Progress">
          {STAGES.map((label, i) => (
            <li
              key={label}
              aria-current={i === stage ? "step" : undefined}
              className={cn("flex items-center gap-2 bg-surface px-4 py-2.5", i < stage ? "text-muted" : i === stage ? "text-fg" : "text-faint")}
            >
              <span
                className={cn(
                  "flex size-4 shrink-0 items-center justify-center rounded-full border text-[9px]",
                  i < stage ? "border-blocked/50 bg-blocked/15 text-blocked" : i === stage ? "border-accent bg-accent/15" : "border-line-strong",
                )}
              >
                {i < stage ? <Check className="size-2.5" aria-hidden /> : i === stage ? <span className="size-1.5 animate-pulse rounded-full bg-accent" /> : null}
              </span>
              {label}
            </li>
          ))}
        </ol>
      )}
      {manual && (
        <div className="border-t border-line p-5">
          <EnrolPanel thisPC assetId={scan.asset_id} server={status?.this_pc_url || undefined} onClose={() => setManual(false)} />
        </div>
      )}
    </section>
  );
}

/** Polls an asset until a new snapshot arrives, then calls onArrived once. */
function useSnapshotArrival(assetId: string | null, onArrived: (assetId: string) => void) {
  const done = useRef(onArrived);
  useEffect(() => {
    done.current = onArrived;
  }, [onArrived]);
  useEffect(() => {
    if (!assetId) return;
    let stopped = false;
    let before: number | null = null;
    const tick = async () => {
      try {
        const n = (await api.listSnapshots(assetId)).snapshots.length;
        if (before === null) before = n;
        else if (n > before && !stopped) {
          stopped = true;
          toast.success("Scan received and checked");
          done.current(assetId);
        }
      } catch {
        // The next poll tries again.
      }
    };
    void tick();
    const t = window.setInterval(tick, 3000);
    return () => {
      stopped = true;
      window.clearInterval(t);
    };
  }, [assetId]);
}

function defaultServer(): string {
  return api.apiBase() || (typeof window === "undefined" ? "" : window.location.origin);
}

function enrolCommand(server: string, assetId: string, token: string): string {
  return [
    `$cd='${server}'; $t='${token}'; $f="$env:TEMP\\cyberditto-collector.exe"`,
    `Invoke-WebRequest "$cd/api/v1/collector/download" -Headers @{Authorization="Bearer $t"} -OutFile $f`,
    `& $f --consent --upload $cd --asset ${assetId} --token $t`,
  ].join("\n");
}

/**
 * Adds a machine by one command, in the page: creates the machine and a
 * 24-hour token that can only upload snapshots, shows one PowerShell
 * command that downloads the collector from this server, scans and
 * uploads, and waits for the scan to arrive. With thisPC, the command is
 * for the PC the console is open on (the fallback when one-click scanning
 * is unavailable).
 */
export function EnrolPanel({
  assetId,
  assetName,
  thisPC = false,
  server: fixedServer,
  onArrived,
  onClose,
}: {
  assetId?: string;
  assetName?: string;
  thisPC?: boolean;
  server?: string;
  onArrived?: (assetId: string) => void;
  onClose?: () => void;
}) {
  const router = useRouter();
  const [name, setName] = useState(assetName ?? "");
  const [server, setServer] = useState(() => fixedServer ?? defaultServer());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState<{ assetId: string; token: string; expires: string } | null>(null);

  async function create(e?: FormEvent) {
    e?.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const id = assetId ?? (await api.createAsset(name.trim() || "This PC")).id;
      const tok = await api.createUploadToken(`enrol ${name.trim() || id.slice(0, 8)}`);
      setReady({ assetId: id, token: tok.token, expires: tok.expires_at });
    } catch (err) {
      setError(message(err, "Could not prepare the command."));
    } finally {
      setBusy(false);
    }
  }

  useSnapshotArrival(ready ? ready.assetId : null, (id) => {
    if (onArrived) onArrived(id);
    else router.push(`/assets/${id}`);
  });

  const localhost = !thisPC && /\/\/(localhost|127\.0\.0\.1|\[::1\])(:|\/|$)/.test(server);
  return (
    <div className="animate-rise rounded-lg border border-line bg-bg p-4 sm:p-5">
      <div className="mb-3 flex items-start justify-between gap-3">
        <div>
          <p className="text-sm font-medium text-fg">{thisPC ? "Scan this PC with one command" : "Add another machine"}</p>
          <p className="mt-0.5 text-sm text-subtle">
            {thisPC
              ? "It downloads the collector from your CyberDitto, reads this PC's security settings (nothing is changed) and sends them back here."
              : "Run one command on the machine you want to copy. It downloads the collector from this server, reads the machine's security settings and uploads them here."}
          </p>
        </div>
        {onClose && (
          <IconButton size="sm" aria-label="Close" onClick={onClose}>
            <X />
          </IconButton>
        )}
      </div>
      {!ready ? (
        <form onSubmit={create} className="space-y-3">
          {!assetId && !thisPC && (
            <Field label="Machine name" hint="How it will appear here, e.g. finance-laptop">
              {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} value={name} onChange={(e) => setName(e.target.value)} required maxLength={120} />}
            </Field>
          )}
          {!thisPC && (
            <Field label="This server's address, as the other machine reaches it" hint="Use this PC's network name or IP address, not localhost.">
              {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} value={server} onChange={(e) => setServer(e.target.value.replace(/\/+$/, ""))} required inputMode="url" />}
            </Field>
          )}
          {localhost && <Callout tone="caution">localhost only works on this same PC. Replace it with an address the other machine can reach.</Callout>}
          {error && <ErrorNotice>{error}</ErrorNotice>}
          <Button type="submit" variant="primary" loading={busy} disabled={!assetId && !thisPC && !name.trim()}>
            Create the command
          </Button>
        </form>
      ) : (
        <div className="space-y-3">
          <ol className="list-decimal space-y-1 pl-5 text-sm text-muted">
            <li>
              {thisPC ? "On this PC, open" : "On the other machine, open"} PowerShell as Administrator (Start, type <span className="font-mono text-xs text-fg">powershell</span>, then{" "}
              <span className="text-fg">Run as administrator</span>).
            </li>
            <li>Copy the command, paste it and press Enter. The scan only reads settings and takes about a minute.</li>
            <li>This page moves on by itself when the scan arrives.</li>
          </ol>
          <CodeBlock caption="PowerShell (Administrator)" wrap>
            {enrolCommand(server, ready.assetId, ready.token)}
          </CodeBlock>
          <Callout icon={<ShieldCheck />}>The token in this command can only upload scans, and it stops working on {new Date(ready.expires).toLocaleString()}.</Callout>
          <p role="status" className="flex items-center gap-3 rounded-md border border-line bg-surface px-3 py-2.5 text-sm text-muted">
            <LogoMark motion="loop" className="size-7" />
            Waiting for the scan to arrive
          </p>
        </div>
      )}
    </div>
  );
}

/** Both ways to add a machine, side by side, everything in the page. */
export function AddMachineChoices({ status, onStarted }: { status: ScanStatus | null; onStarted?: (scan: ScanRequest, assetId: string) => void }) {
  const [enrol, setEnrol] = useState(false);
  return (
    <div className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="flex flex-col rounded-xl border border-accent/30 bg-surface p-5">
          <div className="flex items-center gap-3">
            <span className="flex size-10 items-center justify-center rounded-lg bg-accent/15 text-accent">
              <Laptop className="size-5" aria-hidden />
            </span>
            <div>
              <p className="font-medium text-fg">This PC</p>
              <p className="text-xs text-subtle">One click · about a minute</p>
            </div>
          </div>
          <p className="mb-4 mt-3 flex-1 text-sm text-muted">
            Scan the computer you&apos;re using. Windows asks you to approve once; the scan only reads settings and carries on if you leave the page.
          </p>
          <ScanThisPC status={status} onStarted={onStarted} size="lg" />
        </div>
        <div className="flex flex-col rounded-xl border border-line bg-surface p-5">
          <div className="flex items-center gap-3">
            <span className="flex size-10 items-center justify-center rounded-lg bg-active text-muted">
              <MonitorSmartphone className="size-5" aria-hidden />
            </span>
            <div>
              <p className="font-medium text-fg">Another machine</p>
              <p className="text-xs text-subtle">One command on that machine</p>
            </div>
          </div>
          <p className="mb-4 mt-3 flex-1 text-sm text-muted">Paste one command on it. No install, nothing to copy back: the scan arrives here by itself.</p>
          <div>
            <Button
              size="lg"
              variant="secondary"
              onClick={() => setEnrol((o) => !o)}
              aria-expanded={enrol}
              disabled={status !== null && !status.collector_available}
            >
              Get the command
              <ChevronDown className={cn("transition-transform", enrol && "rotate-180")} aria-hidden />
            </Button>
          </div>
          {status !== null && !status.collector_available && (
            <p className="mt-2 text-xs text-faint">This server has no collector to hand out yet (task build:collector, or rebuild the API image).</p>
          )}
        </div>
      </div>
      {enrol && <EnrolPanel onClose={() => setEnrol(false)} />}
    </div>
  );
}
