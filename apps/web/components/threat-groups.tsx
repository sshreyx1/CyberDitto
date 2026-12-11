"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { ArrowLeft, ArrowRight, ChevronRight, CircleDashed, ExternalLink, Info, Search, Users } from "lucide-react";
import {
  Badge,
  Button,
  Callout,
  EmptyState,
  ErrorNotice,
  Input,
  NativeSelect,
  Panel,
  PanelHeader,
  Skeleton,
  Table,
  TableContainer,
  TBody,
  TD,
  TH,
  THead,
  TR,
  cn,
  type BadgeTone,
} from "@cyberditto/ui";
import { api, type AttackCatalog, type Asset, type EmulationRun } from "@/lib/api";
import { OUTCOME } from "@/lib/status";
import { plural } from "@/lib/format";
import {
  ATTACK_RELEASE,
  GROUP_TACTICS,
  GROUPS,
  groupById,
  groupCoverage,
  percent,
  pickGroupTests,
  preselectHref,
  weakestOutcomes,
  type GroupCoverage,
  type TechniqueCoverage,
} from "@/lib/threat-groups";
import { Explain } from "@/components/explain";

type Sort = "testable" | "tested" | "name";

/** Catalog, runs and the machine each run's twin was copied from. */
function useScope() {
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [runs, setRuns] = useState<EmulationRun[] | null>(null);
  const [machines, setMachines] = useState<Asset[]>([]);
  const [twinAsset, setTwinAsset] = useState<Map<string, string>>(() => new Map());
  const [errors, setErrors] = useState<string[]>([]);
  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([api.getAttackCatalog(), api.listRuns(), api.listTwins(), api.listAssets()]).then(async ([c, r, t, m]) => {
      if (cancelled) return;
      const errs: string[] = [];
      if (c.status === "fulfilled") setCatalog(c.value);
      else errs.push("Catalog could not be loaded");
      setRuns(r.status === "fulfilled" ? r.value.runs : []);
      if (r.status !== "fulfilled") errs.push("Runs could not be loaded");
      setErrors(errs);
      if (m.status !== "fulfilled" || t.status !== "fulfilled") return;
      setMachines(m.value.assets);
      const lists = await Promise.allSettled(m.value.assets.map((a) => api.listSnapshots(a.id).then((x) => ({ id: a.id, snaps: x.snapshots }))));
      if (cancelled) return;
      const snapAsset = new Map<string, string>();
      for (const l of lists) if (l.status === "fulfilled") for (const s of l.value.snaps) snapAsset.set(s.id, l.value.id);
      setTwinAsset(new Map(t.value.twins.map((tw) => [tw.id, snapAsset.get(tw.snapshot_id) ?? ""])));
    });
    return () => {
      cancelled = true;
    };
  }, []);
  return { catalog, runs, machines, twinAsset, errors };
}

const COUNT_KEYS = ["blocked", "detected", "logged", "missed"] as const;
const BAR: Record<(typeof COUNT_KEYS)[number], string> = { blocked: "bg-blocked", detected: "bg-detected", logged: "bg-logged", missed: "bg-missed" };

function Meter({ value, of, tone = "bg-fg", label }: { value: number; of: number; tone?: string; label: string }) {
  const p = percent(value, of);
  return (
    <span className="flex min-w-[7.5rem] items-center gap-2">
      <span className="h-1.5 w-16 overflow-hidden rounded-full bg-line" role="presentation">
        <span className={cn("block h-full rounded-full", tone)} style={{ width: `${p}%` }} />
      </span>
      <span className="font-mono text-xs tabular-nums text-fg">
        {p}%<span className="sr-only"> {label}</span>
        <span className="ml-1 text-2xs text-faint">
          {value}/{of}
        </span>
      </span>
    </span>
  );
}

function OutcomeCounts({ cov }: { cov: GroupCoverage }) {
  if (cov.tested === 0) return <span className="text-xs text-faint">No results yet</span>;
  return (
    <ul className="flex flex-wrap gap-x-2.5 gap-y-1" aria-label="Techniques by weakest result">
      {COUNT_KEYS.map((k) =>
        cov.counts[k] > 0 ? (
          <li key={k} className="inline-flex items-center gap-1 text-xs text-muted">
            <span aria-hidden className={cn("size-2 rounded-full", BAR[k])} />
            <span className="tabular-nums text-fg">{cov.counts[k]}</span> {OUTCOME[k].label.toLowerCase()}
          </li>
        ) : null,
      )}
    </ul>
  );
}

function OverlapNotice() {
  return (
    <Callout icon={<Info />} tone="caution" className="mb-4">
      <span className="font-medium text-fg">Technique overlap, not an emulation of this group:</span> atomic tests are not the group&apos;s real
      tools. A high figure means the catalog can exercise many of the techniques MITRE has seen the group use, each in a generic way. It does not
      mean the machine would stop this group, whose own tools, timing and tradecraft differ.
    </Callout>
  );
}

function Attribution() {
  return (
    <p className="mt-4 text-2xs leading-4 text-faint">
      Groups and their techniques: MITRE ATT&amp;CK® Enterprise v{ATTACK_RELEASE.version} (
      <span className="font-mono">{ATTACK_RELEASE.tag}</span>, SHA-256 <span className="font-mono">{ATTACK_RELEASE.sha256.slice(0, 12)}…</span>), direct
      &ldquo;uses&rdquo; relationships only. © The MITRE Corporation. This work is reproduced and distributed with the permission of The MITRE
      Corporation (
      <a href={ATTACK_RELEASE.terms} target="_blank" rel="noreferrer noopener" className="underline underline-offset-2 hover:text-fg">
        terms of use
      </a>
      ).
    </p>
  );
}

function GroupList({ coverage, machineLabel, onOpen }: { coverage: GroupCoverage[]; machineLabel: string; onOpen: (id: string) => void }) {
  const [query, setQuery] = useState("");
  const [sort, setSort] = useState<Sort>("testable");
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    const list = q
      ? coverage.filter((c) => [c.group.id, c.group.name, ...c.group.aliases].some((s) => s.toLowerCase().includes(q)))
      : coverage;
    return [...list].sort((a, b) =>
      sort === "name"
        ? a.group.name.localeCompare(b.group.name)
        : sort === "tested"
          ? percent(b.tested, b.total) - percent(a.tested, a.total) || b.tested - a.tested || a.group.name.localeCompare(b.group.name)
          : percent(b.testable, b.total) - percent(a.testable, a.total) || b.testable - a.testable || a.group.name.localeCompare(b.group.name),
    );
  }, [coverage, query, sort]);

  return (
    <Panel aria-labelledby="groups-h">
      <PanelHeader
        id="groups-h"
        title={`${plural(coverage.length, "group")}`}
        description="Pick a group to see its techniques on the ATT&CK matrix and run the matching catalog tests."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <label className="relative">
              <span className="sr-only">Search groups</span>
              <Search aria-hidden className="pointer-events-none absolute left-2 top-1/2 size-3.5 -translate-y-1/2 text-faint" />
              <Input value={query} onChange={(e) => setQuery(e.target.value)} placeholder="Name, alias or G-ID" className="h-8 w-52 pl-7 text-sm" />
            </label>
            <label className="flex items-center gap-2 text-xs text-muted">
              Sort
              <NativeSelect value={sort} onChange={(e) => setSort(e.target.value as Sort)} className="h-8 w-44 text-sm">
                <option value="testable">Catalog can test</option>
                <option value="tested">Tested on twins</option>
                <option value="name">Name</option>
              </NativeSelect>
            </label>
          </div>
        }
      />
      {shown.length === 0 ? (
        <EmptyState compact icon={<Users />} title="No group matches" description="Try another name, alias or ATT&CK group ID." />
      ) : (
        <TableContainer>
          <Table>
            <THead>
              <TR>
                <TH>Group</TH>
                <TH className="text-right">Techniques</TH>
                <TH>
                  Catalog can test{" "}
                  <Explain label="What Catalog can test means" title="Catalog can test">
                    The share of the techniques MITRE lists for the group that at least one test in CyberDitto&apos;s pinned catalog exercises (the
                    same technique, or a sub-technique of it). Techniques the catalog has no test for can&apos;t be checked here at all.
                  </Explain>
                </TH>
                <TH>
                  Tested on {machineLabel}
                  {"'s twins "}
                  <Explain label="What Tested on twins means" title="Tested on twins">
                    The share of the group&apos;s techniques with a clear result (blocked, detected, logged or missed) from a run on the twins, before
                    any fix. Tests that errored, were skipped or never ran don&apos;t count.
                  </Explain>
                </TH>
                <TH>
                  Results{" "}
                  <Explain label="What Results means" title="Results per technique">
                    Each tested technique counts once, by its weakest result: if one test was blocked and another missed, the technique got
                    through, because one working variant is enough for an attacker.
                  </Explain>
                </TH>
                <TH className="w-8">
                  <span className="sr-only">Open</span>
                </TH>
              </TR>
            </THead>
            <TBody>
              {shown.map((c) => (
                <TR key={c.group.id} data-interactive="true" onClick={() => onOpen(c.group.id)}>
                  <TD>
                    <button
                      type="button"
                      onClick={(e) => {
                        e.stopPropagation();
                        onOpen(c.group.id);
                      }}
                      className="text-left text-sm font-medium text-fg hover:underline"
                    >
                      {c.group.name}
                    </button>
                    <span className="block text-2xs text-subtle">
                      <span className="font-mono">{c.group.id}</span>
                      {c.group.aliases.length > 0 && <> · {c.group.aliases.slice(0, 3).join(", ")}</>}
                      {c.group.aliases.length > 3 && ` +${c.group.aliases.length - 3}`}
                    </span>
                  </TD>
                  <TD className="text-right tabular-nums text-muted">{c.total}</TD>
                  <TD>
                    <Meter value={c.testable} of={c.total} label="of its techniques the catalog can test" />
                  </TD>
                  <TD>
                    <Meter value={c.tested} of={c.total} tone="bg-accent" label="of its techniques tested on the twins" />
                  </TD>
                  <TD>
                    <OutcomeCounts cov={c} />
                  </TD>
                  <TD>
                    <ChevronRight aria-hidden className="size-4 text-faint" />
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        </TableContainer>
      )}
    </Panel>
  );
}

const CELL: Record<BadgeTone, string> = {
  blocked: "border-blocked/35 bg-blocked/[0.12]",
  detected: "border-detected/35 bg-detected/[0.12]",
  logged: "border-logged/35 bg-logged/[0.12]",
  missed: "border-missed/40 bg-missed/[0.14]",
  neutral: "border-line-strong bg-active",
  danger: "border-danger/40 bg-danger/[0.12]",
  outline: "border-line-strong bg-hover",
  accent: "border-accent/35 bg-accent-soft",
};

function TechniqueCell({ t }: { t: TechniqueCoverage }) {
  const status = t.outcome ? OUTCOME[t.outcome].label : t.tests.length ? "Not tested yet" : "No catalog test";
  const body = (
    <>
      <span className="flex items-center justify-between gap-1">
        <span className="font-mono text-2xs text-muted">{t.id}</span>
        <span aria-hidden className="inline-flex [&_svg]:size-3">
          {t.outcome ? OUTCOME[t.outcome].icon : t.tests.length ? <CircleDashed /> : null}
        </span>
      </span>
      <span className="mt-0.5 line-clamp-2 block text-xs leading-snug text-fg">{t.name}</span>
      <span className="mt-1 block text-2xs text-subtle">
        {status}
        {t.tests.length > 0 && ` · ${plural(t.tests.length, "test")}`}
      </span>
    </>
  );
  const cls = cn(
    "block w-full rounded-md border px-2 py-1.5 text-left",
    t.outcome ? CELL[OUTCOME[t.outcome].tone] : t.tests.length ? CELL.outline : "border-dashed border-line-strong bg-transparent",
  );
  return t.tests.length > 0 ? (
    <Link href={`/attack?technique=${encodeURIComponent(t.tests[0]!.technique_id)}`} className={cn(cls, "transition-[border-color,filter] hover:border-fg/40 hover:brightness-110")}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  );
}

function GroupDetail({ cov, catalog, machineLabel }: { cov: GroupCoverage; catalog: AttackCatalog; machineLabel: string }) {
  const limit = catalog.limits.max_tests_per_run;
  const pick = pickGroupTests(cov, limit);
  // Tested first, then testable, then the rest; each by ID.
  const weight = (t: TechniqueCoverage) => (t.outcome ? 0 : t.tests.length ? 1 : 2);
  const columns = GROUP_TACTICS.map((tac) => ({
    tactic: tac,
    cells: cov.techniques.filter((t) => t.tactics.includes(tac.shortname)).sort((a, b) => weight(a) - weight(b) || a.id.localeCompare(b.id)),
  })).filter((c) => c.cells.length > 0);
  const params = useSearchParams();
  const machine = params.get("machine");

  return (
    <div>
      <Link href={machine ? `/attack/groups?machine=${encodeURIComponent(machine)}` : "/attack/groups"} className="mb-3 inline-flex items-center gap-1 text-xs text-subtle hover:text-fg">
        <ArrowLeft aria-hidden className="size-3.5" />
        All threat groups
      </Link>
      <div className="mb-4 flex flex-wrap items-start gap-x-6 gap-y-3">
        <div className="min-w-0 flex-1">
          <h2 className="flex flex-wrap items-center gap-2 text-xl font-semibold tracking-tight text-fg">
            {cov.group.name}
            <Badge tone="outline">
              <span className="font-mono">{cov.group.id}</span>
            </Badge>
          </h2>
          {cov.group.aliases.length > 0 && <p className="mt-1 text-xs text-subtle">Also known as {cov.group.aliases.join(", ")}</p>}
          <p className="mt-2 max-w-3xl text-sm leading-6 text-muted">{cov.group.summary}</p>
          <a href={cov.group.url} target="_blank" rel="noreferrer noopener" className="mt-1 inline-flex items-center gap-1 text-xs text-fg hover:underline">
            {cov.group.id} on attack.mitre.org
            <ExternalLink aria-hidden className="size-3 text-subtle" />
            <span className="sr-only">(opens in a new tab)</span>
          </a>
        </div>
      </div>

      <OverlapNotice />

      <Panel aria-labelledby="group-summary-h" className="mb-4">
        <PanelHeader id="group-summary-h" title="What the catalog can check for this group" />
        <div className="grid gap-4 px-4 py-4 sm:grid-cols-3">
          <div>
            <p className="text-xs font-medium text-muted">
              Catalog can test{" "}
              <Explain label="What Catalog can test means" title="Catalog can test">
                {cov.testable} of the {cov.total} techniques MITRE lists for {cov.group.name} have at least one test in the pinned catalog (the same
                technique, or one of its sub-techniques). The rest can&apos;t be checked here.
              </Explain>
            </p>
            <div className="mt-1.5">
              <Meter value={cov.testable} of={cov.total} label="of its techniques the catalog can test" />
            </div>
          </div>
          <div>
            <p className="text-xs font-medium text-muted">
              Tested on {machineLabel}&apos;s twins{" "}
              <Explain label="What Tested on twins means" title="Tested on twins">
                Techniques with a clear result from a run on the twins, before any fix. Errors, skips and tests the fake provider recorded as not
                executed don&apos;t count.
              </Explain>
            </p>
            <div className="mt-1.5">
              <Meter value={cov.tested} of={cov.total} tone="bg-accent" label="of its techniques tested on the twins" />
            </div>
          </div>
          <div>
            <p className="text-xs font-medium text-muted">Weakest result per tested technique</p>
            <div className="mt-1.5">
              <OutcomeCounts cov={cov} />
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-3 border-t border-line px-4 py-3">
          {pick.tests.length > 0 ? (
            <Button asChild variant="primary">
              <Link href={preselectHref(pick.tests.map((t) => t.guid), `group:${cov.group.id}`)}>
                Run the tests for this group&apos;s techniques
                <ArrowRight aria-hidden />
              </Link>
            </Button>
          ) : (
            <Button variant="primary" disabled>
              No catalog test for this group&apos;s techniques
            </Button>
          )}
          <p className="min-w-0 flex-1 text-xs text-subtle">
            {pick.tests.length > 0
              ? `Preselects ${plural(pick.tests.length, "test")}, one per technique, untested techniques first${pick.left ? `; ${plural(pick.left, "more technique")} ${pick.left === 1 ? "needs" : "need"} another run (at most ${limit} tests per run)` : ""}. You review them on Attack & verify, and an approver starts the run on a twin.`
              : "None of the group's techniques has a test in the pinned catalog."}
          </p>
        </div>
      </Panel>

      <div className="relative overflow-x-auto rounded-lg border border-line bg-surface" role="region" aria-label={`${cov.group.name} techniques on the ATT&CK matrix`} tabIndex={0}>
        <div className="flex min-w-max divide-x divide-line">
          {columns.map(({ tactic, cells }) => (
            <section key={tactic.shortname} aria-label={tactic.name} className="w-[168px] shrink-0">
              <header className="border-b border-line px-2.5 py-2">
                <h3 className="truncate text-xs font-medium text-fg">{tactic.name}</h3>
                <p className="font-mono text-2xs text-faint">
                  {tactic.id} · {cells.filter((c) => c.tests.length > 0).length}/{cells.length} testable
                </p>
              </header>
              <ul className="space-y-1.5 p-1.5">
                {cells.map((t) => (
                  <li key={t.id}>
                    <TechniqueCell t={t} />
                  </li>
                ))}
              </ul>
            </section>
          ))}
        </div>
      </div>
      <p className="mt-2 text-xs text-subtle">
        Solid cells have a catalog test (click one to see its results on the coverage map); dashed cells have none. Coloured cells show the weakest result
        on {machineLabel}&apos;s twins.
      </p>
    </div>
  );
}

/** Threat groups: MITRE ATT&CK groups against the pinned catalog and the twins' results. */
export function ThreatGroupsView() {
  const router = useRouter();
  const params = useSearchParams();
  const machine = params.get("machine") ?? "all";
  const groupId = params.get("group");
  const { catalog, runs, machines, twinAsset, errors } = useScope();

  const outcomes = useMemo(
    () =>
      weakestOutcomes(
        (runs ?? [])
          .filter((r) => machine === "all" || twinAsset.get(r.twin_id) === machine)
          .flatMap((r) => r.executions.filter((e) => e.phase !== "after")),
      ),
    [runs, machine, twinAsset],
  );
  const coverage = useMemo(() => (catalog ? GROUPS.map((g) => groupCoverage(g, catalog.tests, outcomes)) : []), [catalog, outcomes]);
  const group = groupById(groupId);
  const machineLabel = machine === "all" ? "your machines" : (machines.find((m) => m.id === machine)?.name ?? "this machine");

  function go(next: { machine?: string; group?: string | null }) {
    const q = new URLSearchParams();
    const m = next.machine ?? machine;
    if (m !== "all") q.set("machine", m);
    const g = next.group === undefined ? groupId : next.group;
    if (g) q.set("group", g);
    const qs = q.toString();
    router.push(qs ? `/attack/groups?${qs}` : "/attack/groups", { scroll: true });
  }

  if (!catalog || runs === null) {
    return errors.length ? (
      <ErrorNotice>{errors.join(" · ")}</ErrorNotice>
    ) : (
      <div role="status" aria-label="Loading threat groups" className="space-y-2">
        <Skeleton className="h-10" />
        <Skeleton className="h-64" />
      </div>
    );
  }

  const cov = group ? coverage.find((c) => c.group.id === group.id) : undefined;
  return (
    <>
      {errors.length > 0 && <ErrorNotice className="mb-4">{errors.join(" · ")}</ErrorNotice>}
      <label className="mb-4 flex items-center gap-2 text-xs text-muted">
        Machine
        <NativeSelect value={machine} onChange={(e) => go({ machine: e.target.value })} className="h-8 w-48 text-sm">
          <option value="all">All machines</option>
          {machines.map((m) => (
            <option key={m.id} value={m.id}>
              {m.name}
            </option>
          ))}
        </NativeSelect>
      </label>
      {cov ? (
        <GroupDetail cov={cov} catalog={catalog} machineLabel={machineLabel} />
      ) : (
        <>
          {groupId && <ErrorNotice className="mb-4">No group {groupId} in ATT&amp;CK v{ATTACK_RELEASE.version}.</ErrorNotice>}
          <OverlapNotice />
          <GroupList coverage={coverage} machineLabel={machineLabel} onOpen={(id) => go({ group: id })} />
        </>
      )}
      <Attribution />
    </>
  );
}
