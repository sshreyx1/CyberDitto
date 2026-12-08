"use client";

import { useMemo, useState } from "react";
import {
  Badge,
  cn,
  MetaList,
  ProgressBar,
  Segmented,
  Sheet,
  SheetContent,
  SheetSection,
  StackedBar,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@cyberditto/ui";
import type { FidelityItemStatus, Twin } from "@/lib/api";

const STATUS: Record<FidelityItemStatus, { label: string; className: string }> = {
  match: { label: "Match", className: "text-blocked" },
  mismatch: { label: "Mismatch", className: "text-missed" },
  unknown: { label: "Unknown", className: "text-detected" },
  not_replicated: { label: "Not replicated", className: "text-subtle" },
};

type Filter = "all" | FidelityItemStatus;

const AREAS: Record<string, string> = {
  "registry.tree": "Security policy in the registry",
  services: "Services",
  "firewall.rules": "Firewall rules",
  "firewall.profiles": "Firewall profiles",
  "defender.preferences": "Microsoft Defender",
  "security.policy": "Password, lockout and user rights",
  "audit.policy": "Audit logging",
  "accounts.local_users": "Local accounts",
  "accounts.local_groups": "Group membership",
  "network.shares": "Shared folders",
  "windows.features": "Windows features",
  "system.mitigations": "Exploit protection",
  "applocker.policy": "App control (AppLocker)",
};

function areaLabel(category: string): string {
  return AREAS[category] ?? category;
}

/**
 * The measured fidelity of one twin: every setting compared between the
 * source snapshot and the twin after configuration, and the categories the
 * lab cannot replicate (docs/lab.md).
 */
export function FidelityReportSheet({ twin, onClose }: { twin: Twin | null; onClose: () => void }) {
  const [filter, setFilter] = useState<Filter>("mismatch");
  const report = twin?.fidelity_report ?? null;
  const items = useMemo(() => report?.items ?? [], [report]);
  const counts = useMemo(() => {
    const c: Record<FidelityItemStatus, number> = { match: 0, mismatch: 0, unknown: 0, not_replicated: 0 };
    items.forEach((i) => (c[i.status] += 1));
    return c;
  }, [items]);
  const shown = filter === "all" ? items : items.filter((i) => i.status === filter);

  return (
    <Sheet open={twin !== null} onOpenChange={(o) => !o && onClose()}>
      {twin && (
        <SheetContent
          size="lg"
          title="Fidelity report"
          meta={
            <Badge tone="outline">{twin.name || <span className="font-mono">{twin.id.slice(0, 8)}</span>}</Badge>
          }
          description="How closely this twin matches its source snapshot, measured inside the twin after configuration."
        >
          {!report ? (
            <SheetSection title="Not measured">
              <p className="text-sm text-muted">
                {twin.provider === "fake"
                  ? "The fake lab provider has no virtual machine, so there is nothing to measure."
                  : "This twin has not finished its verifying step yet."}
              </p>
            </SheetSection>
          ) : (
            <>
              <SheetSection title="Summary">
                <MetaList
                  items={[
                    { label: "Score", value: report.score === null ? "nothing comparable" : `${report.score.toFixed(1)} / 100` },
                    { label: "Settings matched", value: `${report.matched} of ${report.compared} compared` },
                    { label: "Configuration plan", value: `${report.plan_size} change${report.plan_size === 1 ? "" : "s"}, ${report.plan_failures} failed` },
                  ]}
                />
                {items.length > 0 && (
                  <StackedBar
                    className="mt-4"
                    label="Settings compared"
                    segments={[
                      { key: "match", value: counts.match, tone: "blocked", label: "Match" },
                      { key: "mismatch", value: counts.mismatch, tone: "missed", label: "Mismatch" },
                      { key: "unknown", value: counts.unknown, tone: "detected", label: "Unknown" },
                      { key: "not_replicated", value: counts.not_replicated, tone: "neutral", label: "Not replicated" },
                    ]}
                  />
                )}
                <p className="mt-2 text-xs text-subtle">Unknown settings are left out of the score, never counted as matches.</p>
              </SheetSection>

              {(report.categories?.length ?? 0) > 0 && (
                <SheetSection title="By area">
                  <ul className="space-y-2.5">
                    {report.categories!.map((c) => {
                      const pct = c.compared > 0 ? (c.matched / c.compared) * 100 : null;
                      return (
                        <li key={c.category}>
                          <div className="flex items-baseline justify-between gap-3 text-sm">
                            <span className="text-fg">{areaLabel(c.category)}</span>
                            <span className="tabular-nums text-subtle">
                              {c.matched}/{c.compared}
                              {c.unknown ? <span className="text-faint"> · {c.unknown} unknown</span> : null}
                            </span>
                          </div>
                          <ProgressBar value={pct ?? 0} label={`${areaLabel(c.category)} copied`} className="mt-1" />
                        </li>
                      );
                    })}
                  </ul>
                </SheetSection>
              )}

              {(report.plan_errors?.length ?? 0) > 0 && (
                <SheetSection title="Settings Windows refused">
                  <ul className="space-y-1 font-mono text-2xs text-subtle">
                    {report.plan_errors!.map((e, i) => (
                      <li key={i} className="break-all">
                        {e}
                      </li>
                    ))}
                  </ul>
                </SheetSection>
              )}

              {(report.known_gaps?.length ?? 0) > 0 && (
                <SheetSection title="Known gaps">
                  <ul className="space-y-2">
                    {report.known_gaps!.map((g) => (
                      <li key={g.category} className="text-sm">
                        <span className="font-medium text-fg">{g.category}</span>
                        <span className="text-muted">: {g.reason}</span>
                      </li>
                    ))}
                  </ul>
                </SheetSection>
              )}

              {items.length > 0 && (
                <SheetSection title="Settings">
                  <Segmented<Filter>
                    label="Filter settings"
                    value={filter}
                    onValueChange={setFilter}
                    className="mb-3"
                    options={[
                      { value: "mismatch", label: "Mismatch", count: counts.mismatch },
                      { value: "unknown", label: "Unknown", count: counts.unknown },
                      { value: "match", label: "Match", count: counts.match },
                      { value: "all", label: "All", count: items.length },
                    ]}
                  />
                  {shown.length === 0 ? (
                    <p className="py-4 text-sm text-subtle">No settings in this group.</p>
                  ) : (
                    <TableContainer>
                      <Table>
                        <THead>
                          <TR>
                            <TH>Setting</TH>
                            <TH>Source</TH>
                            <TH>Twin</TH>
                            <TH>Status</TH>
                          </TR>
                        </THead>
                        <TBody>
                          {shown.map((i) => (
                            <TR key={`${i.category}/${i.setting}`}>
                              <TD>
                                <div className="text-xs text-subtle">{i.category}</div>
                                <div className="break-all font-mono text-xs text-fg">{i.setting}</div>
                              </TD>
                              <TD className="break-all font-mono text-xs">{i.source || "—"}</TD>
                              <TD className="break-all font-mono text-xs">{i.twin || "—"}</TD>
                              <TD className={cn("whitespace-nowrap text-xs font-medium", STATUS[i.status].className)}>{STATUS[i.status].label}</TD>
                            </TR>
                          ))}
                        </TBody>
                      </Table>
                    </TableContainer>
                  )}
                </SheetSection>
              )}
            </>
          )}
        </SheetContent>
      )}
    </Sheet>
  );
}
