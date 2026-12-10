"use client";

import { useParams } from "next/navigation";
import { useEffect, useState } from "react";
import { CircleCheck, CircleMinus, CircleQuestionMark, CircleX, ListChecks, Target, Wrench } from "lucide-react";
import {
  Badge,
  ErrorNotice,
  Panel,
  ScoreGauge,
  Skeleton,
  StackedBar,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@cyberditto/ui";
import { api, ApiError, type Assessment } from "@/lib/api";
import { formatDateTime } from "@/lib/format";
import { FindingsTable } from "@/components/findings-table";
import { GapsView } from "@/components/gaps-view";
import { RemediationView } from "@/components/remediation-view";
import { ReportExport } from "@/components/report-export";
import { IdText, Page, PageHeader } from "@/components/page";
import { useCrumb } from "@/components/shell/shell-context";

type View = "findings" | "gaps" | "remediation";

export default function AssessmentDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [a, setA] = useState<Assessment | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [view, setView] = useState<View>("findings");

  useCrumb(id, a ? formatDateTime(a.created_at) : null);

  useEffect(() => {
    api
      .getAssessment(id)
      .then(setA)
      .catch((err) => setError(err instanceof ApiError && err.status === 404 ? "Assessment not found." : "Could not load it."));
  }, [id]);

  // Links such as Home's "Fix script" open a tab directly (#remediation).
  useEffect(() => {
    const tab = window.location.hash.slice(1);
    // eslint-disable-next-line react-hooks/set-state-in-effect -- reads the URL hash once on mount
    if (tab === "gaps" || tab === "remediation") setView(tab);
  }, []);

  if (error) {
    return (
      <Page>
        <ErrorNotice>{error}</ErrorNotice>
      </Page>
    );
  }

  if (!a) {
    return (
      <Page>
        <div role="status" aria-label="Loading assessment">
          <Skeleton className="mb-2 h-4 w-40" />
          <Skeleton className="mb-6 h-6 w-72" />
          <Skeleton className="mb-4 h-40 rounded-lg" />
          <Skeleton className="h-80 rounded-lg" />
        </div>
      </Page>
    );
  }

  return (
    <Page>
      <PageHeader
        meta={
          <>
            <Badge tone="outline">{a.twin_id ? "twin" : "snapshot"}</Badge>
            <span className="font-mono text-xs text-subtle">
              {a.engine} {a.engine_version}
            </span>
          </>
        }
        title={`Assessment · ${formatDateTime(a.created_at)}`}
        description={
          <span className="flex flex-wrap gap-x-4">
            <IdText label="snapshot" id={a.snapshot_id} />
            {a.twin_id && <IdText label="twin" id={a.twin_id} />}
          </span>
        }
        actions={<ReportExport assessmentId={a.id} />}
      />

      <Panel className="mb-4">
        <div className="flex flex-wrap items-center gap-8 p-5">
          <ScoreGauge value={a.score} label="Posture score" caption="of 100" size={124} />
          <div className="min-w-[280px] flex-1">
            <h2 className="text-sm font-medium text-fg">Posture score</h2>
            <p className="mt-1 max-w-2xl text-xs text-subtle">
              Score = 100 × (1 − Σ weight of failed / Σ weight of passed+failed), weights high 5, medium 3, low 1. Unknown and
              not-applicable controls are excluded, not counted as passes.
            </p>
            <StackedBar
              className="mt-4 max-w-2xl"
              label="Control results"
              segments={[
                { key: "pass", label: "Passed", value: a.counts.passed, tone: "blocked", icon: <CircleCheck /> },
                { key: "fail", label: "Failed", value: a.counts.failed, tone: "missed", icon: <CircleX /> },
                { key: "unknown", label: "Unknown", value: a.counts.unknown, tone: "logged", icon: <CircleQuestionMark /> },
                { key: "na", label: "Not applicable", value: a.counts.not_applicable, tone: "neutral", icon: <CircleMinus /> },
              ]}
            />
          </div>
        </div>
      </Panel>

      <Tabs value={view} onValueChange={(v) => setView(v as View)}>
        <TabsList aria-label="Assessment views">
          <TabsTrigger value="findings">
            <ListChecks aria-hidden /> Findings
            <span className="tabular-nums text-faint">{a.findings?.length ?? 0}</span>
          </TabsTrigger>
          <TabsTrigger value="gaps">
            <Target aria-hidden /> Prioritised gaps
          </TabsTrigger>
          <TabsTrigger value="remediation">
            <Wrench aria-hidden /> Remediation
          </TabsTrigger>
        </TabsList>
        <TabsContent value="findings">
          <Panel>
            <FindingsTable findings={a.findings ?? []} />
          </Panel>
        </TabsContent>
        <TabsContent value="gaps">
          <Panel>
            <GapsView assessmentId={a.id} />
          </Panel>
        </TabsContent>
        <TabsContent value="remediation">
          <Panel>
            <RemediationView assessmentId={a.id} />
          </Panel>
        </TabsContent>
      </Tabs>
    </Page>
  );
}
