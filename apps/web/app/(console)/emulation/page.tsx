"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Fragment, useEffect, useMemo, useState, type FormEvent, type ReactNode } from "react";
import { ChevronRight, Circle, CircleCheck, Crosshair, FlaskConical, History, Layers, ShieldAlert, ShieldCheck, ShieldX } from "lucide-react";
import {
  Badge,
  Button,
  buttonVariants,
  Checkbox,
  CodeBlock,
  cn,
  EmptyState,
  ErrorNotice,
  Panel,
  PanelHeader,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  StatusPill,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@cyberditto/ui";
import { api, ApiError, type AttackCatalog, type EmulationRun, type Twin } from "@/lib/api";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { RunStatusPill } from "@/lib/status";
import { OutcomeSummary } from "@/components/outcome-summary";
import { Page, PageHeader } from "@/components/page";
import { AttackWarning } from "@/components/shell/authorised-notice";
import { announceWork } from "@/lib/background";
import { PickedTests } from "@/components/picked-tests";

function ReadyItem({ ok, children, pending }: { ok: boolean; pending?: boolean; children: ReactNode }) {
  return (
    <li className="flex items-start gap-2 py-1.5 text-sm">
      {ok ? (
        <CircleCheck className="mt-0.5 size-4 shrink-0 text-blocked" aria-hidden />
      ) : (
        <Circle className={cn("mt-0.5 size-4 shrink-0", pending ? "text-faint" : "text-missed")} aria-hidden />
      )}
      <span className={ok ? "text-fg" : "text-muted"}>
        {children}
        <span className="sr-only">{ok ? " (done)" : " (not yet)"}</span>
      </span>
    </li>
  );
}

export default function EmulationPage() {
  const router = useRouter();
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [twins, setTwins] = useState<Twin[]>([]);
  const [runs, setRuns] = useState<EmulationRun[]>([]);
  const [twinId, setTwinId] = useState("");
  // Several scenarios can run as one run, up to the per-run test limit.
  const [scenarioIds, setScenarioIds] = useState<string[]>([]);
  // A kill-chain campaign is picked on its own (exclusive of scenarios).
  const [campaignId, setCampaignId] = useState("");
  const [acknowledged, setAcknowledged] = useState(false);
  const [verifyFixes, setVerifyFixes] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [openTest, setOpenTest] = useState<string | null>(null);
  // Tests preselected by a threat group or a run's "Tests to run next".
  const [pickedGuids, setPickedGuids] = useState<string[]>([]);
  const [pickSource, setPickSource] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([api.getAttackCatalog(), api.listTwins(), api.listRuns()])
      .then(([c, t, r]) => {
        setCatalog(c);
        const built = t.twins.filter((x) => x.state === "ready" || x.state === "running" || x.state === "stopped");
        setTwins(built);
        setRuns(r.runs);
        // Arriving from the home page's "Choose attacks" preselects the twin.
        // A run's fix plan ("Re-test with these fixes") also preselects the scenarios.
        const q = new URLSearchParams(window.location.search);
        const wanted = q.get("twin");
        const pick = built.find((x) => x.id === wanted) ?? (built.length === 1 ? built[0] : undefined);
        if (pick) setTwinId(pick.id);
        const asked = (q.get("scenario") ?? "").split(",").filter((id) => c.scenarios.some((s) => s.id === id));
        const picked = [...new Set((q.get("tests") ?? "").split(","))].filter((g) => c.tests.some((t) => t.guid === g));
        setPickedGuids(picked);
        setPickSource(q.get("source"));
        setScenarioIds(asked.length || picked.length ? asked : c.scenarios[0] ? [c.scenarios[0].id] : []);
        if (q.get("verify") === "1") setVerifyFixes(true);
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load emulation data."));
  }, []);

  const campaign = useMemo(() => catalog?.campaigns?.find((c) => c.id === campaignId), [catalog, campaignId]);
  const scenarioTests = useMemo(() => {
    if (!catalog) return [];
    const guids = [...new Set([...scenarioIds.flatMap((id) => catalog.scenarios.find((s) => s.id === id)?.test_guids ?? []), ...pickedGuids])];
    return guids.map((g) => catalog.tests.find((t) => t.guid === g)).filter((t) => !!t);
  }, [scenarioIds, pickedGuids, catalog]);
  // A campaign's tests, in step order (one row per step).
  const campaignTests = useMemo(() => {
    if (!catalog || !campaign) return [];
    return campaign.steps.map((s) => catalog.tests.find((t) => t.guid === s.test_guid)).filter((t) => !!t);
  }, [catalog, campaign]);
  // What will actually run: a campaign's ordered steps, or the picked scenarios.
  const activeTests = campaignId ? campaignTests : scenarioTests;
  const hasSelection = scenarioIds.length > 0 || pickedGuids.length > 0 || campaignId !== "";
  // Picking scenarios and a campaign are mutually exclusive.
  const toggleScenario = (id: string) => {
    setCampaignId("");
    setScenarioIds((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]));
  };
  const pickCampaign = (id: string) => {
    setScenarioIds([]);
    setPickedGuids([]);
    setCampaignId((cur) => (cur === id ? "" : id));
  };

  // A scenario with a "-broad" version is one card with a Focused / Broad
  // choice: the focused set is the few tests that matter most, the broad
  // one every eligible test for those techniques (up to the run limit).
  const groups = useMemo(() => {
    const all = catalog?.scenarios ?? [];
    const byId = new Map(all.map((s) => [s.id, s]));
    return all
      .filter((s) => !(s.id.endsWith("-broad") && byId.has(s.id.slice(0, -"-broad".length))))
      .map((s) => ({ base: s, broad: byId.get(`${s.id}-broad`) }));
  }, [catalog]);
  // Picking a depth for an already selected card swaps its scenario.
  const pickDepth = (baseId: string, broadId: string, broad: boolean) => {
    setCampaignId("");
    setScenarioIds((ids) => {
      const without = ids.filter((x) => x !== baseId && x !== broadId);
      return [...without, broad ? broadId : baseId];
    });
  };

  async function onStart(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const pick = campaignId
        ? { campaign_id: campaignId }
        : scenarioIds.length === 1
          ? { scenario_id: scenarioIds[0] }
          : { scenario_ids: scenarioIds };
      const tests = !campaignId && pickedGuids.length ? { test_guids: pickedGuids } : {};
      const run = await api.startRun({ twin_id: twinId, ...pick, ...tests, authorisation_acknowledged: acknowledged, verify_fixes: verifyFixes });
      announceWork();
      router.push(`/emulation/runs/${run.id}`);
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not start the run.");
      setBusy(false);
    }
  }

  if (!catalog) {
    return (
      <Page>
        {error ? (
          <ErrorNotice>{error}</ErrorNotice>
        ) : (
          <div role="status" aria-label="Loading emulation">
            <Skeleton className="mb-2 h-6 w-40" />
            <Skeleton className="mb-6 h-4 w-96" />
            <div className="grid gap-4 lg:grid-cols-[1fr_320px]">
              <Skeleton className="h-96 rounded-lg" />
              <Skeleton className="h-64 rounded-lg" />
            </div>
          </div>
        )}
      </Page>
    );
  }

  const withinLimits = activeTests.length > 0 && activeTests.length <= catalog.limits.max_tests_per_run;
  const intrusive = activeTests.filter((t) => t.risk_tier === "intrusive").length;

  return (
    <Page wide>
      <PageHeader
        title="Attack & verify"
        actions={
          <Link href="/emulation/baselines" className={buttonVariants({ variant: "secondary", size: "md" })}>
            <FlaskConical className="size-4" aria-hidden />
            Test a baseline
          </Link>
        }
        meta={
          catalog.verified ? (
            <StatusPill tone="blocked" icon={<ShieldCheck />} label="Catalog verified" />
          ) : (
            <StatusPill tone="danger" icon={<ShieldX />} label="Catalog not verified" />
          )
        }
        description={
          <>
            Run real attacker techniques against a twin, apply the fixes inside it, and run them again to prove the fixes work.
            Curated Atomic Red Team tests, pinned to{" "}
            <span className="font-mono text-xs text-muted">
              {catalog.repository}@{catalog.commit.slice(0, 12)}
            </span>{" "}
            ({catalog.commit_date}, {catalog.license}).
          </>
        }
      />

      <AttackWarning className="mb-4" />

      {!catalog.verified && (
        <ErrorNotice className="mb-4" title="Catalog NOT verified — every run will be refused">
          {catalog.verification_detail}
        </ErrorNotice>
      )}

      <form onSubmit={onStart} className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-4">
          <Panel aria-labelledby="twin-h">
            <PanelHeader id="twin-h" title="1 · Target twin" description="Built twins only. Attacks never run against an asset." />
            <div className="p-4">
              {twins.length === 0 ? (
                <EmptyState
                  compact
                  className="px-0 py-2"
                  icon={<Layers />}
                  title="No built twins"
                  description={
                    <>
                      <Link href="/assets" className="underline underline-offset-2 hover:text-fg">
                        Build one from an asset&apos;s snapshot
                      </Link>{" "}
                      first.
                    </>
                  }
                />
              ) : (
                <Select value={twinId} onValueChange={setTwinId}>
                  <SelectTrigger className="max-w-md" aria-label="Twin (built twins only)">
                    <SelectValue placeholder="Choose a twin…" />
                  </SelectTrigger>
                  <SelectContent>
                    {twins.map((t) => (
                      <SelectItem key={t.id} value={t.id} description={`${t.provider} · ${t.state} · twin ${t.id.slice(0, 8)}`}>
                        {t.name || t.id.slice(0, 8)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              )}
            </div>
          </Panel>

          <PickedTests
            tests={pickedGuids.map((g) => catalog.tests.find((t) => t.guid === g)).filter((t) => !!t)}
            source={pickSource}
            onRemove={(g) => setPickedGuids((ids) => ids.filter((x) => x !== g))}
            onClear={() => setPickedGuids([])}
          />

          <Panel aria-labelledby="scenario-h">
            <PanelHeader
              id="scenario-h"
              title="2 · Scenarios"
              description={`Pick one or more. Together they run as one run on the twin, up to ${catalog.limits.max_tests_per_run} tests; for more, start the next run when this one finishes.`}
            />
            <div role="group" aria-label="Scenarios" className="grid gap-2 p-4 sm:grid-cols-2 xl:grid-cols-3">
              {groups.map(({ base, broad }) => {
                const broadOn = !!broad && scenarioIds.includes(broad.id);
                const s = broadOn && broad ? broad : base;
                const selected = scenarioIds.includes(base.id) || broadOn;
                return (
                  <div
                    key={base.id}
                    className={cn(
                      "flex flex-col rounded-md border transition-colors duration-100",
                      selected ? "border-fg/40 bg-active" : "border-line hover:border-line-strong hover:bg-hover",
                    )}
                  >
                    <button
                      type="button"
                      role="checkbox"
                      aria-checked={selected}
                      onClick={() => (selected ? setScenarioIds((ids) => ids.filter((x) => x !== base.id && x !== broad?.id)) : toggleScenario(s.id))}
                      className="flex-1 p-3 text-left"
                    >
                      <span className="flex items-center justify-between gap-2">
                        <span className="text-sm font-medium text-fg">{base.name}</span>
                        <span className="text-xs tabular-nums text-subtle">{plural(s.test_guids.length, "test")}</span>
                      </span>
                      <span className="mt-1 line-clamp-2 block text-xs text-subtle">{s.description}</span>
                    </button>
                    {broad && (
                      <div role="radiogroup" aria-label={`${base.name} depth`} className="mx-3 mb-3 grid grid-cols-2 rounded-md border border-line bg-bg p-0.5 text-xs">
                        {[
                          { label: "Focused", value: false, n: base.test_guids.length },
                          { label: "Broad", value: true, n: broad.test_guids.length },
                        ].map((o) => {
                          const on = o.value === broadOn;
                          return (
                            <button
                              key={o.label}
                              type="button"
                              role="radio"
                              aria-checked={on}
                              onClick={() => pickDepth(base.id, broad.id, o.value)}
                              className={cn("rounded px-2 py-1 transition-colors", on ? "bg-surface text-fg shadow-sm" : "text-subtle hover:text-fg")}
                            >
                              {o.label} <span className="tabular-nums text-faint">· {o.n}</span>
                            </button>
                          );
                        })}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
            {hasSelection && (
              <TableContainer className="border-t border-line">
                <Table>
                  <THead>
                    <TR>
                      <TH className="w-8">
                        <span className="sr-only">Expand</span>
                      </TH>
                      <TH>{campaignId ? "Step · Technique" : "Technique"}</TH>
                      <TH>Test</TH>
                      <TH>Tier</TH>
                      <TH>Elevated</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {activeTests.map((t, idx) => {
                      const open = openTest === t.guid;
                      return (
                        <Fragment key={t.guid}>
                          <TR data-interactive="true" onClick={() => setOpenTest(open ? null : t.guid)}>
                            <TD>
                              <button
                                type="button"
                                aria-expanded={open}
                                aria-label={`${open ? "Hide" : "Show"} command for ${t.name}`}
                                onClick={(e) => {
                                  e.stopPropagation();
                                  setOpenTest(open ? null : t.guid);
                                }}
                                className="inline-flex size-5 items-center justify-center rounded text-subtle hover:text-fg"
                              >
                                <ChevronRight className={cn("size-3.5 transition-transform duration-100", open && "rotate-90")} aria-hidden />
                              </button>
                            </TD>
                            <TD>
                              <span className="font-mono text-xs text-muted">
                                {campaignId && <span className="mr-1 text-faint">{idx + 1}.</span>}
                                {t.technique_id}
                              </span>
                              <span className="block text-xs text-subtle">
                                {campaignId && campaign ? `${campaign.steps[idx]?.tactic} · ` : ""}
                                {t.technique_name}
                              </span>
                            </TD>
                            <TD className="text-fg">{t.name}</TD>
                            <TD>
                              {t.risk_tier === "intrusive" ? (
                                <StatusPill tone="logged" icon={<ShieldAlert />} label="intrusive" />
                              ) : (
                                <Badge tone="outline">benign</Badge>
                              )}
                            </TD>
                            <TD className="text-muted">{t.elevation_required ? "yes" : "no"}</TD>
                          </TR>
                          {open && (
                            <TR>
                              <TD colSpan={5} className="bg-inset py-3">
                                {t.curation_note && <p className="mb-2 text-xs text-subtle">{t.curation_note}</p>}
                                <CodeBlock caption={`${t.executor} command`}>{t.command}</CodeBlock>
                                {t.cleanup && (
                                  <CodeBlock caption="cleanup" className="mt-2">
                                    {t.cleanup}
                                  </CodeBlock>
                                )}
                              </TD>
                            </TR>
                          )}
                        </Fragment>
                      );
                    })}
                  </TBody>
                </Table>
              </TableContainer>
            )}
          </Panel>

          {(catalog.campaigns?.length ?? 0) > 0 && (
            <Panel aria-labelledby="campaign-h">
              <PanelHeader
                id="campaign-h"
                title="Or run a kill-chain campaign"
                description="An ordered chain of attacks, the way a real intruder works: each step uses what an earlier step produced (a created file, a new account), so the chain only continues while every link holds. Pick one instead of scenarios; the run page shows the attack path and where it broke."
              />
              <div role="radiogroup" aria-label="Kill-chain campaigns" className="grid gap-2 p-4 sm:grid-cols-2 xl:grid-cols-3">
                {catalog.campaigns!.map((c) => {
                  const on = campaignId === c.id;
                  const tactics = [...new Set(c.steps.map((s) => s.tactic))];
                  return (
                    <button
                      key={c.id}
                      type="button"
                      role="radio"
                      aria-checked={on}
                      onClick={() => pickCampaign(c.id)}
                      className={cn(
                        "flex flex-col rounded-md border p-3 text-left transition-colors duration-100",
                        on ? "border-fg/40 bg-active" : "border-line hover:border-line-strong hover:bg-hover",
                      )}
                    >
                      <span className="flex items-center justify-between gap-2">
                        <span className="text-sm font-medium text-fg">{c.name}</span>
                        <span className="text-xs tabular-nums text-subtle">{plural(c.steps.length, "step")}</span>
                      </span>
                      <span className="mt-1 line-clamp-3 block text-xs text-subtle">{c.description}</span>
                      <span className="mt-2 flex flex-wrap items-center gap-1 text-2xs text-muted">
                        {tactics.map((t, i) => (
                          <Fragment key={t}>
                            {i > 0 && <ChevronRight aria-hidden className="size-3" />}
                            <span className="rounded border border-line px-1 py-0.5 uppercase tracking-wide">{t}</span>
                          </Fragment>
                        ))}
                      </span>
                    </button>
                  );
                })}
              </div>
            </Panel>
          )}
        </div>

        <Panel className="lg:sticky lg:top-16" aria-labelledby="preflight-h">
          <PanelHeader id="preflight-h" title="3 · Authorise and run" />
          <div className="p-4">
            <ul aria-label="Before you start">
              <ReadyItem ok={twinId !== ""} pending>
                Twin selected
              </ReadyItem>
              <ReadyItem ok={catalog.verified}>Catalog verified</ReadyItem>
              <ReadyItem ok={withinLimits}>
                {activeTests.length} of max {catalog.limits.max_tests_per_run} {campaignId ? "chain steps" : "tests"},{" "}
                {Math.round(catalog.limits.max_run_seconds / 60)} min limit
                {activeTests.length > catalog.limits.max_tests_per_run && (
                  <span className="block text-xs text-subtle">Too many for one run: drop a scenario and run it next.</span>
                )}
              </ReadyItem>
              <ReadyItem ok={activeTests.length > 0 && activeTests.every((t) => t.risk_tier === "benign" || t.risk_tier === "intrusive")}>
                No destructive tests{intrusive > 0 && <span className="text-subtle"> · {intrusive} intrusive</span>}
              </ReadyItem>
              <ReadyItem ok={acknowledged} pending>
                Authorisation acknowledged
              </ReadyItem>
            </ul>
            <label className="mt-3 flex cursor-pointer items-start gap-2.5 rounded-md border border-accent/30 bg-accent-soft p-3 text-sm text-fg">
              <Checkbox checked={verifyFixes} onCheckedChange={(v) => setVerifyFixes(v === true)} className="mt-0.5" aria-label="Prove the fixes" />
              <span>
                <span className="font-medium">Prove the fixes</span>
                <span className="block text-xs text-subtle">
                  After the attacks, apply the reviewed fixes inside the twin and run the same attacks again. Takes longer; shows before and
                  after.
                </span>
              </span>
            </label>
            <label className="mt-3 flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
              <Checkbox checked={acknowledged} onCheckedChange={(v) => setAcknowledged(v === true)} className="mt-0.5" aria-label="I acknowledge the authorisation statement" />
              <span>{catalog.authorisation_statement}</span>
            </label>
            <p className="mt-3 text-xs text-subtle">
              Preflight checks the twin is built, the lab is isolated, the catalog is verified, every test is from the catalog
              and not destructive, the run is within limits ({catalog.limits.max_tests_per_run} tests,{" "}
              {catalog.limits.max_run_seconds / 60} min), and you are an approver who acknowledged the statement above. A refused
              run is still recorded, with the reason.
            </p>
            {error && <ErrorNotice className="mt-3">{error}</ErrorNotice>}
            <Button type="submit" variant="primary" size="lg" className="mt-4 w-full" loading={busy} disabled={!twinId || !hasSelection} leadingIcon={<Crosshair />}>
              {busy ? "Starting..." : "Run preflight and start"}
            </Button>
          </div>
        </Panel>
      </form>

      <Panel className="mt-6" aria-labelledby="runs-h">
        <PanelHeader id="runs-h" title="Runs" description={runs.length > 0 ? plural(runs.length, "run") : undefined} />
        {runs.length === 0 ? (
          <EmptyState compact icon={<History />} title="No runs yet" description="Runs you start appear here, including ones preflight refused." />
        ) : (
          <TableContainer>
            <Table>
              <THead>
                <TR>
                  <TH>Started</TH>
                  <TH>Scenario</TH>
                  <TH>Twin</TH>
                  <TH className="text-right">Tests</TH>
                  <TH>Outcomes</TH>
                  <TH>Status</TH>
                  <TH className="text-right">Provider</TH>
                </TR>
              </THead>
              <TBody>
                {runs.map((r) => (
                  <TR key={r.id} data-interactive="true" onClick={() => router.push(`/emulation/runs/${r.id}`)}>
                    <TD>
                      <Link href={`/emulation/runs/${r.id}`} className="text-fg hover:underline" onClick={(e) => e.stopPropagation()} title={formatDateTime(r.created_at)}>
                        {formatRelative(r.created_at)}
                      </Link>
                    </TD>
                    <TD className="text-muted">{r.scenario_id || "custom"}</TD>
                    <TD className="font-mono text-xs text-muted">{r.twin_id.slice(0, 8)}</TD>
                    <TD className="text-right tabular-nums text-muted">{r.test_guids.length}</TD>
                    <TD>
                      <OutcomeSummary executions={r.executions} />
                    </TD>
                    <TD>
                      <RunStatusPill status={r.status} />
                    </TD>
                    <TD className="text-right text-xs text-subtle">{r.provider}</TD>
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
