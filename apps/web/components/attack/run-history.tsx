"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMemo, useState } from "react";
import { History } from "lucide-react";
import { Badge, EmptyState, Panel, PanelHeader, Segmented, Table, TableContainer, TBody, TD, TH, THead, TR } from "@cyberditto/ui";
import type { AttackCatalog, EmulationRun, Twin } from "@/lib/api";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { RunStatusPill } from "@/lib/status";
import { OutcomeSummary } from "@/components/outcome-summary";

type Kind = "attacks" | "chain" | "baseline" | "picked";
const KIND_LABEL: Record<Kind, string> = { attacks: "Attacks", chain: "Attack chain", baseline: "Baseline test", picked: "Picked tests" };

/** What kind of run it was, from how it was started. */
export function runKind(run: EmulationRun, catalog: AttackCatalog | null): Kind {
  const id = run.scenario_id ?? "";
  if (id.startsWith("baseline")) return "baseline";
  if (run.chain || catalog?.campaigns?.some((c) => c.id === id)) return "chain";
  if (!id) return "picked";
  return "attacks";
}

/** A readable name for what a run ran. */
export function runTitle(run: EmulationRun, catalog: AttackCatalog | null): string {
  const id = run.scenario_id ?? "";
  const campaign = catalog?.campaigns?.find((c) => c.id === id);
  if (campaign) return campaign.name;
  if (run.chain?.name) return run.chain.name;
  const names = id
    .split("+")
    .filter((x) => x && x !== "baseline")
    .map((x) => catalog?.scenarios.find((s) => s.id === x)?.name ?? x);
  if (id.startsWith("baseline")) return names.length ? `Baseline + ${names.join(", ")}` : "Baseline";
  return names.length ? names.join(", ") : plural(run.test_guids.length, "picked test");
}

/** Every run, newest first, filterable by kind. */
export function RunHistory({ runs, twins, catalog }: { runs: EmulationRun[]; twins: Twin[]; catalog: AttackCatalog | null }) {
  const router = useRouter();
  const [kind, setKind] = useState<"all" | Kind>("all");
  const counts = useMemo(() => {
    const c: Record<Kind, number> = { attacks: 0, chain: 0, baseline: 0, picked: 0 };
    for (const r of runs) c[runKind(r, catalog)]++;
    return c;
  }, [runs, catalog]);
  const shown = kind === "all" ? runs : runs.filter((r) => runKind(r, catalog) === kind);
  const twinName = (id: string) => twins.find((t) => t.id === id)?.name || `twin ${id.slice(0, 8)}`;
  const options = [
    { value: "all" as const, label: "All", count: runs.length },
    ...(Object.keys(KIND_LABEL) as Kind[]).filter((k) => counts[k] > 0).map((k) => ({ value: k, label: KIND_LABEL[k], count: counts[k] })),
  ];

  return (
    <Panel aria-labelledby="runs-h">
      <PanelHeader
        id="runs-h"
        title="Run history"
        description={runs.length > 0 ? `${plural(runs.length, "run")}, newest first. Refused runs are kept with the reason.` : undefined}
        actions={runs.length > 0 && options.length > 2 ? <Segmented label="Show runs" value={kind} onValueChange={setKind} options={options} /> : undefined}
      />
      {runs.length === 0 ? (
        <EmptyState compact icon={<History />} title="No runs yet" description="Runs you start appear here, including ones preflight refused." />
      ) : (
        <TableContainer>
          <Table>
            <THead>
              <TR>
                <TH>Started</TH>
                <TH>What ran</TH>
                <TH>Twin</TH>
                <TH className="text-right">Tests</TH>
                <TH>Outcomes</TH>
                <TH>Status</TH>
              </TR>
            </THead>
            <TBody>
              {shown.map((r) => {
                const k = runKind(r, catalog);
                return (
                  <TR key={r.id} data-interactive="true" onClick={() => router.push(`/emulation/runs/${r.id}`)}>
                    <TD className="whitespace-nowrap">
                      <Link href={`/emulation/runs/${r.id}`} className="text-fg hover:underline" onClick={(e) => e.stopPropagation()} title={formatDateTime(r.created_at)}>
                        {formatRelative(r.created_at)}
                      </Link>
                    </TD>
                    <TD>
                      <span className="block max-w-[28rem] truncate text-fg">{runTitle(r, catalog)}</span>
                      <span className="mt-0.5 flex items-center gap-1.5">
                        <Badge size="sm" tone="outline">
                          {KIND_LABEL[k]}
                        </Badge>
                        {r.verify_fixes && (
                          <Badge size="sm" tone="outline">
                            fixes proved
                          </Badge>
                        )}
                      </span>
                    </TD>
                    <TD className="max-w-[14rem] truncate text-muted">{twinName(r.twin_id)}</TD>
                    <TD className="text-right tabular-nums text-muted">{r.test_guids.length}</TD>
                    <TD>
                      <OutcomeSummary executions={r.executions} />
                    </TD>
                    <TD>
                      <RunStatusPill status={r.status} />
                    </TD>
                  </TR>
                );
              })}
            </TBody>
          </Table>
        </TableContainer>
      )}
    </Panel>
  );
}
