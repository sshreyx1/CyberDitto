"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { ArrowRight, CircleCheck, Download, Eye, ShieldCheck, ShieldQuestion, Wrench } from "lucide-react";
import { Badge, Button, Panel, PanelHeader, cn, toast } from "@cyberditto/ui";
import { api, ApiError, type Assessment, type EmulationRun, type Finding, type RemediationPlan } from "@/lib/api";
import { buildFixPlan, VERDICT_TEXT, type AttackRow, type Counter, type Verdict } from "@/lib/fix-plan";
import { OutcomePill } from "@/lib/status";
import { saveBlob, plural } from "@/lib/format";
import { DetectionHint } from "@/components/detection-hint";
import { D3fendLabel } from "@/components/d3fend-label";
import { ProofExportButtons } from "@/components/proof-export";
import { rerunHref } from "@/lib/run-links";

const VERDICT_TONE: Record<Verdict, string> = {
  fixed: "border-blocked/40",
  improved_unexplained: "border-line",
  applied_no_change: "border-logged/40",
  logging_no_trace: "border-logged/40",
  can_apply: "border-primary/40",
  manual: "border-line",
  already_on: "border-line",
  no_fix: "border-missed/30",
};

function CounterChip({ c, credited, attack }: { c: Counter; credited: boolean; attack: string }) {
  const state =
    c.after === "pass" && c.before === "fail"
      ? { text: "turned on by this run", cls: "text-blocked" }
      : c.before === "pass"
        ? { text: "already on", cls: "text-subtle" }
        : c.before === "fail"
          ? { text: c.automated ? "off: can be applied automatically" : "off: manual change", cls: "text-missed" }
          : { text: "state unknown", cls: "text-faint" };
  const Icon = c.kind === "see" ? Eye : ShieldCheck;
  return (
    <li className={cn("flex flex-wrap items-center gap-x-2 gap-y-0.5 rounded-md border border-line bg-bg px-2.5 py-1.5 text-xs", credited && "border-blocked/50")}>
      <Icon aria-hidden className={cn("size-3.5 shrink-0", c.kind === "see" ? "text-logged" : "text-blocked")} />
      <span className="font-mono text-2xs text-muted">{c.controlId}</span>
      <span className="text-fg">{c.title}</span>
      <span className={cn("text-2xs", state.cls)}>· {state.text}</span>
      <span className="text-2xs text-faint">· {c.kind === "see" ? "records it" : "aims to stop it"}</span>
      {credited && (
        <Badge tone="blocked" className="ml-auto">
          credited
        </Badge>
      )}
      <D3fendLabel controlId={c.controlId} attack={attack} className="basis-full" />
    </li>
  );
}

function Row({ r, controls }: { r: AttackRow; controls?: EmulationRun["verification"] }) {
  const prevent = r.counters.filter((c) => c.kind === "prevent");
  const see = r.counters.filter((c) => c.kind === "see");
  return (
    <li className={cn("rounded-lg border border-l-[3px] bg-bg p-3.5", VERDICT_TONE[r.verdict])}>
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-mono text-xs text-muted">{r.techniqueId}</span>
        <span className="text-sm font-medium text-fg">{r.testName}</span>
        <span className="ml-auto inline-flex items-center gap-1.5 text-xs text-subtle">
          <OutcomePill outcome={r.before} />
          {r.after && (
            <>
              <ArrowRight aria-hidden className="size-3" />
              <span className="sr-only">after the fixes:</span>
              <OutcomePill outcome={r.after} />
            </>
          )}
        </span>
      </div>
      <p className="mt-1.5 text-xs leading-5 text-muted">{VERDICT_TEXT[r.verdict]}</p>
      {r.counters.length > 0 && (
        <div className="mt-2.5 grid gap-3 md:grid-cols-2">
          {prevent.length > 0 && (
            <div>
              <p className="mb-1 text-2xs font-medium uppercase tracking-wide text-faint">Settings that aim to stop it</p>
              <ul className="space-y-1">
                {prevent.map((c) => (
                  <CounterChip key={c.controlId} c={c} credited={r.creditedTo.includes(c.controlId)} attack={r.techniqueId} />
                ))}
              </ul>
            </div>
          )}
          {see.length > 0 && (
            <div>
              <p className="mb-1 text-2xs font-medium uppercase tracking-wide text-faint">Log sources that record it</p>
              <ul className="space-y-1">
                {see.map((c) => (
                  <CounterChip key={c.controlId} c={c} credited={r.creditedTo.includes(c.controlId)} attack={r.techniqueId} />
                ))}
              </ul>
            </div>
          )}
        </div>
      )}
      {(r.verdict === "no_fix" || r.verdict === "already_on") && (
        <DetectionHint execution={{ outcome: r.before, technique_id: r.techniqueId } as never} controls={controls?.controls} />
      )}
    </li>
  );
}

/**
 * "What to fix, from this run": the bridge from attack results to the fix
 * script. Every attack that got through is listed with the settings that
 * counter it and what the re-test showed, and the script offered here holds
 * only the fixes the twin proved.
 */
export function RunFixPlan({ run }: { run: EmulationRun }) {
  const [assessment, setAssessment] = useState<Assessment | null>(null);
  const [findings, setFindings] = useState<Finding[] | null>(null);
  const [plan, setPlan] = useState<RemediationPlan | null>(null);
  const [downloading, setDownloading] = useState(false);

  useEffect(() => {
    let cancelled = false;
    (async () => {
      try {
        const twin = await api.getTwin(run.twin_id);
        const twinSnapshotId = twin.snapshot_id;
        const { assessments } = await api.listAssessments();
        const source = assessments
          .filter((a) => a.snapshot_id === twinSnapshotId && !a.twin_id)
          .sort((a, b) => b.created_at.localeCompare(a.created_at))[0];
        if (!source || cancelled) return;
        const [full, p] = await Promise.all([api.getAssessment(source.id), api.getRemediationPlan(source.id).catch(() => null)]);
        if (cancelled) return;
        setAssessment(source);
        setFindings(full.findings ?? []);
        setPlan(p);
      } catch {
        // The plan is an extra: the run page works without it.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [run.twin_id, run.id]);

  const fp = useMemo(() => (findings ? buildFixPlan(run, findings, plan) : null), [run, findings, plan]);
  const shown = !!fp && !!assessment && run.status !== "running";
  // Arriving from Home's "What to fix" link: the panel loads after the page, so scroll once it's there.
  useEffect(() => {
    if (shown && window.location.hash === "#fix-plan") document.getElementById("fix-plan")?.scrollIntoView({ block: "start" });
  }, [shown]);
  if (run.status === "running" || !fp || !assessment) return null;

  const through = fp.rows.length;
  const fixed = fp.rows.filter((r) => r.verdict === "fixed").length;
  const noFix = fp.rows.filter((r) => r.verdict === "no_fix" || r.verdict === "already_on").length;
  const proven = (plan?.automated ?? []).filter((f) => f.proof === "attack" || f.proof === "twin");
  const byAttack = (plan?.automated ?? []).filter((f) => f.proof === "attack");
  const retest = rerunHref(run, true);
  // Attacks that produced a real outcome: blocked, detected, logged or missed.
  const measured = run.executions.filter((e) => e.phase !== "after" && ["blocked", "detected", "logged", "missed"].includes(e.outcome)).length;

  async function download() {
    if (!assessment || !plan) return;
    setDownloading(true);
    try {
      saveBlob(await api.downloadRemediationScript(assessment.id, fp!.verified), plan.filename);
    } catch (err) {
      toast.error("Download failed", { description: err instanceof ApiError ? err.message : undefined });
    } finally {
      setDownloading(false);
    }
  }

  return (
    <Panel id="fix-plan" aria-labelledby="fix-plan-h" className="mb-4 scroll-mt-28">
      <PanelHeader
        id="fix-plan-h"
        title="What to fix, from this run's attacks"
        description={
          measured === 0
            ? "No attack in this run produced a result (nothing was executed, or every test errored), so there is nothing to fix from it yet."
            : through === 0
              ? "Every attack in this run was blocked before any fix."
              : `${plural(through, "attack")} got past the twin's defences${fp.blockedAlready ? `, ${fp.blockedAlready} blocked` : ""}. Each one below lists the settings that counter it and what the re-test showed.`
        }
      />
      <div className="grid gap-3 border-b border-line px-4 py-3 sm:grid-cols-3">
        <Summary icon={<CircleCheck />} tone="text-blocked" n={fixed} label={fp.verified ? "changed by the fixes" : "re-tested (none yet)"} />
        <Summary icon={<Wrench />} tone="text-primary" n={fp.toApply.length} label="fixes to apply and re-test" />
        <Summary icon={<ShieldQuestion />} tone="text-missed" n={noFix} label="need detection, not a setting" />
      </div>
      {through > 0 && (
        <ol className="space-y-2.5 px-4 py-4">
          {fp.rows.map((r) => (
            <Row key={r.testGuid} r={r} controls={run.verification ?? undefined} />
          ))}
        </ol>
      )}
      <div className="flex flex-wrap items-center gap-2 border-t border-line px-4 py-3">
        {fp.toApply.length > 0 && (
          <Button asChild variant="primary">
            <Link href={retest}>
              Re-test with {plural(fp.toApply.length, "fix", "fixes")} applied
              <ArrowRight aria-hidden />
            </Link>
          </Button>
        )}
        <Button variant={fp.toApply.length ? "secondary" : "primary"} onClick={download} loading={downloading} leadingIcon={<Download />} disabled={!plan}>
          {fp.verified ? `Fix script: ${plural(proven.length, "proven fix", "proven fixes")}` : "Fix script (not proven yet)"}
        </Button>
        <p className="min-w-0 flex-1 text-xs text-subtle">
          {fp.verified
            ? `${byAttack.length} changed an attack's result; the rest passed their check in the twin. Unproven fixes are left out.`
            : "No fix has been tried in a twin yet: re-test first, so the script holds only fixes that worked."}{" "}
          <Link href={`/assessments/${assessment.id}#remediation`} className="underline underline-offset-4 hover:text-fg">
            Full fix plan
          </Link>
        </p>
      </div>
      <ProofExportButtons run={run} assessment={assessment} plan={plan} fixPlan={fp} onlyProven={fp.verified} className="border-t border-line px-4 py-2.5" />
    </Panel>
  );
}

function Summary({ icon, tone, n, label }: { icon: React.ReactNode; tone: string; n: number; label: string }) {
  return (
    <div className="flex items-center gap-2.5">
      <span aria-hidden className={cn("[&_svg]:size-4", tone)}>
        {icon}
      </span>
      <span className="font-mono text-lg tabular-nums text-fg">{n}</span>
      <span className="text-xs text-muted">{label}</span>
    </div>
  );
}
