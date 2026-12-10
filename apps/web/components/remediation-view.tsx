"use client";

import Link from "next/link";
import { useEffect, useState, type ReactNode } from "react";
import { CircleCheck, Crosshair, Download, FlaskConical, Hand, RotateCcw, ShieldQuestion, TriangleAlert, Wrench } from "lucide-react";
import { Badge, Button, Callout, cn, EmptyState, ErrorNotice, Segmented, SkeletonRows } from "@cyberditto/ui";
import { api, ApiError, type FixProof, type RemediationFix, type RemediationPlan } from "@/lib/api";
import { formatDateTime, saveBlob } from "@/lib/format";
import { OutcomePill } from "@/lib/status";
import { D3fendLabel } from "@/components/d3fend-label";
import { FixProofButton, RemediationExportButtons } from "@/components/proof-export";

type Scope = "proven" | "all";

const PROOF: Record<FixProof, { label: string; icon: ReactNode; className: string; help: string }> = {
  attack: {
    label: "Proven against an attack",
    icon: <Crosshair className="size-3.5" aria-hidden />,
    className: "border-blocked/40 bg-blocked/10 text-blocked",
    help: "Applied in the twin, and an attack it targets was then blocked, detected, or no longer went unseen.",
  },
  twin: {
    label: "Confirmed in the twin",
    icon: <FlaskConical className="size-3.5" aria-hidden />,
    className: "border-detected/40 bg-detected/10 text-detected",
    help: "Applied in the twin and its check passed afterwards. No attack in the run tested what it protects against.",
  },
  untested: {
    label: "Not tried in a twin",
    icon: <ShieldQuestion className="size-3.5" aria-hidden />,
    className: "border-line text-subtle",
    help: "Recommended by the check alone. Run Attack and verify with “verify the fixes” on to prove it first.",
  },
  not_effective: {
    label: "Didn't take effect",
    icon: <TriangleAlert className="size-3.5" aria-hidden />,
    className: "border-missed/40 bg-missed/10 text-missed",
    help: "Applied in the twin, but its check still failed afterwards. Investigate before running it on the real machine.",
  },
};

function ProofTag({ proof }: { proof: FixProof }) {
  const p = PROOF[proof];
  return (
    <span title={p.help} className={cn("inline-flex h-5 items-center gap-1 rounded-full border px-2 text-2xs font-medium", p.className)}>
      {p.icon}
      {p.label}
    </span>
  );
}

function FixItem({ f, muted, action }: { f: RemediationFix; muted?: boolean; action?: ReactNode }) {
  return (
    <li className={cn("px-4 py-3", muted && "opacity-70")}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-sm text-fg">{f.summary}</span>
        <ProofTag proof={f.proof} />
        {f.reboot_required && (
          <Badge size="sm" tone="logged">
            reboot required
          </Badge>
        )}
        {action && <span className="ml-auto">{action}</span>}
      </div>
      <p className="mt-0.5 font-mono text-2xs text-subtle">{f.control_id}</p>
      <D3fendLabel controlId={f.control_id} attack={f.attacks.length ? f.attacks.map((a) => a.technique_id) : undefined} className="mt-0.5" />
      {f.attacks.length > 0 && (
        <ul className="mt-2 space-y-1">
          {f.attacks.map((a) => (
            <li key={`${a.technique_id}-${a.test_name}`} className="flex flex-wrap items-center gap-2 text-xs text-muted">
              <span className="font-mono text-2xs text-subtle">{a.technique_id}</span>
              <span>{a.test_name}:</span>
              <OutcomePill outcome={a.before} bare />
              <span className="text-faint" aria-hidden>
                →
              </span>
              <span className="sr-only">then</span>
              <OutcomePill outcome={a.after} bare />
            </li>
          ))}
        </ul>
      )}
      {f.risk && <p className="mt-1 text-xs text-subtle">Risk: {f.risk}</p>}
    </li>
  );
}

/**
 * The fix script for the real machine. Every fix says what the twin showed
 * about it, and the script can carry only the fixes the twin confirmed:
 * a failed check is a reason to fix something; a fix that holds up in the
 * twin (better, one that changes how an attack ends) is the evidence.
 */
export function RemediationView({ assessmentId }: { assessmentId: string }) {
  const [scope, setScope] = useState<Scope | null>(null);
  const [plan, setPlan] = useState<RemediationPlan | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api
      .getRemediationPlan(assessmentId, scope === "proven")
      .then((p) => {
        // Default to the proven fixes once a twin has checked them.
        if (scope === null && p.verified) setScope("proven");
        else setPlan(p);
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load the remediation plan."));
  }, [assessmentId, scope]);

  async function onDownload() {
    if (!plan) return;
    setBusy(true);
    setError(null);
    try {
      const blob = await api.downloadRemediationScript(assessmentId, scope === "proven");
      saveBlob(blob, plan.filename);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Download failed.");
    } finally {
      setBusy(false);
    }
  }

  if (error && !plan) return <ErrorNotice className="m-4">{error}</ErrorNotice>;
  if (!plan) return <SkeletonRows rows={4} />;
  const skipped = plan.skipped ?? [];
  if (plan.automated.length === 0 && plan.manual.length === 0 && skipped.length === 0) {
    return <EmptyState compact icon={<CircleCheck />} title="Nothing to remediate" description="Nothing failed, so there is nothing to remediate." />;
  }
  const proven = plan.automated.filter((f) => f.proof === "attack").length;

  return (
    <div className="space-y-5 p-4">
      {plan.verified ? (
        <Callout icon={<FlaskConical />}>
          <span className="font-medium text-fg">Checked in a twin.</span> These fixes were applied to a twin of this machine in a{" "}
          <Link href={`/emulation/runs/${plan.verified.run_id}`} className="text-fg underline underline-offset-2">
            fix-verifying run
          </Link>{" "}
          on {formatDateTime(plan.verified.at)}, and the same attacks ran again. Fixes are listed by what that proved.
        </Callout>
      ) : (
        <Callout icon={<ShieldQuestion />} tone="caution">
          <span className="font-medium text-fg">Not checked in a twin yet.</span> These fixes come from the failed checks alone. Run{" "}
          <Link href="/emulation" className="text-fg underline underline-offset-2">
            Attack and verify
          </Link>{" "}
          with &ldquo;verify the fixes&rdquo; on to see which ones hold up and change how an attack ends, before touching the real machine.
        </Callout>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        {plan.verified ? (
          <Segmented<Scope>
            label="Fixes in the script"
            value={scope ?? "all"}
            onValueChange={(s) => {
              setPlan(null);
              setScope(s);
            }}
            options={[
              { value: "proven", label: "Only fixes the twin confirmed" },
              { value: "all", label: "All reviewed fixes" },
            ]}
          />
        ) : (
          <span />
        )}
        <Button variant="primary" onClick={onDownload} loading={busy} disabled={plan.automated.length === 0} leadingIcon={<Download />}>
          {busy ? "Preparing..." : `Download ${plan.filename}`}
        </Button>
      </div>
      <RemediationExportButtons assessmentId={assessmentId} plan={plan} onlyProven={scope === "proven"} />
      {error && <ErrorNotice>{error}</ErrorNotice>}

      <section aria-labelledby="auto-h">
        <h3 id="auto-h" className="mb-2 flex flex-wrap items-center gap-2 text-sm font-medium text-fg">
          <Wrench className="size-4 text-subtle" aria-hidden />
          In the script
          <span className="tabular-nums text-subtle">{plan.automated.length}</span>
          {plan.verified && <span className="text-xs font-normal text-subtle">· {proven} proven against an attack</span>}
        </h3>
        {plan.automated.length === 0 ? (
          <p className="rounded-lg border border-line px-4 py-3 text-sm text-subtle">The twin didn&apos;t confirm any automated fix. Switch to all reviewed fixes to see them.</p>
        ) : (
          <ul className="divide-y divide-line rounded-lg border border-line">
            {plan.automated.map((f) => (
              <FixItem
                key={f.control_id}
                f={f}
                action={f.proof === "attack" || f.proof === "twin" ? <FixProofButton assessmentId={assessmentId} plan={plan} controlId={f.control_id} /> : undefined}
              />
            ))}
          </ul>
        )}
      </section>

      {skipped.length > 0 && (
        <section aria-labelledby="skipped-h">
          <h3 id="skipped-h" className="mb-2 flex items-center gap-2 text-sm font-medium text-fg">
            <ShieldQuestion className="size-4 text-subtle" aria-hidden />
            Left out: not confirmed in the twin
            <span className="tabular-nums text-subtle">{skipped.length}</span>
          </h3>
          <ul className="divide-y divide-line rounded-lg border border-line">
            {skipped.map((f) => (
              <FixItem key={f.control_id} f={f} muted />
            ))}
          </ul>
        </section>
      )}

      {plan.manual.length > 0 && (
        <section aria-labelledby="manual-h">
          <h3 id="manual-h" className="mb-2 flex items-center gap-2 text-sm font-medium text-fg">
            <Hand className="size-4 text-subtle" aria-hidden />
            Needs manual work
            <span className="tabular-nums text-subtle">{plan.manual.length}</span>
          </h3>
          <ul className="divide-y divide-line rounded-lg border border-line">
            {plan.manual.map((m) => (
              <li key={m.control_id} className="px-4 py-3">
                <div className="flex items-center gap-2">
                  <span className="font-mono text-xs text-subtle">{m.control_id}</span>
                  <span className="text-sm text-fg">{m.title}</span>
                </div>
                <p className="mt-1 text-xs text-subtle">{m.remediation}</p>
                <D3fendLabel controlId={m.control_id} className="mt-1" />
              </li>
            ))}
          </ul>
        </section>
      )}

      <Callout icon={<RotateCcw />}>
        Run the script with no parameters first: that is a dry run and changes nothing. With <code className="text-fg">-Apply</code> (as an
        administrator) it saves every current value to a rollback file before changing anything, then checks each fix;{" "}
        <code className="text-fg">-Rollback &lt;file&gt;</code> undoes it. CyberDitto never runs it on the real machine for you.
      </Callout>
    </div>
  );
}
