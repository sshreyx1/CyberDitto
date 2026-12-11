"use client";

import Link from "next/link";
import { useParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { CircleHelp, OctagonX, TriangleAlert } from "lucide-react";
import { Badge, Callout, cn, ErrorNotice, MetaList, Skeleton, Stat, Table, TableContainer, TBody, TD, TH, THead, TR } from "@cyberditto/ui";
import { ApiError, baselinesApi, type BaselineValidation } from "@/lib/api";
import { FORMAT_LABEL, VERDICT } from "@/lib/baseline";
import { formatDateTime, formatScore, plural } from "@/lib/format";
import { FindingStatusPill, OutcomePill, RunStatusPill } from "@/lib/status";
import { IdText, Page } from "@/components/page";
import { useCrumb } from "@/components/shell/shell-context";
import { ExplainedPanel } from "@/components/baseline/explained-panel";
import { AttackEffectPill, ControlEffectPill, VerdictPill } from "@/components/baseline/pills";

const VERDICT_BORDER = { go: "border-blocked/40", no_go: "border-missed/40", inconclusive: "border-logged/40", pending: "border-detected/40" } as const;

function Status({ value }: { value: string }) {
  if (value === "pass" || value === "fail" || value === "unknown" || value === "not_applicable") return <FindingStatusPill status={value} bare />;
  return <span className="text-xs text-subtle">not checked</span>;
}

export default function BaselineResultPage() {
  const { runId } = useParams<{ runId: string }>();
  const [v, setV] = useState<BaselineValidation | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [showAll, setShowAll] = useState(false);

  useCrumb("baselines", "Test a baseline");
  useCrumb(runId, v?.baseline?.name ?? null);

  const load = useCallback(async () => {
    try {
      setV(await baselinesApi.getValidation(runId));
    } catch (err) {
      setError(err instanceof ApiError && err.status === 404 ? "Baseline test not found." : "Could not load the baseline test.");
    }
  }, [runId]);

  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- data fetch on mount; state is set after the request resolves
    load();
  }, [load]);

  useEffect(() => {
    if (v?.run?.status !== "running") return;
    const t = setInterval(load, 3000);
    return () => clearInterval(t);
  }, [v?.run?.status, load]);

  if (!v) {
    return (
      <Page>
        {error ? (
          <ErrorNotice>{error}</ErrorNotice>
        ) : (
          <div role="status" aria-label="Loading the baseline test">
            <Skeleton className="mb-2 h-6 w-64" />
            <Skeleton className="mb-6 h-24 rounded-lg" />
            <Skeleton className="h-80 rounded-lg" />
          </div>
        )}
      </Page>
    );
  }

  const r = v.report;
  const blockers = r.problems.filter((p) => p.severity === "blocker");
  const warnings = r.problems.filter((p) => p.severity === "warning");
  const controls = showAll ? r.controls : r.controls.filter((c) => c.targeted || c.effect !== "unchanged");
  const hidden = r.controls.length - r.controls.filter((c) => c.targeted || c.effect !== "unchanged").length;
  // The report can repeat one reason as its summary, a bullet and its
  // detail (a lab with no real machine says the same thing three ways):
  // show each sentence once.
  const norm = (x: string) => x.trim().replace(/[.\s]+$/, "").toLowerCase();
  const seen = new Set([norm(r.summary)]);
  const reasons = r.reasons.filter((x) => {
    const k = norm(x);
    if (seen.has(k)) return false;
    seen.add(k);
    return true;
  });
  const detail = r.detail && !seen.has(norm(r.detail)) ? r.detail : null;
  // Nothing measured: no attack had a before and after, and no check was
  // compared. Empty sections would read as a clean result, so say so once.
  const finished = r.verdict !== "pending";
  const nothingMeasured = finished && r.attacks.length === 0 && r.controls.length === 0;

  return (
    <Page wide>
      <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
        <div className="min-w-0">
          <p className="text-xs text-subtle">
            Baseline test · {v.baseline ? FORMAT_LABEL[v.baseline.format] : "baseline"} · {formatDateTime(v.created_at)}
          </p>
          <h1 className="mt-1 text-2xl font-semibold text-fg">{v.baseline?.name ?? "Baseline"}</h1>
        </div>
        <div className="flex flex-wrap items-center gap-3 text-sm">
          {v.run && <RunStatusPill status={v.run.status} />}
          <Link href={`/emulation/runs/${v.run_id}`} className="text-muted underline underline-offset-2 hover:text-fg">
            Open the attack run
          </Link>
          <Link href="/emulation/baselines" className="text-muted underline underline-offset-2 hover:text-fg">
            All baseline tests
          </Link>
        </div>
      </div>

      <section aria-labelledby="verdict-h" className={cn("mb-4 rounded-lg border-2 bg-surface p-4", VERDICT_BORDER[r.verdict])}>
        <div className="flex flex-wrap items-center gap-3">
          <h2 id="verdict-h" className="text-base font-semibold text-fg">
            Roll-out verdict
          </h2>
          <VerdictPill verdict={r.verdict} />
        </div>
        <p className="mt-2 text-sm text-fg">{r.summary}</p>
        <p className="mt-1 text-xs text-subtle">{VERDICT[r.verdict].explain}</p>
        {reasons.length > 0 && (
          <ul className="mt-2 list-disc space-y-0.5 pl-5 text-sm text-muted">
            {reasons.map((x, i) => (
              <li key={i}>{x}</li>
            ))}
          </ul>
        )}
        {detail && <p className="mt-2 text-xs text-subtle">{detail}</p>}
        <div className="mt-4 grid grid-cols-2 gap-4 border-t border-line pt-3 sm:grid-cols-4">
          <Stat label="Score before" value={formatScore(r.score_before)} />
          <Stat label="Score after" value={formatScore(r.score_after)} />
          <Stat label="Settings applied" value={`${r.settings_applied} / ${r.settings_planned}`} hint={r.settings_refused ? `${r.settings_refused} refused by the twin` : undefined} />
          <Stat label="Attacks compared" value={r.attacks.length} hint={`${plural(r.regression_tests.length, "regression test")}${r.scenario_ids.length ? ` + ${r.scenario_ids.join(", ")}` : ""}`} />
        </div>
      </section>

      <div className="space-y-4">
        {nothingMeasured ? (
          <section aria-labelledby="unmeasured-h" className="rounded-lg border border-logged/30 bg-logged/[0.06] p-4">
            <h2 id="unmeasured-h" className="flex items-center gap-2 text-sm font-medium text-fg">
              <CircleHelp className="size-4 text-logged" aria-hidden />
              Nothing could be measured
            </h2>
            <p className="mt-1.5 text-sm text-muted">
              No attack produced a before-and-after result and no check was compared, so this test says nothing about whether the baseline
              is safe to roll out. It is not a clean result.
            </p>
            <p className="mt-1.5 text-sm text-muted">
              Why: <span className="text-fg">{r.summary}</span>
            </p>
            <p className="mt-1.5 text-sm text-muted">
              To get a real answer, test it on a twin built on a lab provider that runs a Windows VM, or{" "}
              <Link href={`/emulation/runs/${v.run_id}`} className="underline underline-offset-2 hover:text-fg">
                open the attack run
              </Link>{" "}
              to see where it stopped.
            </p>
          </section>
        ) : (
          <>
        <ExplainedPanel
          title="What the baseline broke or weakened"
          description={r.problems.length ? `${plural(blockers.length, "blocker")} · ${plural(warnings.length, "warning")}` : "Nothing found"}
          explain={
            <>
              <p>
                <span className="font-medium text-fg">Blockers</span> stop the roll-out: a fix that earlier attacks proved, now undone; a check
                that passed before and fails with the baseline; or an attack that did better against the twin with the baseline applied.
              </p>
              <p>
                <span className="font-medium text-fg">Warnings</span> don&apos;t stop it but need a look: settings the twin refused to apply, or an
                attack that an earlier fix stopped and that this baseline alone leaves working (roll that fix out alongside it).
              </p>
            </>
          }
        >
          {r.problems.length === 0 ? (
            <p className="p-4 text-sm text-muted">
              {!finished
                ? "Results appear when the test finishes."
                : r.attacks.length === 0
                  ? "No check got worse, but no attack could be compared, so attacks don't confirm it."
                  : "Nothing measured got worse with this baseline applied."}
            </p>
          ) : (
            <ul className="divide-y divide-line">
              {[...blockers, ...warnings].map((p, i) => (
                <li key={i} className="flex items-start gap-2.5 px-4 py-3 text-sm">
                  {p.severity === "blocker" ? (
                    <OctagonX className="mt-0.5 size-4 shrink-0 text-missed" aria-label="Blocker" />
                  ) : (
                    <TriangleAlert className="mt-0.5 size-4 shrink-0 text-logged" aria-label="Warning" />
                  )}
                  <span className="min-w-0">
                    <span className="font-medium text-fg">{p.title}</span>
                    {p.control_id && <span className="ml-2 font-mono text-xs text-subtle">{p.control_id}</span>}
                    <span className="block text-muted">{p.detail}</span>
                  </span>
                </li>
              ))}
            </ul>
          )}
        </ExplainedPanel>

        <ExplainedPanel
          title="Settings that changed"
          description={`${plural(r.controls.length, "check")} compared before and after the baseline`}
          actions={
            hidden > 0 ? (
              <button type="button" className="text-xs text-muted underline underline-offset-2 hover:text-fg" onClick={() => setShowAll(!showAll)}>
                {showAll ? "Only changes" : `Show all (${r.controls.length})`}
              </button>
            ) : undefined
          }
          explain={
            <>
              <p>
                The twin was checked twice: once as copied from the real machine, and again with the baseline applied. Each row is one
                CyberDitto check, with the value the twin reported each time and whether the check passed.
              </p>
              <p>
                &quot;Targeted&quot; means the baseline sets something this check reads. &quot;Proven&quot; means an earlier attack run proved
                this check&apos;s fix works, so undoing it is a blocker.
              </p>
            </>
          }
        >
          {controls.length === 0 ? (
            <p className="p-4 text-sm text-muted">{r.verdict === "pending" ? "The twin is checked again once the baseline is applied." : "No check changed."}</p>
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>Check</TH>
                    <TH>Before</TH>
                    <TH>After</TH>
                    <TH>Effect</TH>
                  </TR>
                </THead>
                <TBody>
                  {controls.map((c) => (
                    <TR key={c.control_id}>
                      <TD className="max-w-sm">
                        <span className="font-mono text-xs text-subtle">{c.control_id}</span>{" "}
                        <span className="text-fg">{c.title}</span>
                        <span className="mt-0.5 flex flex-wrap gap-1">
                          {c.targeted && <Badge tone="accent">targeted</Badge>}
                          {c.proven && <Badge tone="blocked">proven</Badge>}
                        </span>
                      </TD>
                      <TD>
                        <Status value={c.before} />
                        {c.observed_before && <span className="block max-w-xs break-words font-mono text-2xs text-subtle">{c.observed_before}</span>}
                      </TD>
                      <TD>
                        <Status value={c.after} />
                        {c.observed_after && <span className="block max-w-xs break-words font-mono text-2xs text-subtle">{c.observed_after}</span>}
                      </TD>
                      <TD>
                        <ControlEffectPill effect={c.effect} />
                      </TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </ExplainedPanel>

        <ExplainedPanel
          title="Attack outcomes before and after"
          description={`${plural(r.attacks.length, "attack")}${r.attacks.some((a) => a.regression) ? ` · ${r.attacks.filter((a) => a.regression).length} from the regression pack` : ""}`}
          explain={
            <>
              <p>
                Each attack ran on the twin as copied, then again with the baseline applied. The regression pack is the attacks that proved
                your existing fixes; it always runs, so a baseline that undoes a fix shows up here.
              </p>
              <p>
                &quot;Worse&quot; means the attack got further with the baseline (for example blocked before, only logged after). &quot;No
                clear result&quot; means one of the two runs gave no usable outcome, so it counts neither way.
              </p>
            </>
          }
        >
          {r.attacks.length === 0 ? (
            <p className="p-4 text-sm text-muted">
              {r.verdict === "pending" ? "Attack results appear as the test runs." : "No attack produced a before-and-after result."}
            </p>
          ) : (
            <TableContainer>
              <Table>
                <THead>
                  <TR>
                    <TH>Attack</TH>
                    <TH>Before</TH>
                    <TH>After</TH>
                    <TH>Effect</TH>
                  </TR>
                </THead>
                <TBody>
                  {r.attacks.map((a) => (
                    <TR key={a.test_guid}>
                      <TD className="max-w-sm">
                        <span className="font-mono text-xs text-subtle">{a.technique_id}</span> <span className="text-fg">{a.test_name}</span>
                        {a.regression && (
                          <span className="mt-0.5 block text-xs text-subtle">
                            Regression test{a.proven_by?.length ? `: proved ${a.proven_by.join(", ")}` : ""}
                          </span>
                        )}
                      </TD>
                      <TD>
                        <OutcomePill outcome={a.before} bare />
                      </TD>
                      <TD>
                        <OutcomePill outcome={a.after} bare />
                      </TD>
                      <TD>
                        <AttackEffectPill effect={a.effect} />
                      </TD>
                    </TR>
                  ))}
                </TBody>
              </Table>
            </TableContainer>
          )}
        </ExplainedPanel>
          </>
        )}

        {(v.baseline?.not_applied.length ?? 0) + r.refused_errors.length > 0 && (
          <ExplainedPanel
            title="Not tested"
            description="Parts of the baseline this result does not cover"
            explain={
              <p>
                &quot;Not applied&quot; entries could not be mapped to a typed setting, or were refused by the safety rules, so they were never
                sent to the twin. &quot;Refused by the twin&quot; settings were sent but the twin could not apply them. Review both before rolling
                out: real machines may treat them the same way.
              </p>
            }
          >
            <div className="space-y-3 p-4 text-sm">
              {r.refused_errors.length > 0 && (
                <Callout tone="caution">
                  <span>
                    <span className="font-medium text-fg">Refused by the twin</span>
                    <ul className="mt-1 list-disc pl-5 text-xs text-muted">
                      {r.refused_errors.map((e, i) => (
                        <li key={i}>{e}</li>
                      ))}
                    </ul>
                  </span>
                </Callout>
              )}
              {v.baseline && v.baseline.not_applied.length > 0 && (
                <ul className="divide-y divide-line rounded-md border border-line text-xs">
                  {v.baseline.not_applied.map((s, i) => (
                    <li key={i} className="px-3 py-2">
                      <span className="font-mono text-subtle">{s.origin}</span> <span className="break-words text-fg">{s.description}</span>
                      <span className="block text-muted">{s.reason}</span>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          </ExplainedPanel>
        )}

        {v.baseline && (
          <section aria-label="About this baseline" className="rounded-lg border border-line bg-surface p-4">
            <MetaList
              items={[
                { label: "Baseline", value: v.baseline.name },
                { label: "Source", value: FORMAT_LABEL[v.baseline.format] + (v.baseline.filename ? ` · ${v.baseline.filename}` : "") },
                { label: "Settings", value: plural(v.baseline.items.length, "setting") },
                { label: "SHA-256", value: <span className="break-all font-mono text-xs">{v.baseline.sha256}</span> },
                { label: "Twin", value: v.run ? <IdText id={v.run.twin_id} /> : "—" },
                ...(v.baseline.approved_at ? [{ label: "Approved", value: formatDateTime(v.baseline.approved_at) }] : []),
              ]}
            />
          </section>
        )}
      </div>
    </Page>
  );
}
