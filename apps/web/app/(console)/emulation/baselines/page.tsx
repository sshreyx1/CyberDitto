"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, type FormEvent } from "react";
import { Circle, CircleCheck, FlaskConical, History, Layers } from "lucide-react";
import {
  Button,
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

function Ready({ ok, children }: { ok: boolean; children: React.ReactNode }) {
  return (
    <li className="flex items-start gap-2 py-1.5 text-sm">
      {ok ? <CircleCheck className="mt-0.5 size-4 shrink-0 text-blocked" aria-hidden /> : <Circle className="mt-0.5 size-4 shrink-0 text-faint" aria-hidden />}
      <span className={ok ? "text-fg" : "text-muted"}>
        {children}
        <span className="sr-only">{ok ? " (done)" : " (not yet)"}</span>
      </span>
    </li>
  );
}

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
  const [acknowledged, setAcknowledged] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [startError, setStartError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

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
      })
      .catch((err) => setError(err instanceof ApiError ? err.message : "Could not load baseline testing."));
  }, []);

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

  return (
    <Page wide>
      <PageHeader
        title="Test a baseline"
        description={
          <>
            Before rolling a new baseline out, apply it to a twin and attack it. CyberDitto applies the baseline inside the twin, checks it
            again, re-runs the attacks that proved your existing fixes plus any scenario you choose, and tells you what changed, what got
            worse, and whether it is safe to roll out. Only the twin is ever changed.
          </>
        }
        actions={
          <Link href="/emulation" className="text-sm text-muted underline underline-offset-2 hover:text-fg">
            Back to Attack &amp; verify
          </Link>
        }
      />

      <AttackWarning className="mb-4" />

      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_340px]">
        <div className="space-y-4">
          <BaselineSource templates={templates} onCreated={upsert} />

          {baselines.length > 0 && (
            <Panel aria-labelledby="saved-h">
              <PanelHeader id="saved-h" title="Proposed baselines" description="Pick one to review it and test it." />
              <TableContainer>
                <Table>
                  <THead>
                    <TR>
                      <TH>Name</TH>
                      <TH>Source</TH>
                      <TH className="text-right">Settings</TH>
                      <TH>Status</TH>
                      <TH>Proposed</TH>
                    </TR>
                  </THead>
                  <TBody>
                    {baselines.map((b) => (
                      <TR key={b.id} data-interactive="true" aria-selected={selected?.id === b.id} className={cn(selected?.id === b.id && "bg-active")} onClick={() => setSelected(b)}>
                        <TD>
                          <button type="button" className="text-left text-fg hover:underline" onClick={(e) => (e.stopPropagation(), setSelected(b))}>
                            {b.name}
                          </button>
                        </TD>
                        <TD className="text-xs text-muted">{FORMAT_LABEL[b.format]}</TD>
                        <TD className="text-right tabular-nums text-muted">{b.items.length}</TD>
                        <TD>
                          <BaselineStatusPill status={b.status} />
                        </TD>
                        <TD className="text-xs text-subtle" title={formatDateTime(b.created_at)}>
                          {formatRelative(b.created_at)}
                        </TD>
                      </TR>
                    ))}
                  </TBody>
                </Table>
              </TableContainer>
            </Panel>
          )}

          {selected && <BaselinePlan key={selected.id} baseline={selected} canApprove={canApprove} onApproved={upsert} />}
        </div>

        <Panel className="lg:sticky lg:top-16" aria-labelledby="test-h">
          <PanelHeader id="test-h" title="3 · Test it on a twin" />
          <form onSubmit={start} className="space-y-3 p-4">
            {twins.length === 0 ? (
              <EmptyState
                compact
                className="px-0 py-2"
                icon={<Layers />}
                title="No built twins"
                description={
                  <Link href="/assets" className="underline underline-offset-2 hover:text-fg">
                    Build one from an asset&apos;s snapshot first.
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
                    <SelectItem key={t.id} value={t.id} description={`${t.provider} · ${t.state} · twin ${t.id.slice(0, 8)}`}>
                      {t.name || t.id.slice(0, 8)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}

            <fieldset>
              <legend className="text-xs text-subtle">
                The attacks that proved your fixes on this twin&apos;s snapshot always run. Add scenarios to test more:
              </legend>
              <div className="mt-2 max-h-48 space-y-1 overflow-y-auto">
                {catalog.scenarios
                  .filter((s) => !s.id.endsWith("-broad"))
                  .map((s) => (
                    <label key={s.id} className="flex cursor-pointer items-center gap-2 text-sm text-fg">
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

            <ul aria-label="Before you start">
              <Ready ok={!!selected}>Baseline chosen</Ready>
              <Ready ok={runnable}>Baseline ready{selected?.status === "pending_approval" && <span className="text-subtle"> · waiting for approval</span>}</Ready>
              <Ready ok={twinId !== ""}>Twin selected</Ready>
              <Ready ok={acknowledged}>Authorisation acknowledged</Ready>
            </ul>

            <label className="flex cursor-pointer items-start gap-2.5 rounded-md border border-line bg-inset p-3 text-sm text-fg">
              <Checkbox checked={acknowledged} onCheckedChange={(v) => setAcknowledged(v === true)} className="mt-0.5" aria-label="I acknowledge the authorisation statement" />
              <span>{catalog.authorisation_statement}</span>
            </label>
            <p className="text-xs text-subtle">
              The test is an attack run with the same preflight, limits and kill switch. Only approvers can start it. When it ends the twin is
              put back as it was copied.
            </p>
            {startError && <ErrorNotice>{startError}</ErrorNotice>}
            <Button type="submit" variant="primary" size="lg" className="w-full" loading={busy} disabled={!runnable || !twinId} leadingIcon={<FlaskConical />}>
              {busy ? "Starting..." : "Test the baseline"}
            </Button>
          </form>
        </Panel>
      </div>

      <Panel className="mt-6" aria-labelledby="results-h">
        <PanelHeader id="results-h" title="Baseline tests" description={validations.length ? plural(validations.length, "test") : undefined} />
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
                {validations.map((v) => {
                  return (
                    <TR key={v.run_id} data-interactive="true" onClick={() => router.push(`/emulation/baselines/${v.run_id}`)}>
                      <TD>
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
