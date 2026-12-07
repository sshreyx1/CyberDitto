"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { ClipboardCheck } from "lucide-react";
import {
  Badge,
  Button,
  EmptyState,
  ErrorNotice,
  Panel,
  ProgressBar,
  scoreTone,
  SkeletonRows,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@cyberditto/ui";
import { api, ApiError, type Assessment } from "@/lib/api";
import { formatDateTime, formatScore } from "@/lib/format";
import { Page, PageHeader } from "@/components/page";

export default function AssessmentsPage() {
  const router = useRouter();
  const [items, setItems] = useState<Assessment[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .listAssessments()
      .then((r) => setItems(r.assessments))
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load assessments."));
  }, []);

  return (
    <Page>
      <PageHeader
        title="Assessments"
        description="Compliance runs of the native engine against a snapshot or a twin. Run one from an asset's snapshot list or a twin."
      />

      {error && <ErrorNotice className="mb-4">{error}</ErrorNotice>}

      <Panel>
        {items === null ? (
          error ? null : <SkeletonRows rows={5} />
        ) : items.length === 0 ? (
          <EmptyState
            icon={<ClipboardCheck />}
            title="No assessments yet"
            description="Assess a snapshot from its asset page, or assess a built twin."
            action={
              <Button asChild>
                <Link href="/assets">Go to assets</Link>
              </Button>
            }
          />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>When</TH>
                  <TH>Target</TH>
                  <TH className="w-44">Score</TH>
                  <TH className="text-right">Passed</TH>
                  <TH className="text-right">Failed</TH>
                  <TH className="text-right">Unknown</TH>
                  <TH className="text-right">N/A</TH>
                  <TH className="text-right">Engine</TH>
                </TR>
              </THead>
              <TBody>
                {items.map((a) => (
                  <TR key={a.id} data-interactive="true" onClick={() => router.push(`/assessments/${a.id}`)}>
                    <TD>
                      <Link href={`/assessments/${a.id}`} className="text-fg hover:underline" onClick={(e) => e.stopPropagation()}>
                        {formatDateTime(a.created_at)}
                      </Link>
                    </TD>
                    <TD>
                      <Badge size="sm" tone="outline">
                        {a.twin_id ? "twin" : "snapshot"}
                      </Badge>
                    </TD>
                    <TD>
                      <div className="flex items-center gap-3">
                        <span className="w-9 font-medium tabular-nums text-fg">{formatScore(a.score)}</span>
                        {a.score !== null && <ProgressBar value={a.score} label={`Score ${formatScore(a.score)} of 100`} tone={scoreTone(a.score)} className="w-24" />}
                      </div>
                    </TD>
                    <TD className="text-right tabular-nums text-muted">{a.counts.passed}</TD>
                    <TD className="text-right tabular-nums text-fg">{a.counts.failed}</TD>
                    <TD className="text-right tabular-nums text-muted">{a.counts.unknown}</TD>
                    <TD className="text-right tabular-nums text-subtle">{a.counts.not_applicable}</TD>
                    <TD className="text-right font-mono text-xs text-subtle">
                      {a.engine} {a.engine_version}
                    </TD>
                  </TR>
                ))}
              </TBody>
            </Table>
          </TableContainer>
        )}
      </Panel>
    </Page>
  );
}
