"use client";

import Link from "next/link";
import { useState } from "react";
import { api, ApiError, type CopilotApproval } from "@/lib/api";

// A run the Copilot proposed. Nothing runs until an approver approves it
// here and confirms the authorised-use statement; the server enforces both.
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
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const p = approval.proposal;

  async function decide(approve: boolean) {
    setBusy(true);
    setError(null);
    try {
      const res = approve ? await api.approveCopilotRun(approval.id) : await api.denyCopilotRun(approval.id, "");
      onChange(res.approval);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Request failed.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-2 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-sm">
      <div className="flex items-center justify-between">
        <span className="font-medium">
          Proposed run: {p.scenario_name || p.scenario_id || "custom selection"} ({p.tests.length} test
          {p.tests.length === 1 ? "" : "s"})
        </span>
        <span className="text-xs uppercase tracking-wide text-zinc-400">{approval.status}</span>
      </div>
      <p className="text-xs text-zinc-400">
        Target twin <span className="font-mono">{p.twin_id.slice(0, 8)}</span> ({p.twin_state}). {p.rationale}
      </p>
      <ul className="space-y-0.5 text-xs">
        {p.tests.map((t) => (
          <li key={t.guid}>
            <span className="font-mono text-zinc-300">{t.technique_id}</span> {t.name}{" "}
            <span className={t.risk_tier === "intrusive" ? "text-amber-300" : "text-zinc-500"}>[{t.risk_tier}]</span>
          </li>
        ))}
      </ul>
      {approval.status === "pending" && canApprove && (
        <>
          <label className="flex items-start gap-2 text-xs text-zinc-300">
            <input
              type="checkbox"
              checked={acknowledged}
              onChange={(e) => setAcknowledged(e.target.checked)}
              className="mt-0.5"
            />
            <span>{approval.authorisation_statement}</span>
          </label>
          <div className="flex gap-2">
            <button
              onClick={() => decide(true)}
              disabled={busy || !acknowledged}
              className="rounded-md bg-amber-600 px-3 py-1 text-xs font-medium text-white hover:bg-amber-500 disabled:opacity-50"
            >
              Approve and start
            </button>
            <button
              onClick={() => decide(false)}
              disabled={busy}
              className="rounded-md border border-white/10 px-3 py-1 text-xs hover:bg-white/5 disabled:opacity-50"
            >
              Deny
            </button>
          </div>
        </>
      )}
      {approval.status === "pending" && !canApprove && (
        <p className="text-xs text-zinc-500">Waiting for an approver. Only members with the approver flag can start runs.</p>
      )}
      {approval.run_id && (
        <Link href={`/emulation/runs/${approval.run_id}`} className="text-xs text-sky-300 hover:underline">
          View the run
        </Link>
      )}
      {approval.status === "denied" && <p className="text-xs text-zinc-500">Denied. Nothing was run.</p>}
      {error && <p className="text-xs text-rose-400">{error}</p>}
    </div>
  );
}
