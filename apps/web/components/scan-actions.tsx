"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Laptop, MonitorSmartphone, ShieldCheck } from "lucide-react";
import {
  Button,
  Callout,
  CodeBlock,
  Dialog,
  DialogBody,
  DialogContent,
  DialogFooter,
  DialogHeader,
  ErrorNotice,
  Field,
  Input,
  toast,
} from "@cyberditto/ui";
import { api, ApiError, type ScanResult, type ScanStatus } from "@/lib/api";
import { LogoMark } from "@/components/shell/logo";

function message(err: unknown, fallback: string): string {
  return err instanceof ApiError ? err.detail || err.message : fallback;
}

/** Scan availability, fetched once per page. null while loading. */
export function useScanStatus(): ScanStatus | null {
  const [status, setStatus] = useState<ScanStatus | null>(null);
  useEffect(() => {
    let cancelled = false;
    api
      .scanStatus()
      .then((s) => !cancelled && setStatus(s))
      .catch(() => !cancelled && setStatus({ local_scan: false, local_scan_reason: "the server didn't say", collector_available: false }));
    return () => {
      cancelled = true;
    };
  }, []);
  return status;
}

function useSeconds(running: boolean): number {
  const [secs, setSecs] = useState(0);
  useEffect(() => {
    if (!running) return;
    const started = Date.now();
    const t = window.setInterval(() => setSecs(Math.floor((Date.now() - started) / 1000)), 1000);
    return () => {
      window.clearInterval(t);
      setSecs(0);
    };
  }, [running]);
  return secs;
}

/**
 * One click to scan the machine CyberDitto runs on. The server starts the
 * collector with Windows' elevation prompt (needed to read security policy,
 * audit settings and AppLocker), stores the snapshot and assesses it.
 * With no assetId, an asset is created first.
 */
export function ScanThisPC({
  assetId,
  defaultName = "This PC",
  status,
  onScanned,
  size = "md",
  variant = "primary",
}: {
  assetId?: string;
  defaultName?: string;
  status: ScanStatus | null;
  onScanned?: (result: ScanResult, assetId: string) => void;
  size?: "sm" | "md" | "lg";
  variant?: "primary" | "secondary";
}) {
  const router = useRouter();
  const [scanning, setScanning] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const secs = useSeconds(scanning);
  const ctrl = useRef<AbortController | null>(null);

  useEffect(() => () => ctrl.current?.abort(), []);

  async function scan() {
    setError(null);
    setScanning(true);
    ctrl.current = new AbortController();
    try {
      const id = assetId ?? (await api.createAsset(defaultName)).id;
      const result = await api.scanLocal(id, ctrl.current.signal);
      toast.success(
        result.score != null ? `Scan stored and checked: ${Math.round(result.score)}/100` : "Scan stored",
      );
      if (onScanned) onScanned(result, id);
      else router.push(`/assets/${id}`);
    } catch (err) {
      if (!ctrl.current?.signal.aborted) setError(message(err, "The scan did not complete."));
    } finally {
      setScanning(false);
    }
  }

  const [guided, setGuided] = useState(false);
  // The API can't open a Windows prompt on this desktop (it runs in a
  // container or VM): the same scan runs from one command on this PC.
  const viaCommand = status !== null && !status.local_scan && status.collector_available;
  const unavailable = status !== null && !status.local_scan && !status.collector_available;
  if (viaCommand) {
    return (
      <div className="space-y-2">
        <Button variant={variant} size={size} onClick={() => setGuided(true)} leadingIcon={<Laptop aria-hidden />}>
          Scan this PC
        </Button>
        <EnrolMachine
          open={guided}
          onOpenChange={setGuided}
          thisPC
          server={status.this_pc_url || undefined}
          assetId={assetId}
          assetName={assetId ? undefined : defaultName}
          onArrived={(id) => (onScanned ? onScanned({} as ScanResult, id) : router.push(`/assets/${id}`))}
        />
      </div>
    );
  }
  return (
    <div className="space-y-2">
      <Button
        variant={variant}
        size={size}
        onClick={scan}
        loading={scanning}
        disabled={status === null || unavailable}
        leadingIcon={<Laptop aria-hidden />}
      >
        {scanning ? `Scanning… ${secs}s` : "Scan this PC"}
      </Button>
      {scanning && (
        <p className="text-xs text-subtle" role="status">
          Approve the Windows prompt on this PC (&ldquo;Do you want to allow this app to make changes?&rdquo;). The scan only reads settings and
          takes about a minute.
        </p>
      )}
      {unavailable && <p className="text-xs text-faint">Not available yet: this server has no collector to hand out ({status.local_scan_reason}).</p>}
      {error && <ErrorNotice>{error}</ErrorNotice>}
    </div>
  );
}

function enrolCommand(server: string, assetId: string, token: string): string {
  return [
    `$cd='${server}'; $t='${token}'; $f="$env:TEMP\\cyberditto-collector.exe"`,
    `Invoke-WebRequest "$cd/api/v1/collector/download" -Headers @{Authorization="Bearer $t"} -OutFile $f`,
    `& $f --consent --upload $cd --asset ${assetId} --token $t`,
  ].join("\n");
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

/**
 * Adds a machine by one command: creates the asset and a 24-hour token that
 * can only upload snapshots, then shows one PowerShell command that
 * downloads the collector from this server, scans and uploads. The dialog
 * waits for the scan to arrive. With thisPC, the command is for the PC the
 * console is open on.
 */
export function EnrolMachine({
  open,
  onOpenChange,
  assetId,
  assetName,
  thisPC = false,
  server: fixedServer,
  onArrived,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Enrol an existing asset instead of creating one. */
  assetId?: string;
  assetName?: string;
  /** The command is for this PC: no server address to fill in. */
  thisPC?: boolean;
  /** Where the collector uploads; defaults to this console's API. */
  server?: string;
  /** Called once the scan has arrived; defaults to opening the machine. */
  onArrived?: (assetId: string) => void;
}) {
  const router = useRouter();
  const [name, setName] = useState(assetName ?? "");
  const [server, setServer] = useState(() => fixedServer ?? defaultServer());
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [ready, setReady] = useState<{ assetId: string; token: string; expires: string } | null>(null);

  function change(next: boolean) {
    if (!next) {
      setReady(null);
      setError(null);
    }
    onOpenChange(next);
  }

  async function create(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setBusy(true);
    try {
      const id = assetId ?? (await api.createAsset(name.trim())).id;
      const tok = await api.createUploadToken(`enrol ${name.trim() || id.slice(0, 8)}`);
      setReady({ assetId: id, token: tok.token, expires: tok.expires_at });
    } catch (err) {
      setError(message(err, "Could not prepare the command."));
    } finally {
      setBusy(false);
    }
  }

  useSnapshotArrival(open && ready ? ready.assetId : null, (id) => {
    change(false);
    if (onArrived) onArrived(id);
    else router.push(`/assets/${id}`);
  });

  const localhost = !thisPC && /\/\/(localhost|127\.0\.0\.1|\[::1\])(:|\/|$)/.test(server);
  return (
    <Dialog open={open} onOpenChange={change}>
      <DialogContent className="max-w-2xl">
        <DialogHeader
          title={thisPC ? "Scan this PC" : "Add another machine"}
          description={
            thisPC
              ? "One command in PowerShell on this PC. It downloads the collector from your CyberDitto, reads this PC's security settings (nothing is changed) and sends them back here."
              : "Run one command on the machine you want to copy. It downloads the collector from this server, reads the machine's security settings and uploads them here."
          }
        />
        {!ready ? (
          <form onSubmit={create}>
            <DialogBody className="space-y-4">
              {!assetId && (
                <Field label="Machine name" hint="How it will appear here, e.g. finance-laptop">
                  {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} value={name} onChange={(e) => setName(e.target.value)} required maxLength={120} autoFocus />}
                </Field>
              )}
              {!thisPC && (
                <Field label="This server's address, as the other machine reaches it" hint="Use this PC's network name or IP address, not localhost.">
                  {(ids) => <Input id={ids.id} aria-describedby={ids.describedBy} value={server} onChange={(e) => setServer(e.target.value.replace(/\/+$/, ""))} required inputMode="url" />}
                </Field>
              )}
              {localhost && (
                <Callout tone="caution">localhost only works on this same PC. Replace it with an address the other machine can reach.</Callout>
              )}
              {error && <ErrorNotice>{error}</ErrorNotice>}
            </DialogBody>
            <DialogFooter>
              <Button type="button" variant="ghost" onClick={() => change(false)}>
                Cancel
              </Button>
              <Button type="submit" variant="primary" loading={busy} disabled={!assetId && !name.trim()}>
                Create the command
              </Button>
            </DialogFooter>
          </form>
        ) : (
          <>
            <DialogBody className="space-y-4">
              <ol className="list-decimal space-y-1 pl-5 text-sm text-muted">
                <li>
                  {thisPC ? "On this PC, open" : "On the other machine, open"} PowerShell as Administrator (Start, type{" "}
                  <span className="font-mono text-xs text-fg">powershell</span>, then <span className="text-fg">Run as administrator</span>).
                </li>
                <li>Copy the command, paste it and press Enter. The scan only reads settings and takes about a minute.</li>
                <li>Leave this window open: it moves on by itself when the scan arrives.</li>
              </ol>
              <CodeBlock caption="PowerShell (Administrator)" wrap>
                {enrolCommand(server, ready.assetId, ready.token)}
              </CodeBlock>
              <Callout icon={<ShieldCheck />}>
                The token in this command can only upload scans, and it stops working on {new Date(ready.expires).toLocaleString()}.
              </Callout>
              <p role="status" className="flex items-center gap-2 text-sm text-subtle">
                <LogoMark motion="loop" className="size-5" />
                Waiting for the scan to arrive
              </p>
            </DialogBody>
            <DialogFooter>
              <Button variant="ghost" onClick={() => change(false)}>
                Close
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  );
}

/** Both ways to add a machine, side by side. */
export function AddMachineChoices({ status, onScanned }: { status: ScanStatus | null; onScanned?: (r: ScanResult, assetId: string) => void }) {
  const [enrolOpen, setEnrolOpen] = useState(false);
  return (
    <div className="grid gap-3 sm:grid-cols-2">
      <div className="rounded-lg border border-line bg-surface p-4">
        <Laptop className="size-5 text-accent" aria-hidden />
        <p className="mt-2 font-medium text-fg">This PC</p>
        <p className="mb-3 mt-0.5 text-sm text-subtle">Scan the computer you&apos;re using now. Windows asks you to approve once.</p>
        <ScanThisPC status={status} onScanned={onScanned} />
      </div>
      <div className="rounded-lg border border-line bg-surface p-4">
        <MonitorSmartphone className="size-5 text-accent" aria-hidden />
        <p className="mt-2 font-medium text-fg">Another machine</p>
        <p className="mb-3 mt-0.5 text-sm text-subtle">Get one command to paste on it. No install, nothing to copy back.</p>
        <Button onClick={() => setEnrolOpen(true)} disabled={status !== null && !status.collector_available}>
          Get the command
        </Button>
        {status !== null && !status.collector_available && (
          <p className="mt-2 text-xs text-faint">This server has no collector to hand out yet (task build:collector, or rebuild the API image).</p>
        )}
      </div>
      <EnrolMachine open={enrolOpen} onOpenChange={setEnrolOpen} />
    </div>
  );
}
