"use client";

import Link from "next/link";
import { useParams, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { ArrowRight, Equal, TrendingDown, TrendingUp } from "lucide-react";
import {
  EmptyState,
  ErrorNotice,
  Panel,
  PanelHeader,
  Skeleton,
  StatusPill,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  type BadgeTone,
} from "@cyberditto/ui";
import { api, ApiError, type AssessmentChange, type AssessmentDiff } from "@/lib/api";
import { formatDateTime, formatScore } from "@/lib/format";
import { FindingStatusPill, SeverityLabel } from "@/lib/status";
import { Page, PageHeader } from "@/components/page";
import { useCrumb } from "@/components/shell/shell-context";

const DIRECTION: Record<AssessmentChange["direction"], { label: string; tone: BadgeTone; icon: React.ReactNode }> = {
  regressed: { label: "Regressed", tone: "missed", icon: <TrendingDown /> },
  improved: { label: "Improved", tone: "blocked", icon: <TrendingUp /> },
  changed: { label: "Changed", tone: "logged", icon: <ArrowRight /> },
};

function Loading() {
  return (
    <Page>
      <div role="status" aria-label="Loading comparison">
        <Skeleton className="mb-6 h-6 w-64" />
        <Skeleton className="h-64 rounded-lg" />
      </div>
    </Page>
  );
}

function ScoreCard({ label, score, when, href }: { label: string; score: number | null; when: string; href: string }) {
  return (
    <Link href={href} className="block flex-1 rounded-lg border border-line bg-surface px-4 py-3 transition-colors duration-100 hover:border-line-strong">
      <p className="text-xs text-subtle">{label}</p>
      <p className="mt-1 text-2xl font-medium tabular-nums tracking-tight text-fg">{formatScore(score)}</p>
      <p className="mt-0.5 text-xs text-subtle">{formatDateTime(when)}</p>
    </Link>
  );
}

function DiffView() {
  const { id } = useParams<{ id: string }>();
  const against = useSearchParams().get("against") ?? "";
  const [diff, setDiff] = useState<AssessmentDiff | null>(null);
  const [error, setError] = useState<string | null>(null);

  useCrumb(id, diff ? formatDateTime(diff.after.created_at) : null);

  useEffect(() => {
    api
      .diffAssessments(id, against)
      .then(setDiff)
      .catch((err) => setError(err instanceof ApiError ? err.detail || err.message : "Could not load the comparison."));
  }, [id, against]);

  if (error)
    return (
      <Page>
        <ErrorNotice>{error}</ErrorNotice>
      </Page>
    );
  if (!diff) return <Loading />;

  const { before, after, changes } = diff;
  const delta = before.score !== null && after.score !== null ? after.score - before.score : null;
  return (
    <Page>
      <PageHeader
        title={`Score ${formatScore(before.score)} → ${formatScore(after.score)}`}
        description={
          delta === null
            ? "One of the assessments has no score."
            : delta === 0
              ? "No change in score."
              : `${delta > 0 ? "Up" : "Down"} ${formatScore(Math.abs(delta))} points.`
        }
      />

      <div className="mb-4 flex flex-wrap items-stretch gap-3">
        <ScoreCard label="Before" score={before.score} when={before.created_at} href={`/assessments/${before.id}`} />
        <div className="flex items-center text-faint" aria-hidden>
          <ArrowRight className="size-4" />
        </div>
        <ScoreCard label="After" score={after.score} when={after.created_at} href={`/assessments/${after.id}`} />
      </div>

      <Panel>
        <PanelHeader title="Controls that changed status" description={`${changes.length} changed`} />
        {changes.length === 0 ? (
          <EmptyState compact icon={<Equal />} title="No control changed status." />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Control</TH>
                  <TH>Severity</TH>
                  <TH>Before</TH>
                  <TH>After</TH>
                  <TH className="text-right">Direction</TH>
                </TR>
              </THead>
              <TBody>
                {changes.map((c) => {
                  const d = DIRECTION[c.direction];
                  return (
                    <TR key={c.control_id}>
                      <TD>
                        <span className="mr-2 font-mono text-xs text-subtle">{c.control_id}</span>
                        <span className="text-fg">{c.title}</span>
                      </TD>
                      <TD>
                        <SeverityLabel severity={c.severity} />
                      </TD>
                      <TD>{c.before ? <FindingStatusPill status={c.before} bare /> : <span className="text-faint">—</span>}</TD>
                      <TD>{c.after ? <FindingStatusPill status={c.after} bare /> : <span className="text-faint">—</span>}</TD>
                      <TD className="text-right">
                        <StatusPill tone={d.tone} icon={d.icon} label={d.label} />
                      </TD>
                    </TR>
                  );
                })}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </Panel>
    </Page>
  );
}

export default function AssessmentDiffPage() {
  return (
    <Suspense fallback={<Loading />}>
      <DiffView />
    </Suspense>
  );
}
