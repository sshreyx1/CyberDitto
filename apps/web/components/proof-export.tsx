"use client";

import { useState } from "react";
import { FileJson, FileSpreadsheet, FileText } from "lucide-react";
import { Button, cn, toast } from "@cyberditto/ui";
import { api, ApiError, type Assessment, type EmulationRun, type RemediationPlan } from "@/lib/api";
import type { FixPlan } from "@/lib/fix-plan";
import { buildIssues, buildProofPack, downloadText, issuesCsv, issuesMarkdown } from "@/lib/proof-pack";
import { Explain } from "@/components/explain";

type Kind = "pack" | "md" | "csv";

function failed(err: unknown) {
  const detail =
    err instanceof ApiError
      ? err.message
      : typeof crypto === "undefined" || !crypto.subtle
        ? "Hashing needs a secure page (https or localhost)."
        : undefined;
  toast.error("Export failed", { description: detail });
}

async function scriptFor(assessmentId: string, onlyProven: boolean, filename: string) {
  const blob = await api.downloadRemediationScript(assessmentId, onlyProven);
  return { filename, text: await blob.text(), onlyProven };
}

const short = (id: string) => id.slice(0, 8);

interface Sources {
  run: EmulationRun | null;
  assessment: Pick<Assessment, "id" | "snapshot_id" | "created_at"> | null;
  plan: RemediationPlan | null;
  fixPlan?: FixPlan | null;
  /** Hash the proven-only script (true) or the full one. */
  onlyProven: boolean;
  /** Loads the run and assessment on demand (the remediation view has only their IDs). */
  resolve?: () => Promise<{ run: EmulationRun | null; assessment: Assessment | null }>;
  /** Whether a proof pack is possible at all (there is, or will be, a run). */
  hasRun?: boolean;
}

function useExport(src: Sources, name: string) {
  const [busy, setBusy] = useState<Kind | null>(null);
  async function run(kind: Kind) {
    setBusy(kind);
    try {
      if (kind === "pack") {
        const got = src.resolve ? await src.resolve() : { run: src.run, assessment: src.assessment };
        if (!got.run) return;
        const assessment = got.assessment ?? src.assessment;
        const script = assessment && src.plan ? await scriptFor(assessment.id, src.onlyProven, src.plan.filename) : null;
        const pack = await buildProofPack({ run: got.run, assessment, plan: src.plan, script });
        downloadText(`${JSON.stringify(pack, null, 2)}\n`, `cyberditto-proof-${name}.json`, "application/json");
      } else {
        const issues = buildIssues({ plan: src.plan, origin: window.location.origin, assessmentId: src.assessment?.id, run: src.run, fixPlan: src.fixPlan });
        if (kind === "md") downloadText(issuesMarkdown(issues, `CyberDitto issues (${name})`), `cyberditto-issues-${name}.md`, "text/markdown");
        else downloadText(issuesCsv(issues), `cyberditto-issues-${name}.csv`, "text/csv");
      }
    } catch (err) {
      failed(err);
    } finally {
      setBusy(null);
    }
  }
  return { busy, run };
}

/** "Export" button group: a JSON proof pack and issue text for Jira or GitHub. Download only. */
export function ProofExportButtons({ className, ...src }: Sources & { className?: string }) {
  const name = src.run ? `run-${short(src.run.id)}` : src.assessment ? `assessment-${short(src.assessment.id)}` : "export";
  const canPack = src.hasRun ?? !!src.run;
  const { busy, run } = useExport(src, name);
  return (
    <div className={cn("flex flex-wrap items-center gap-1.5", className)} role="group" aria-label="Export">
      <span className="mr-0.5 text-xs text-subtle">
        Export{" "}
        <Explain label="What the exports contain" title="Proof pack and issue text">
          The proof pack is a JSON file with the run, every test&apos;s result before and after the fixes, the evidence the twin recorded, the fixes
          with their proof, D3FEND labels and rollback, and SHA-256 hashes of each evidence row, the fix script and the whole pack. The issue files
          hold one issue per proven fix and per gap, as Markdown for GitHub or CSV for Jira&apos;s importer. Everything is built in your browser
          and saved as a download: nothing is sent anywhere. The evidence can include names and output from the twin, a copy of your machine, so
          check it before you share it.
        </Explain>
      </span>
      <Button size="sm" variant="secondary" onClick={() => run("pack")} loading={busy === "pack"} disabled={!canPack} leadingIcon={<FileJson />} title={canPack ? undefined : "Needs a fix-verifying run on a twin"}>
        Proof pack
      </Button>
      <Button size="sm" variant="secondary" onClick={() => run("md")} loading={busy === "md"} leadingIcon={<FileText />}>
        Issues (Markdown)
      </Button>
      <Button size="sm" variant="secondary" onClick={() => run("csv")} loading={busy === "csv"} leadingIcon={<FileSpreadsheet />}>
        Issues (CSV)
      </Button>
    </div>
  );
}

/** Per-fix proof pack: the fix, the attacks it targets and their evidence from the proving run. */
export function FixProofButton({ assessmentId, plan, controlId }: { assessmentId: string; plan: RemediationPlan; controlId: string }) {
  const [busy, setBusy] = useState(false);
  if (!plan.verified) return null;
  async function onClick() {
    if (!plan.verified) return;
    setBusy(true);
    try {
      const [run, assessment, script] = await Promise.all([
        api.getRun(plan.verified.run_id),
        api.getAssessment(assessmentId),
        scriptFor(assessmentId, true, plan.filename),
      ]);
      const pack = await buildProofPack({ run, assessment, plan, script, controlId });
      downloadText(`${JSON.stringify(pack, null, 2)}\n`, `cyberditto-proof-${short(run.id)}-${controlId}.json`, "application/json");
    } catch (err) {
      failed(err);
    } finally {
      setBusy(false);
    }
  }
  return (
    <Button size="sm" variant="ghost" onClick={onClick} loading={busy} leadingIcon={<FileJson />} aria-label={`Proof pack for ${controlId}`}>
      Proof pack
    </Button>
  );
}

/** The remediation view's export group: the proving run is loaded only when a proof pack is asked for. */
export function RemediationExportButtons({ assessmentId, plan, onlyProven }: { assessmentId: string; plan: RemediationPlan; onlyProven: boolean }) {
  const verified = plan.verified;
  return (
    <ProofExportButtons
      run={null}
      assessment={{ id: assessmentId, snapshot_id: "", created_at: "" }}
      plan={plan}
      onlyProven={onlyProven}
      hasRun={!!verified}
      resolve={async () => {
        if (!verified) return { run: null, assessment: null };
        const [run, assessment] = await Promise.all([api.getRun(verified.run_id), api.getAssessment(assessmentId)]);
        return { run, assessment };
      }}
    />
  );
}
