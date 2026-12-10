"use client";

import { useState } from "react";
import { CircleSlash, ShieldCheck, TriangleAlert } from "lucide-react";
import { Badge, Button, Checkbox, ErrorNotice, StatusPill, Table, TableContainer, TBody, TD, TH, THead, TR } from "@cyberditto/ui";
import { ApiError, baselinesApi, type Baseline } from "@/lib/api";
import { BASELINE_STATUS, FORMAT_LABEL } from "@/lib/baseline";
import { formatDateTime, plural } from "@/lib/format";
import { ExplainedPanel } from "./explained-panel";

/** Status pill for a baseline (ready, needs approval, approved). */
export function BaselineStatusPill({ status }: { status: Baseline["status"] }) {
  const s = BASELINE_STATUS[status];
  return <StatusPill tone={s.tone} label={s.label} title={s.explain} icon={status === "pending_approval" ? <TriangleAlert /> : <ShieldCheck />} />;
}

/**
 * What a proposed baseline would change in a twin: every typed setting it
 * maps to, what was left out and why, and lint warnings. An uploaded
 * baseline gets an approval step here, for approvers only.
 */
export function BaselinePlan({ baseline, canApprove, onApproved }: { baseline: Baseline; canApprove: boolean; onApproved: (b: Baseline) => void }) {
  const [reviewed, setReviewed] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const warnings = baseline.notes.filter((n) => n.level === "warning");
  const infos = baseline.notes.filter((n) => n.level === "info");

  async function approve() {
    setBusy(true);
    setError(null);
    try {
      onApproved(await baselinesApi.approve(baseline.id, baseline.sha256));
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not approve the baseline.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <ExplainedPanel
      title={`2 · Review: ${baseline.name}`}
      description={`${FORMAT_LABEL[baseline.format]} · ${plural(baseline.items.length, "setting")} to apply${baseline.not_applied.length ? ` · ${baseline.not_applied.length} not applied` : ""}`}
      actions={<BaselineStatusPill status={baseline.status} />}
      explain={
        <>
          <p>
            Every entry of the baseline was turned into one typed change the twin&apos;s agent understands (a registry value, an audit
            subcategory, a Defender setting or rule, a service start type, a firewall profile, a password policy value). Nothing in an
            uploaded file is ever run as a script.
          </p>
          <p>
            Each change was checked with the same rules the twin&apos;s agent enforces. Anything outside them, or that would cut the lab off from
            its own twin, is listed under &quot;Not applied&quot; with the reason, and never sent to the twin.
          </p>
          <p>
            &quot;Checks&quot; names the CyberDitto checks whose reviewed fix touches the same setting: the checks that will show its effect.
            Warnings flag settings that switch a protection off or go against a reviewed fix; they are allowed, and the result will show what
            they did.
          </p>
        </>
      }
    >
      <div className="space-y-4 p-4">
        {baseline.description && <p className="text-sm text-muted">{baseline.description}</p>}

        {warnings.length > 0 && (
          <div role="note" aria-label="Warnings" className="rounded-md border border-logged/30 bg-logged/[0.07] px-3 py-2.5 text-sm">
            <p className="flex items-center gap-1.5 font-medium text-fg">
              <TriangleAlert className="size-4 text-logged" aria-hidden />
              {plural(warnings.length, "warning")}
            </p>
            <ul className="mt-1.5 space-y-1 text-xs text-muted">
              {warnings.map((n, i) => (
                <li key={i}>
                  {n.origin && <span className="font-mono text-subtle">{n.origin}: </span>}
                  {n.message}
                </li>
              ))}
            </ul>
          </div>
        )}

        <TableContainer className="max-h-96 rounded-md border border-line">
          <Table>
            <THead>
              <TR>
                <TH>Setting</TH>
                <TH>From</TH>
                <TH>Checks</TH>
              </TR>
            </THead>
            <TBody>
              {baseline.items.map((it) => (
                <TR key={`${it.origin}-${it.label}`}>
                  <TD className="max-w-[28rem] break-words text-fg">{it.label}</TD>
                  <TD className="font-mono text-xs text-subtle">{it.origin}</TD>
                  <TD>
                    {it.controls.length ? (
                      <span className="flex flex-wrap gap-1">
                        {it.controls.map((c) => (
                          <Badge key={c} tone="outline" className="font-mono">
                            {c}
                          </Badge>
                        ))}
                      </span>
                    ) : (
                      <span className="text-xs text-subtle">none</span>
                    )}
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </TableContainer>

        {baseline.not_applied.length > 0 && (
          <details className="rounded-md border border-line">
            <summary className="flex cursor-pointer items-center gap-1.5 px-3 py-2 text-sm text-fg">
              <CircleSlash className="size-4 text-subtle" aria-hidden />
              Not applied ({baseline.not_applied.length}): never sent to the twin
            </summary>
            <ul className="divide-y divide-line border-t border-line text-xs">
              {baseline.not_applied.map((s, i) => (
                <li key={i} className="px-3 py-2">
                  <span className="font-mono text-subtle">{s.origin}</span> <span className="break-words text-fg">{s.description}</span>
                  <span className="block text-muted">{s.reason}</span>
                </li>
              ))}
            </ul>
          </details>
        )}

        {infos.length > 0 && (
          <ul className="space-y-1 text-xs text-subtle">
            {infos.map((n, i) => (
              <li key={i}>
                {n.origin && <span className="font-mono">{n.origin}: </span>}
                {n.message}
              </li>
            ))}
          </ul>
        )}

        <p className="text-xs text-subtle">
          SHA-256 <span className="break-all font-mono text-muted">{baseline.sha256}</span>
          {baseline.approved_at && <> · approved {formatDateTime(baseline.approved_at)}</>}
        </p>

        {baseline.status === "pending_approval" &&
          (canApprove ? (
            <div className="rounded-md border border-line bg-inset p-3">
              <label className="flex cursor-pointer items-start gap-2.5 text-sm text-fg">
                <Checkbox checked={reviewed} onCheckedChange={(v) => setReviewed(v === true)} className="mt-0.5" aria-label="I reviewed these settings" />
                <span>
                  I reviewed the settings above and approve applying this exact file (by its SHA-256) to lab twins. It is never applied to a
                  real machine.
                </span>
              </label>
              {error && <ErrorNotice className="mt-3">{error}</ErrorNotice>}
              <Button className="mt-3" variant="primary" disabled={!reviewed} loading={busy} onClick={approve} leadingIcon={<ShieldCheck />}>
                Approve for twin testing
              </Button>
            </div>
          ) : (
            <p className="rounded-md border border-line bg-inset p-3 text-sm text-muted">
              An approver has to review and approve this uploaded baseline before it can be applied to a twin.
            </p>
          ))}
      </div>
    </ExplainedPanel>
  );
}
