"use client";

import Link from "next/link";
import { useId, useState } from "react";
import { ArrowUpRight, ShieldAlert } from "lucide-react";
import { Badge, Button, Checkbox, cn } from "@cyberditto/ui";
import { api, ApiError, type CopilotApproval } from "@/lib/api";

const STATUS_TONE = { pending: "detected", approved: "blocked", denied: "neutral" } as const;

/**
 * A run the Copilot proposed. Nothing runs until an approver ticks the
 * authorised-use statement and approves it here; the server enforces both.
 */
export function ApprovalCard({
  approval,
  canApprove,
  onChange,
}: {
  approval: CopilotApproval;
  canApprove: boolean;
  onChange: (a: CopilotApproval) => void;
}) {
  const [acknowledged, setAcknowledged] = useState(false);
  const [busy, setBusy] = useState<"approve" | "deny" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const ackId = useId();
  const p = approval.proposal;
  const pending = approval.status === "pending";

  async function decide(approve: boolean) {
    setBusy(approve ? "approve" : "deny");
    setError(null);
    try {
      const res = approve ? await api.approveCopilotRun(approval.id) : await api.denyCopilotRun(approval.id, "");
      onChange(res.approval);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Request failed.");
    } finally {
      setBusy(null);
    }
  }

  return (
    <section
      aria-label="Proposed emulation run"
      className={cn("overflow-hidden rounded-lg border bg-surface", pending ? "border-detected/40" : "border-line")}
    >
      <header className="flex items-start gap-2.5 border-b border-line px-3 py-2.5">
        <ShieldAlert className={cn("mt-0.5 size-4 shrink-0", pending ? "text-detected" : "text-subtle")} aria-hidden />
        <div className="min-w-0 flex-1">
          <p className="text-sm font-medium text-fg">
            Proposed run: {p.scenario_name || p.scenario_id || "custom selection"}
          </p>
          <p className="mt-0.5 text-xs text-subtle">
            {p.tests.length} test{p.tests.length === 1 ? "" : "s"} on twin <span className="font-mono">{p.twin_id.slice(0, 8)}</span> ({p.twin_state})
          </p>
        </div>
        <Badge tone={STATUS_TONE[approval.status]} size="sm">
          {approval.status}
        </Badge>
      </header>

      {p.rationale && <p className="border-b border-line px-3 py-2 text-xs text-muted">{p.rationale}</p>}

      <ul className="divide-y divide-line">
        {p.tests.map((t) => (
          <li key={t.guid} className="flex items-center gap-2.5 px-3 py-1.5 text-xs">
            <span className="w-[74px] shrink-0 font-mono text-subtle">{t.technique_id}</span>
            <span className="min-w-0 flex-1 truncate text-fg">{t.name}</span>
            <Badge tone={t.risk_tier === "intrusive" ? "detected" : "outline"} size="sm">
              {t.risk_tier}
            </Badge>
          </li>
        ))}
      </ul>

      <footer className="space-y-2.5 border-t border-line bg-inset px-3 py-2.5">
        {pending && canApprove && (
          <>
            <div className="flex items-start gap-2">
              <Checkbox id={ackId} checked={acknowledged} onCheckedChange={(v) => setAcknowledged(v === true)} className="mt-0.5" />
              <label htmlFor={ackId} className="text-xs leading-5 text-muted">
                {approval.authorisation_statement}
              </label>
            </div>
            <div className="flex gap-2">
              <Button size="sm" variant="primary" onClick={() => decide(true)} disabled={!acknowledged || busy !== null} loading={busy === "approve"}>
                Approve and start
              </Button>
              <Button size="sm" variant="ghost" onClick={() => decide(false)} disabled={busy !== null} loading={busy === "deny"}>
                Deny
              </Button>
            </div>
          </>
        )}
        {pending && !canApprove && <p className="text-xs text-subtle">Waiting for an approver. Only members with the approver flag can start runs.</p>}
        {approval.status === "denied" && <p className="text-xs text-subtle">Denied. Nothing was run.</p>}
        {approval.run_id && (
          <Link href={`/emulation/runs/${approval.run_id}`} className="inline-flex items-center gap-1 text-xs font-medium text-fg hover:underline">
            Open the run
            <ArrowUpRight className="size-3.5" aria-hidden />
          </Link>
        )}
        {error && <p className="text-xs text-danger">{error}</p>}
      </footer>
    </section>
  );
}
