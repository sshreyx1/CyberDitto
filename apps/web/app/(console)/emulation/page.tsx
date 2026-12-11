"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { Fragment, useEffect, useMemo, useState, type FormEvent } from "react";
import { ArrowRight, ChevronRight, Crosshair, FlaskConical, Layers, ListChecks, Route, ShieldAlert, ShieldCheck, ShieldX } from "lucide-react";
import {
  Badge,
  Button,
  Checkbox,
  CodeBlock,
  cn,
  EmptyState,
  ErrorNotice,
  Panel,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  StatusPill,
  Table,
  TableContainer,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@cyberditto/ui";
import { api, ApiError, type AttackCatalog, type CatalogTest, type EmulationRun, type Twin } from "@/lib/api";
import { plural } from "@/lib/format";
import { Page, PageHeader } from "@/components/page";
import { AttackWarning } from "@/components/shell/authorised-notice";
import { announceWork } from "@/lib/background";
import { PickedTests } from "@/components/picked-tests";
import { ChoiceCard, ReadyItem, Step, SummaryRow } from "@/components/attack/flow";
import { RunHistory } from "@/components/attack/run-history";
import { Explain } from "@/components/explain";

/** What the person wants to find out. Each maps to one way of starting a run. */
type Mode = "attacks" | "chain" | "picked";

const MODE_TEXT: Record<Mode, { title: string; body: string }> = {
  attacks: {
    title: "Test my defences",
    body: "Run a set of related attacks and see which ones were blocked, detected or missed.",
  },
  chain: {
    title: "Follow an attack chain",
    body: "Run a multi-step intrusion in order, the way a real attacker works, and see where it is stopped.",
  },
  picked: {
    title: "Run picked tests",
    body: "Run the tests chosen on another page, such as a threat group or a run's suggestions.",
  },
};

export default function EmulationPage() {
  const router = useRouter();
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [twins, setTwins] = useState<Twin[]>([]);
  const [runs, setRuns] = useState<EmulationRun[]>([]);
  const [view, setView] = useState<"new" | "history">("new");
  const [mode, setMode] = useState<Mode>("attacks");
  const [twinId, setTwinId] = useState("");
  // Several scenarios can run as one run, up to the per-run test limit.
  const [scenarioIds, setScenarioIds] = useState<string[]>([]);
  const [campaignId, setCampaignId] = useState("");
  // Tests preselected by a threat group or a run's "Tests to run next".
  const [pickedGuids, setPickedGuids] = useState<string[]>([]);
  const [pickSource, setPickSource] = useState<string | null>(null);
  const [acknowledged, setAcknowledged] = useState(false);
  const [verifyFixes, setVerifyFixes] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [openTest, setOpenTest] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([api.getAttackCatalog(), api.listTwins(), api.listRuns()])
      .then(([c, t, r]) => {
        setCatalog(c);
        const built = t.twins.filter((x) => x.state === "ready" || x.state === "running" || x.state === "stopped");
        setTwins(built);
        setRuns(r.runs);
        // Links from elsewhere preselect: ?twin= (Home, a machine), ?scenario=&verify=1
        // (a run's "Re-test with these fixes"), ?tests=&source= (a threat group or
        // a run's suggestions), ?mode=chain&campaign=, and ?view=history.
        const q = new URLSearchParams(window.location.search);
        const wanted = q.get("twin");
        const pick = built.find((x) => x.id === wanted) ?? (built.length === 1 ? built[0] : undefined);
        if (pick) setTwinId(pick.id);
        const asked = (q.get("scenario") ?? "").split(",").filter((id) => c.scenarios.some((s) => s.id === id));
        const picked = [...new Set((q.get("tests") ?? "").split(","))].filter((g) => c.tests.some((t) => t.guid === g));
        const campaign = c.campaigns?.find((x) => x.id === q.get("campaign"));
        setPickedGuids(picked);
        setPickSource(q.get("source"));
        if (picked.length > 0) {
          setMode("picked");
          setScenarioIds([]);
        } else if (campaign || (q.get("mode") === "chain" && (c.campaigns?.length ?? 0) > 0)) {
          setMode("chain");
          setCampaignId(campaign?.id ?? "");
        } else {
          setScenarioIds(asked.length ? asked : c.scenarios[0] ? [c.scenarios[0].id] : []);
        }
        if (q.get("verify") === "1") setVerifyFixes(true);
        if (q.get("view") === "history") setView("history");
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load emulation data."));
  }, []);

  const campaign = useMemo(() => catalog?.campaigns?.find((c) => c.id === campaignId), [catalog, campaignId]);
  const findTest = (g: string) => catalog?.tests.find((t) => t.guid === g);

  // What will actually run, for the chosen mode.
  const activeTests: CatalogTest[] = useMemo(() => {
    if (!catalog) return [];
    if (mode === "chain") return campaign ? campaign.steps.map((s) => catalog.tests.find((t) => t.guid === s.test_guid)).filter((t) => !!t) : [];
    const guids = [...new Set(mode === "picked" ? pickedGuids : scenarioIds.flatMap((id) => catalog.scenarios.find((s) => s.id === id)?.test_guids ?? []))];
    return guids.map((g) => catalog.tests.find((t) => t.guid === g)).filter((t) => !!t);
  }, [catalog, mode, campaign, scenarioIds, pickedGuids]);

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

  const pickDepth = (baseId: string, broadId: string, broad: boolean) =>
    setScenarioIds((ids) => [...ids.filter((x) => x !== baseId && x !== broadId), broad ? broadId : baseId]);

  async function onStart(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const pick =
        mode === "chain"
          ? { campaign_id: campaignId }
          : mode === "picked"
            ? { test_guids: pickedGuids }
            : scenarioIds.length === 1
            ? { scenario_id: scenarioIds[0] }
            : scenarioIds.length > 1
              ? { scenario_ids: scenarioIds }
              : {};
      const run = await api.startRun({ twin_id: twinId, ...pick, authorisation_acknowledged: acknowledged, verify_fixes: verifyFixes });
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
            <div className="grid gap-4 lg:grid-cols-[1fr_340px]">
              <Skeleton className="h-96 rounded-lg" />
              <Skeleton className="h-64 rounded-lg" />
            </div>
          </div>
        )}
      </Page>
    );
  }

  const hasCampaigns = (catalog.campaigns?.length ?? 0) > 0;
  const modes: Mode[] = ["attacks", ...(hasCampaigns ? (["chain"] as const) : []), ...(pickedGuids.length > 0 || mode === "picked" ? (["picked"] as const) : [])];
  const max = catalog.limits.max_tests_per_run;
  const withinLimits = activeTests.length > 0 && activeTests.length <= max;
  const intrusive = activeTests.filter((t) => t.risk_tier === "intrusive").length;
  const safeTiers = activeTests.length > 0 && activeTests.every((t) => t.risk_tier === "benign" || t.risk_tier === "intrusive");
  const twin = twins.find((t) => t.id === twinId);
  const chosen =
    mode === "chain"
      ? (campaign?.name ?? "")
      : [
          ...(mode === "picked" ? [plural(pickedGuids.length, "picked test")] : scenarioIds.map((id) => catalog.scenarios.find((x) => x.id === id)?.name ?? id)),
        ].join(", ");
  const canStart = twinId !== "" && activeTests.length > 0;

  return (
    <Page wide>
      <PageHeader
        title="Attack & verify"
        meta={
          catalog.verified ? (
            <StatusPill tone="blocked" icon={<ShieldCheck />} label="Catalog verified" />
          ) : (
            <StatusPill tone="danger" icon={<ShieldX />} label="Catalog not verified" />
          )
        }
        description={
          <>
            Attack a twin with real attacker techniques, then prove which fixes work by running the same attacks again. Only the twin is ever
            attacked.{" "}
            <Explain label="Where the attacks come from" title="Where the attacks come from">
              Every attack is a reviewed Atomic Red Team test, pinned to{" "}
              <span className="font-mono">
                {catalog.repository}@{catalog.commit.slice(0, 12)}
              </span>{" "}
              ({catalog.commit_date}, {catalog.license}). Nothing outside that list can run, and destructive tests are never offered.
            </Explain>
          </>
        }
      />

      {!catalog.verified && (
        <ErrorNotice className="mb-4" title="Catalog NOT verified — every run will be refused">
          {catalog.verification_detail}
        </ErrorNotice>
      )}

      <Tabs value={view} onValueChange={(v) => setView(v as "new" | "history")}>
        <TabsList aria-label="Attack & verify views">
          <TabsTrigger value="new">
            <Crosshair aria-hidden />
            New run
          </TabsTrigger>
          <TabsTrigger value="history">
            Run history
            <span className="rounded-full bg-inset px-1.5 text-2xs tabular-nums text-subtle">{runs.length}</span>
          </TabsTrigger>
        </TabsList>

        <TabsContent value="new" className="pt-5">
          <AttackWarning className="mb-4" />
          <form onSubmit={onStart} className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_340px] xl:grid-cols-[minmax(0,1fr)_380px]">
            <div className="min-w-0 space-y-4">
              <Step n={1} id="mode" title="What do you want to find out?" description="Pick one. You can run the others afterwards." done>
                <div role="radiogroup" aria-label="Run type" className={cn("grid gap-2", modes.length >= 3 ? "md:grid-cols-3" : "sm:grid-cols-2")}>
                  {modes.map((m) => (
                    <ChoiceCard
                      key={m}
                      role="radio"
                      checked={mode === m}
                      onSelect={() => setMode(m)}
                      icon={m === "attacks" ? <Crosshair /> : m === "chain" ? <Route /> : <ListChecks />}
                      title={MODE_TEXT[m].title}
                      badge={
                        m === "attacks" ? (
                          <Badge size="sm" tone="outline">
                            Start here
                          </Badge>
                        ) : undefined
                      }
                    >
                      {MODE_TEXT[m].body}
                    </ChoiceCard>
                  ))}
                </div>
                <Link
                  href="/emulation/baselines"
                  className="group mt-2 flex items-center gap-3 rounded-lg border border-dashed border-line-strong px-3.5 py-3 text-left outline-none transition-colors hover:border-accent/60 hover:bg-hover focus-visible:ring-2 focus-visible:ring-primary"
                >
                  <span aria-hidden className="inline-flex size-8 shrink-0 items-center justify-center rounded-md border border-line text-subtle group-hover:text-fg">
                    <FlaskConical className="size-4" />
                  </span>
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium text-fg">Test a baseline</span>
                    <span className="block text-xs text-subtle">Planning to roll out a set of settings? Try them on a twin first and get a go / no-go.</span>
                  </span>
                  <ArrowRight aria-hidden className="size-4 text-faint transition-transform group-hover:translate-x-0.5 group-hover:text-fg" />
                </Link>
              </Step>

              <Step n={2} id="twin" title="Choose the twin" description="The lab copy of a machine to attack. Built twins only." done={twinId !== ""}>
                {twins.length === 0 ? (
                  <EmptyState
                    compact
                    className="px-0 py-2"
                    icon={<Layers />}
                    title="No built twins"
                    description={
                      <>
                        <Link href="/assets" className="underline underline-offset-2 hover:text-fg">
                          Build one from a machine&apos;s scan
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
                        <SelectItem key={t.id} value={t.id} description={`${t.state} · ${t.provider} · twin ${t.id.slice(0, 8)}`}>
                          {t.name || t.id.slice(0, 8)}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                )}
              </Step>

              {mode === "attacks" && (
                <Step
                  n={3}
                  id="scenario"
                  title="Choose the attacks"
                  description={`Pick one or more sets. They run together as one run, up to ${max} tests.`}
                  done={scenarioIds.length > 0}
                  actions={
                    <Explain label="Focused or broad" title="Focused or broad">
                      Focused runs the few tests that matter most for those techniques. Broad runs every eligible test for them, so it takes
                      longer but finds more variants.
                    </Explain>
                  }
                >
                  <div role="group" aria-label="Scenarios" className="grid gap-2 sm:grid-cols-2 2xl:grid-cols-3">
                    {groups.map(({ base, broad }) => {
                      const broadOn = !!broad && scenarioIds.includes(broad.id);
                      const s = broadOn && broad ? broad : base;
                      const selected = scenarioIds.includes(base.id) || broadOn;
                      return (
                        <ChoiceCard
                          key={base.id}
                          role="checkbox"
                          checked={selected}
                          onSelect={() =>
                            setScenarioIds((ids) => (selected ? ids.filter((x) => x !== base.id && x !== broad?.id) : [...ids, s.id]))
                          }
                          title={base.name}
                          meta={plural(s.test_guids.length, "test")}
                          footer={
                            broad ? (
                              <div role="radiogroup" aria-label={`${base.name} depth`} className="grid grid-cols-2 rounded-md border border-line bg-bg p-0.5 text-xs">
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
                            ) : undefined
                          }
                        >
                          <span className="line-clamp-2">{s.description}</span>
                        </ChoiceCard>
                      );
                    })}
                  </div>
                </Step>
              )}

              {mode === "chain" && (
                <Step
                  n={3}
                  id="campaign"
                  title="Choose the attack chain"
                  description="Each step uses what an earlier step produced, such as a file it saved or an account it made, so the chain only goes on while every step gets through. The run page shows the path and where it broke."
                  done={campaignId !== ""}
                >
                  <div role="radiogroup" aria-label="Kill-chain campaigns" className="grid gap-2 xl:grid-cols-2 2xl:grid-cols-3">
                    {catalog.campaigns!.map((c) => {
                      const tactics = [...new Set(c.steps.map((s) => s.tactic))];
                      return (
                        <ChoiceCard
                          key={c.id}
                          role="radio"
                          checked={campaignId === c.id}
                          onSelect={() => setCampaignId(c.id)}
                          title={c.name}
                          meta={plural(c.steps.length, "step")}
                          footer={
                            <span className="flex flex-wrap items-center gap-1 text-2xs text-muted">
                              {tactics.map((t, i) => (
                                <Fragment key={t}>
                                  {i > 0 && <ChevronRight aria-hidden className="size-3 text-faint" />}
                                  <span className="rounded border border-line bg-bg px-1.5 py-0.5 uppercase tracking-wide">{t}</span>
                                </Fragment>
                              ))}
                            </span>
                          }
                        >
                          <span className="line-clamp-3">{c.description}</span>
                        </ChoiceCard>
                      );
                    })}
                  </div>
                </Step>
              )}

              {mode === "picked" && (
                <PickedTests
                  tests={pickedGuids.map(findTest).filter((t) => !!t)}
                  source={pickSource}
                  onRemove={(g) => setPickedGuids((ids) => ids.filter((x) => x !== g))}
                  onClear={() => setPickedGuids([])}
                />
              )}

              {activeTests.length > 0 && (
                <Panel aria-labelledby="tests-h">
                  <details open={mode === "chain"} className="group/tests">
                    <summary className="flex cursor-pointer list-none items-center justify-between gap-3 px-4 py-3 outline-none focus-visible:ring-2 focus-visible:ring-primary sm:px-5 [&::-webkit-details-marker]:hidden">
                      <span>
                        <span id="tests-h" className="block text-sm font-medium text-fg">
                          {mode === "chain" ? "The steps, in order" : "What will run"}
                        </span>
                        <span className="block text-xs text-subtle">
                          {plural(activeTests.length, mode === "chain" ? "step" : "test")}
                          {intrusive > 0 && <> · {intrusive} intrusive</>}. Open a row to see the exact command.
                        </span>
                      </span>
                      <ChevronRight aria-hidden className="size-4 text-subtle transition-transform group-open/tests:rotate-90" />
                    </summary>
                    <TableContainer className="border-t border-line">
                      <Table>
                        <THead>
                          <TR>
                            <TH className="w-8">
                              <span className="sr-only">Expand</span>
                            </TH>
                            <TH>{mode === "chain" ? "Step · Technique" : "Technique"}</TH>
                            <TH>Test</TH>
                            <TH>Tier</TH>
                            <TH>Admin</TH>
                          </TR>
                        </THead>
                        <TBody>
                          {activeTests.map((t, idx) => {
                            const open = openTest === `${idx}:${t.guid}`;
                            return (
                              <Fragment key={`${idx}:${t.guid}`}>
                                <TR data-interactive="true" onClick={() => setOpenTest(open ? null : `${idx}:${t.guid}`)}>
                                  <TD>
                                    <button
                                      type="button"
                                      aria-expanded={open}
                                      aria-label={`${open ? "Hide" : "Show"} command for ${t.name}`}
                                      onClick={(e) => {
                                        e.stopPropagation();
                                        setOpenTest(open ? null : `${idx}:${t.guid}`);
                                      }}
                                      className="inline-flex size-5 items-center justify-center rounded text-subtle hover:text-fg"
                                    >
                                      <ChevronRight className={cn("size-3.5 transition-transform duration-100", open && "rotate-90")} aria-hidden />
                                    </button>
                                  </TD>
                                  <TD>
                                    <span className="font-mono text-xs text-muted">
                                      {mode === "chain" && <span className="mr-1 text-faint">{idx + 1}.</span>}
                                      {t.technique_id}
                                    </span>
                                    <span className="block text-xs text-subtle">
                                      {mode === "chain" && campaign ? `${campaign.steps[idx]?.tactic} · ` : ""}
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
                  </details>
                </Panel>
              )}
            </div>

            <Panel className="lg:sticky lg:top-16" aria-labelledby="preflight-h">
              <header className="border-b border-line px-4 py-3 sm:px-5">
                <h2 id="preflight-h" className="text-sm font-medium text-fg">
                  {mode === "picked" ? 3 : 4} · Review and start
                </h2>
                <p className="mt-0.5 text-xs text-subtle">Checked again by the server before anything runs.</p>
              </header>
              <div className="space-y-4 p-4 sm:p-5">
                <dl className="divide-y divide-line rounded-md border border-line px-3">
                  <SummaryRow label="Twin">{twin ? twin.name || twin.id.slice(0, 8) : <span className="text-faint">not chosen</span>}</SummaryRow>
                  <SummaryRow label={mode === "chain" ? "Chain" : "Attacks"}>{chosen || <span className="text-faint">none yet</span>}</SummaryRow>
                  <SummaryRow label={mode === "chain" ? "Steps" : "Tests"}>
                    <span className={cn("tabular-nums", activeTests.length > max && "text-missed")}>
                      {activeTests.length} of max {max}
                    </span>
                  </SummaryRow>
                  <SummaryRow label="Time limit">{Math.round(catalog.limits.max_run_seconds / 60)} min</SummaryRow>
                </dl>

                <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-accent/30 bg-accent-soft p-3 text-sm text-fg">
                  <Checkbox checked={verifyFixes} onCheckedChange={(v) => setVerifyFixes(v === true)} className="mt-0.5" aria-label="Prove the fixes" />
                  <span>
                    <span className="font-medium">Prove the fixes</span>
                    <span className="block text-xs text-subtle">
                      After the attacks, apply the reviewed fixes inside the twin and run the same attacks again. Takes longer; shows before
                      and after.
                    </span>
                  </span>
                </label>

                <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
                  <Checkbox
                    checked={acknowledged}
                    onCheckedChange={(v) => setAcknowledged(v === true)}
                    className="mt-0.5"
                    aria-label="I acknowledge the authorisation statement"
                  />
                  <span>{catalog.authorisation_statement}</span>
                </label>

                <div>
                  <p className="flex items-center gap-1 text-xs font-medium text-muted">
                    Before you start
                    <Explain label="What preflight checks" title="What preflight checks">
                      The server checks the twin is built and isolated from every network, the catalog is verified, every test is from the
                      catalog and none is destructive, the run is within limits ({max} tests, {Math.round(catalog.limits.max_run_seconds / 60)}{" "}
                      min), and you are an approver who acknowledged the statement. If the twin is switched off it is started first, which can
                      take a few minutes. A refused run is still recorded, with the reason.
                    </Explain>
                  </p>
                  <ul aria-label="Before you start" className="mt-1">
                    <ReadyItem ok={twinId !== ""} pending>
                      Twin chosen
                    </ReadyItem>
                    <ReadyItem ok={catalog.verified}>Catalog verified</ReadyItem>
                    <ReadyItem ok={withinLimits} pending={activeTests.length === 0}>
                      Within the limit of {max} {mode === "chain" ? "steps" : "tests"}
                      {activeTests.length > max && <span className="block text-xs text-subtle">Too many for one run: drop a set and run it next.</span>}
                    </ReadyItem>
                    <ReadyItem ok={safeTiers} pending={activeTests.length === 0}>
                      No destructive tests
                    </ReadyItem>
                    <ReadyItem ok={acknowledged} pending>
                      Authorisation acknowledged
                    </ReadyItem>
                  </ul>
                </div>

                {error && <ErrorNotice>{error}</ErrorNotice>}
                <Button type="submit" variant="primary" size="lg" className="w-full" loading={busy} disabled={!canStart} leadingIcon={<Crosshair />}>
                  {busy ? "Starting..." : "Run preflight and start"}
                </Button>
              </div>
            </Panel>
          </form>
        </TabsContent>

        <TabsContent value="history" className="pt-5">
          <RunHistory runs={runs} twins={twins} catalog={catalog} />
        </TabsContent>
      </Tabs>
    </Page>
  );
}
