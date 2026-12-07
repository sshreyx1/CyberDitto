"use client";

import { useEffect, useState } from "react";
import { CircleCheck, Download, Hand, RotateCcw, Wrench } from "lucide-react";
import { Badge, Button, Callout, EmptyState, ErrorNotice, SkeletonRows } from "@cyberditto/ui";
import { api, ApiError, type RemediationPlan } from "@/lib/api";
import { saveBlob } from "@/lib/format";

export function RemediationView({ assessmentId }: { assessmentId: string }) {
  const [plan, setPlan] = useState<RemediationPlan | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api
      .getRemediationPlan(assessmentId)
      .then(setPlan)
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load the remediation plan."));
  }, [assessmentId]);

  async function onDownload() {
    if (!plan) return;
    setBusy(true);
    setError(null);
    try {
      const blob = await api.downloadRemediationScript(assessmentId);
      saveBlob(blob, plan.filename);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Download failed.");
    } finally {
      setBusy(false);
    }
  }

  if (error && !plan) return <ErrorNotice className="m-4">{error}</ErrorNotice>;
  if (!plan) return <SkeletonRows rows={4} />;
  if (plan.automated.length === 0 && plan.manual.length === 0) {
    return <EmptyState compact icon={<CircleCheck />} title="Nothing to remediate" description="Nothing failed, so there is nothing to remediate." />;
  }

  return (
    <div className="space-y-5 p-4">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <Callout icon={<RotateCcw />} className="max-w-3xl flex-1">
          The bundle is a PowerShell script for the real machine. Run it with no parameters first: that is a dry run and
          changes nothing. Running it with <code className="text-fg">-Apply</code> (as an administrator) saves every current
          value to a rollback file before changing anything, then verifies each fix; <code className="text-fg">-Rollback &lt;file&gt;</code>{" "}
          undoes it. CyberDitto never runs it for you. Try it on a twin first once a real lab is available.
        </Callout>
        <Button variant="primary" onClick={onDownload} loading={busy} disabled={plan.automated.length === 0} leadingIcon={<Download />}>
          {busy ? "Preparing..." : `Download ${plan.filename}`}
        </Button>
      </div>
      {error && <ErrorNotice>{error}</ErrorNotice>}

      <section aria-labelledby="auto-h">
        <h3 id="auto-h" className="mb-2 flex items-center gap-2 text-sm font-medium text-fg">
          <Wrench className="size-4 text-subtle" aria-hidden />
          Automated, reversible fixes
          <span className="tabular-nums text-subtle">{plan.automated.length}</span>
        </h3>
        <ul className="divide-y divide-line rounded-lg border border-line">
          {plan.automated.map((f) => (
            <li key={f.control_id} className="px-4 py-3">
              <div className="flex flex-wrap items-center gap-2">
                <span className="font-mono text-xs text-subtle">{f.control_id}</span>
                <span className="text-sm text-fg">{f.summary}</span>
                {f.reboot_required && (
                  <Badge size="sm" tone="logged">
                    reboot required
                  </Badge>
                )}
              </div>
              {f.risk && <p className="mt-1 text-xs text-subtle">Risk: {f.risk}</p>}
            </li>
          ))}
        </ul>
      </section>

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
              </li>
            ))}
          </ul>
        </section>
      )}
    </div>
  );
}
