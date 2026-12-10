"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { ArrowRight, Compass, GitBranch, ShieldCheck, Target } from "lucide-react";
import { Badge, Button, Panel, PanelHeader, cn } from "@cyberditto/ui";
import { api, type AttackCatalog, type EmulationRun, type Gap } from "@/lib/api";
import { nextTests, RULE_TEXT, type SuggestionRule } from "@/lib/next-tests";
import { preselectHref } from "@/lib/threat-groups";
import { plural } from "@/lib/format";
import { Explain } from "@/components/explain";

const RULE_ICON: Record<SuggestionRule, React.ReactNode> = {
  variant: <ShieldCheck className="text-blocked" />,
  gap: <Target className="text-missed" />,
  follow_on: <GitBranch className="text-accent" />,
};

/**
 * "Tests to run next": a deterministic, rule-based pick of catalog tests
 * after a run (lib/next-tests.ts). One click preselects them on Attack &
 * verify; an approver still reviews and starts the run.
 */
export function NextTests({ run }: { run: EmulationRun }) {
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [gaps, setGaps] = useState<Gap[] | null>(null);
  const [history, setHistory] = useState<EmulationRun[] | null>(null);
  const done = run.status === "completed" || run.status === "aborted" || run.status === "failed";

  useEffect(() => {
    if (!done) return;
    let cancelled = false;
    (async () => {
      try {
        const [c, twin, list, runs] = await Promise.all([api.getAttackCatalog(), api.getTwin(run.twin_id), api.listAssessments(), api.listRuns()]);
        // Gaps come from the machine check the twin was copied from.
        const source = list.assessments
          .filter((a) => a.snapshot_id === twin.snapshot_id && !a.twin_id)
          .sort((a, b) => b.created_at.localeCompare(a.created_at))[0];
        const g = source ? await api.getGaps(source.id).catch(() => null) : null;
        if (cancelled) return;
        // "No result yet" counts every run on this machine's twins (the twins the gap evidence uses).
        const twins = new Set([run.twin_id, ...(g?.evidence_base.twins ?? [])]);
        setCatalog(c);
        setGaps(g?.gaps ?? []);
        setHistory(runs.runs.filter((r) => twins.has(r.twin_id)));
      } catch {
        // Suggestions are an extra: the run page works without them.
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [done, run.twin_id, run.id]);

  const suggestions = useMemo(() => {
    if (!catalog || !gaps || !history) return null;
    const executions = [...history.filter((r) => r.id !== run.id), run].flatMap((r) => r.executions.filter((e) => e.phase !== "after"));
    return nextTests({ run, catalog, history: executions, gaps }).slice(0, catalog.limits.max_tests_per_run);
  }, [catalog, gaps, history, run]);

  if (!done || !suggestions) return null;
  const rules = (Object.keys(RULE_TEXT) as SuggestionRule[]).filter((r) => suggestions.some((s) => s.rule === r));

  return (
    <Panel id="next-tests" aria-labelledby="next-tests-h" className="mb-4 scroll-mt-28">
      <PanelHeader
        id="next-tests-h"
        title="Tests to run next"
        description={
          <>
            {suggestions.length
              ? `${plural(suggestions.length, "catalog test")} chosen by fixed rules from this run's results and the machine's failed controls. `
              : "Nothing to suggest: no rule found a catalog test this run hasn't covered. "}
            <Explain label="How the tests to run next are chosen" title="How these are chosen">
              Three fixed rules, applied in this order, only to tests in the pinned catalog that this run didn&apos;t include: other tests of a technique
              that was blocked; techniques with no result yet that a failed control on this machine is meant to stop; and, for attacks that got
              through, an untested technique from the tactic an attacker would move to next. The same run always gives the same list. No model is
              involved.
            </Explain>
          </>
        }
      />
      {suggestions.length > 0 && (
        <div className="space-y-4 px-4 py-4">
          {rules.map((rule) => (
            <section key={rule} aria-label={RULE_TEXT[rule].title}>
              <h3 className="mb-1 flex items-center gap-1.5 text-xs font-medium text-fg">
                <span aria-hidden className="[&_svg]:size-3.5">
                  {RULE_ICON[rule]}
                </span>
                {RULE_TEXT[rule].title}
              </h3>
              <p className="mb-2 text-2xs leading-4 text-subtle">{RULE_TEXT[rule].explain}</p>
              <ul className="space-y-1.5">
                {suggestions
                  .filter((s) => s.rule === rule)
                  .map((s) => (
                    <li key={s.guid} className="rounded-md border border-line bg-bg px-3 py-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-mono text-xs text-muted">{s.techniqueId}</span>
                        <span className="text-sm text-fg">{s.testName}</span>
                        <Badge size="sm" tone={s.riskTier === "intrusive" ? "logged" : "outline"} className="ml-auto">
                          {s.riskTier}
                        </Badge>
                      </div>
                      <p className="mt-0.5 text-xs text-muted">{s.reason}</p>
                      <p className="mt-0.5 font-mono text-2xs text-faint">{s.guid}</p>
                    </li>
                  ))}
              </ul>
            </section>
          ))}
        </div>
      )}
      <div className={cn("flex flex-wrap items-center gap-3 border-t border-line px-4 py-3", suggestions.length === 0 && "border-t-0 pt-0")}>
        {suggestions.length > 0 ? (
          <Button asChild variant="secondary">
            <Link href={preselectHref(suggestions.map((s) => s.guid), `run:${run.id}`, run.twin_id)}>
              <Compass aria-hidden />
              Preselect {plural(suggestions.length, "test")} on Attack &amp; verify
              <ArrowRight aria-hidden />
            </Link>
          </Button>
        ) : null}
        <p className="min-w-0 flex-1 text-xs text-subtle">Nothing runs from here: an approver reviews the tests and starts the run on a twin.</p>
      </div>
    </Panel>
  );
}
