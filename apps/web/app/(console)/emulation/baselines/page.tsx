"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { ArrowLeft, FlaskConical, History, Layers } from "lucide-react";
import {
  Button,
  buttonVariants,
  Checkbox,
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
import { api, ApiError, baselinesApi, type AttackCatalog, type Baseline, type BaselineTemplates, type BaselineValidation, type EmulationRun, type Twin } from "@/lib/api";
import { FORMAT_LABEL } from "@/lib/baseline";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { announceWork } from "@/lib/background";
import { Page, PageHeader } from "@/components/page";
import { useCrumb, useShell } from "@/components/shell/shell-context";
import { AttackWarning } from "@/components/shell/authorised-notice";
import { BaselineSource } from "@/components/baseline/baseline-source";
import { BaselinePlan, BaselineStatusPill } from "@/components/baseline/baseline-plan";
import { VerdictPill } from "@/components/baseline/pills";
import { ReadyItem, Step } from "@/components/attack/flow";
import { Explain } from "@/components/explain";

export default function BaselinesPage() {
  const router = useRouter();
  const { me } = useShell();
  useCrumb("baselines", "Test a baseline");
  const canApprove = !!me?.approver && me.role !== "viewer";

  const [templates, setTemplates] = useState<BaselineTemplates | null>(null);
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [twins, setTwins] = useState<Twin[]>([]);
  const [baselines, setBaselines] = useState<Baseline[]>([]);
  const [validations, setValidations] = useState<BaselineValidation[]>([]);
  const [selected, setSelected] = useState<Baseline | null>(null);
  const [twinId, setTwinId] = useState("");
  const [scenarioIds, setScenarioIds] = useState<string[]>([]);
  // The attacks that proved earlier fixes on the twin's machine: a baseline
  // test always re-runs them. null while unknown.
  const [packFor, setPackFor] = useState<{ twin: string; guids: string[] } | null>(null);
  const pack = packFor && packFor.twin === twinId ? packFor.guids : null;
  const [acknowledged, setAcknowledged] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [startError, setStartError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [view, setView] = useState<"new" | "past">("new");

  useEffect(() => {
    Promise.all([baselinesApi.templates(), api.getAttackCatalog(), api.listTwins(), baselinesApi.list(), baselinesApi.listValidations()])
      .then(([t, c, tw, b, v]) => {
        setTemplates(t);
        setCatalog(c);
        const built = tw.twins.filter((x) => x.state === "ready" || x.state === "running" || x.state === "stopped");
        setTwins(built);
        if (built.length === 1) setTwinId(built[0]!.id);
        setBaselines(b.baselines);
        setValidations(v.validations);
        if (new URLSearchParams(window.location.search).get("view") === "past") setView("past");
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load baseline testing."));
  }, []);

  useEffect(() => {
    if (!twinId) return;
    let live = true;
    baselinesApi
      .regressionPack(twinId)
      .then((r) => live && setPackFor({ twin: twinId, guids: r.test_guids }))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [twinId]);

  function upsert(b: Baseline) {
    setSelected(b);
    setBaselines((list) => [b, ...list.filter((x) => x.id !== b.id)]);
  }

  async function start(e: FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setBusy(true);
    setStartError(null);
    try {
      const run = await baselinesApi.validate(selected.id, { twin_id: twinId, scenario_ids: scenarioIds, authorisation_acknowledged: acknowledged });
      announceWork();
      router.push(`/emulation/baselines/${run.id}`);
    } catch (err) {
      // A refused run is still recorded, with its reasons: show it.
      const refused = err instanceof ApiError ? (err.body as EmulationRun | undefined) : undefined;
      if (refused?.id) {
        router.push(`/emulation/baselines/${refused.id}`);
        return;
      }
      setStartError(err instanceof ApiError ? err.detail || err.message : "Could not start the test.");
      setBusy(false);
    }
  }

  if (!templates || !catalog) {
    return (
      <Page>
        {error ? (
          <ErrorNotice>{error}</ErrorNotice>
        ) : (
          <div role="status" aria-label="Loading baseline testing">
            <Skeleton className="mb-2 h-6 w-48" />
            <Skeleton className="mb-6 h-4 w-96" />
            <Skeleton className="h-96 rounded-lg" />
          </div>
        )}
      </Page>
    );
  }

  const runnable = !!selected && selected.status !== "pending_approval" && selected.items.length > 0;
  const scenarioTests = (catalog?.scenarios ?? []).filter((s) => scenarioIds.includes(s.id)).reduce((n, s) => n + s.test_guids.length, 0);
  // The server refuses a test with nothing to run: say so before it is pressed.
  const attacksChosen = (pack?.length ?? 0) + scenarioIds.length > 0;

  return (
    <Page wide>
      <PageHeader
        title="Test a baseline"
        description={
          <>
            Planning to roll out a set of settings? Apply them to a twin and attack it first. You get what changed, what got worse, and a go /
            no-go. Only the twin is ever changed.{" "}
            <Explain label="How a baseline test works" title="How a baseline test works">
              CyberDitto applies the baseline inside the twin, checks it again, then re-runs the attacks that proved your existing fixes plus
              any sets of attacks you add. It compares everything with the twin before the baseline, then puts the twin back as it was copied.
            </Explain>
          </>
        }
        actions={
          <Link href="/emulation" className={buttonVariants({ variant: "ghost", size: "md" })}>
            <ArrowLeft className="size-4" aria-hidden />
            Attack &amp; verify
          </Link>
        }
      />

      <Tabs value={view} onValueChange={(v) => setView(v as "new" | "past")}>
        <TabsList aria-label="Baseline views">
          <TabsTrigger value="new">
            <FlaskConical aria-hidden />
            New test
          </TabsTrigger>
          <TabsTrigger value="past">
            Past tests
            <span className="rounded-full bg-inset px-1.5 text-2xs tabular-nums text-subtle">{validations.length}</span>
          </TabsTrigger>
        </TabsList>

        <TabsContent value="new" className="pt-5">
          <AttackWarning className="mb-4" />
          <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_340px] xl:grid-cols-[minmax(0,1fr)_380px]">
            <div className="min-w-0 space-y-4">
              <BaselineSource templates={templates} onCreated={upsert} />

              {baselines.length > 0 && (
                <Step n={2} id="saved" title="Choose a baseline to test" description="Your proposed baselines. Pick one to review what it would change." done={!!selected}>
                  <ul aria-label="Proposed baselines" className="divide-y divide-line overflow-hidden rounded-md border border-line">
                    {baselines.map((b) => {
                      const on = selected?.id === b.id;
                      return (
                        <li key={b.id} className={cn("relative flex items-center gap-3 px-3 py-2.5 transition-colors", on ? "bg-accent-soft" : "hover:bg-hover")}>
                          <span aria-hidden className={cn("size-2 shrink-0 rounded-full", on ? "bg-accent" : "bg-line-strong")} />
                          <span className="min-w-0 flex-1">
                            <button
                              type="button"
                              aria-pressed={on}
                              onClick={() => setSelected(b)}
                              className="block max-w-full truncate text-left text-sm font-medium text-fg outline-none after:absolute after:inset-0 focus-visible:underline"
                            >
                              {b.name}
                            </button>
                            <span className="block truncate text-xs text-subtle">
                              {FORMAT_LABEL[b.format]} · {plural(b.items.length, "setting")} · proposed {formatRelative(b.created_at)}
                            </span>
                          </span>
                          <BaselineStatusPill status={b.status} />
                        </li>
                      );
                    })}
                  </ul>
                </Step>
              )}

              {selected && <BaselinePlan key={selected.id} baseline={selected} canApprove={canApprove} onApproved={upsert} />}
            </div>

            <Panel className="lg:sticky lg:top-16" aria-labelledby="test-h">
              <header className="border-b border-line px-4 py-3 sm:px-5">
                <h2 id="test-h" className="text-sm font-medium text-fg">
                  3 · Test it on a twin
                </h2>
                <p className="mt-0.5 text-xs text-subtle">An attack run with the same preflight, limits and kill switch.</p>
              </header>
              <form onSubmit={start} className="space-y-4 p-4 sm:p-5">
                {twins.length === 0 ? (
                  <EmptyState
                    compact
                    className="px-0 py-2"
                    icon={<Layers />}
                    title="No built twins"
                    description={
                      <Link href="/assets" className="underline underline-offset-2 hover:text-fg">
                        Build one from a machine&apos;s scan first.
                      </Link>
                    }
                  />
                ) : (
                  <Select value={twinId} onValueChange={setTwinId}>
                    <SelectTrigger aria-label="Twin to test on">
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

                <fieldset>
                  <legend className="text-xs text-subtle">
                    {!twinId
                      ? "Choose a twin to see which attacks always run. You can add more sets of attacks:"
                      : pack === null
                        ? "Checking which attacks proved earlier fixes on this machine..."
                        : pack.length > 0
                          ? `${plural(pack.length, "attack")} that proved earlier fixes on this machine always run. Add more sets of attacks (optional):`
                          : "No fix has been proven on this machine yet, so pick at least one set of attacks to run before and after the baseline:"}
                  </legend>
                  <div className="mt-2 max-h-44 space-y-1 overflow-y-auto pr-1">
                    {catalog.scenarios
                      .filter((s) => !s.id.endsWith("-broad"))
                      .map((s) => (
                        <label key={s.id} className="flex cursor-pointer items-center gap-2 rounded px-1 py-0.5 text-sm text-fg hover:bg-hover">
                          <Checkbox
                            checked={scenarioIds.includes(s.id)}
                            onCheckedChange={(v) => setScenarioIds((ids) => (v === true ? [...ids, s.id] : ids.filter((x) => x !== s.id)))}
                            aria-label={s.name}
                          />
                          <span className="min-w-0 flex-1 truncate">{s.name}</span>
                          <span className="text-xs tabular-nums text-subtle">{s.test_guids.length}</span>
                        </label>
                      ))}
                  </div>
                </fieldset>

                <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
                  <Checkbox checked={acknowledged} onCheckedChange={(v) => setAcknowledged(v === true)} className="mt-0.5" aria-label="I acknowledge the authorisation statement" />
                  <span>{catalog.authorisation_statement}</span>
                </label>

                <div>
                  <p className="text-xs font-medium text-muted">Before you start</p>
                  <ul aria-label="Before you start" className="mt-1">
                    <ReadyItem ok={!!selected} pending>
                      Baseline chosen
                    </ReadyItem>
                    <ReadyItem ok={runnable} pending>
                      Baseline ready{selected?.status === "pending_approval" && <span className="text-subtle"> · waiting for approval</span>}
                    </ReadyItem>
                    <ReadyItem ok={twinId !== ""} pending>
                      Twin chosen
                    </ReadyItem>
                    <ReadyItem ok={attacksChosen} pending>
                      Attacks to run{twinId && pack !== null && <span className="text-subtle"> · {plural(pack.length + scenarioTests, "test")}</span>}
                    </ReadyItem>
                    <ReadyItem ok={acknowledged} pending>
                      Authorisation acknowledged
                    </ReadyItem>
                  </ul>
                  <p className="mt-2 text-xs text-subtle">Only approvers can start it. When it ends the twin is put back as it was copied.</p>
                </div>

                {startError && <ErrorNotice>{startError}</ErrorNotice>}
                <Button type="submit" variant="primary" size="lg" className="w-full" loading={busy} disabled={!runnable || !twinId || !attacksChosen} leadingIcon={<FlaskConical />}>
                  {busy ? "Starting..." : "Test the baseline"}
                </Button>
              </form>
            </Panel>
          </div>
        </TabsContent>

        <TabsContent value="past" className="pt-5">
          <Panel aria-labelledby="results-h">
            <PanelHeader id="results-h" title="Baseline tests" description={validations.length ? `${plural(validations.length, "test")}, newest first` : undefined} />
            {validations.length === 0 ? (
              <EmptyState compact icon={<History />} title="No baseline tests yet" description="Tests you start appear here, including ones preflight refused." />
            ) : (
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Started</TH>
                      <TH>Baseline</TH>
                      <TH>Verdict</TH>
                      <TH>Summary</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {validations.map((v) => (
                      <TR key={v.run_id} data-interactive="true" onClick={() => router.push(`/emulation/baselines/${v.run_id}`)}>
                        <TD className="whitespace-nowrap">
                          <Link href={`/emulation/baselines/${v.run_id}`} className="text-fg hover:underline" onClick={(e) => e.stopPropagation()} title={formatDateTime(v.created_at)}>
                            {formatRelative(v.created_at)}
                          </Link>
                        </TD>
                        <TD className="text-muted">{v.baseline_name || v.baseline_id.slice(0, 8)}</TD>
                        <TD>
                          <VerdictPill verdict={v.report.verdict} />
                        </TD>
                        <TD className="max-w-md truncate text-xs text-subtle">{v.report.summary}</TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            )}
          </Panel>
        </TabsContent>
      </Tabs>
    </Page>
  );
}
