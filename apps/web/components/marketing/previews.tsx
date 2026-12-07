// Small renders of real console UI built from the synthetic demo fixtures,
// used as the site's imagery. Same tokens, same status components, same
// data shapes as the console; nothing here calls an API.
import { ArrowRight, Check, CircleCheck, CircleX, FileCode2, RotateCcw, TriangleAlert } from "lucide-react";
import { Badge, cn, FactorBar, ScoreGauge, StackedBar, StatusPill } from "@cyberditto/ui";
import { FindingStatusPill, OUTCOME, OutcomePill, SeverityLabel } from "@/lib/status";
import { catalog, diff, findings, gaps, latestAssessment, remediation, runs, snapshots, twins } from "@/fixtures/demo-data";
import type { FidelityItemStatus } from "@/lib/api";

const credentialRun = runs.find((r) => r.scenario_id === "credential-access")!;

function Row({ className, ...props }: React.ComponentProps<"li">) {
  return <li className={cn("flex items-center gap-3 px-3 py-2 text-xs", className)} {...props} />;
}

function Box({ title, meta, children, className }: { title: string; meta?: React.ReactNode; children: React.ReactNode; className?: string }) {
  return (
    <div className={cn("overflow-hidden rounded-md border border-line bg-surface", className)}>
      <div className="flex items-center justify-between gap-2 border-b border-line px-3 py-2">
        <p className="text-xs font-medium text-fg">{title}</p>
        {meta && <span className="font-mono text-2xs text-subtle">{meta}</span>}
      </div>
      {children}
    </div>
  );
}

export function CollectPreview() {
  return (
    <div className="grid gap-3">
      <div data-theme="dark" className="overflow-hidden rounded-md border border-line bg-inset font-mono text-xs leading-6 text-muted">
        <div className="border-b border-line px-3 py-1.5 text-2xs uppercase tracking-[0.06em] text-subtle">collector</div>
        <pre tabIndex={0} aria-label="Collector commands" className="overflow-x-auto px-3 py-2.5">
          <span className="text-faint">$ </span>
          <span className="text-fg">collector --dry-run</span>
          {"\n"}
          <span className="text-subtle">  20 categories, registry and PowerShell reads only, no file content</span>
          {"\n"}
          <span className="text-faint">$ </span>
          <span className="text-fg">collector --consent --pseudonymise --output snapshot.json</span>
          {"\n"}
          <span className="text-subtle">  wrote snapshot.json  sha256 9f2c6a1be0d3…</span>
        </pre>
      </div>
      <Box title="lab-ws-01 · snapshots" meta="immutable, versioned">
        <ul className="divide-y divide-line">
          {snapshots.map((s) => (
            <Row key={s.id}>
              <span className="w-6 font-mono text-subtle">v{s.version}</span>
              <span className="min-w-0 flex-1 truncate font-mono text-2xs text-muted">sha256 {s.sha256.slice(0, 24)}…</span>
              <span className="text-2xs text-subtle">{s.created_at.slice(0, 10)}</span>
            </Row>
          ))}
        </ul>
      </Box>
    </div>
  );
}

const FIDELITY: Record<FidelityItemStatus, { label: string; tone: "blocked" | "missed" | "logged" | "outline"; icon: React.ReactNode }> = {
  match: { label: "Match", tone: "blocked", icon: <CircleCheck /> },
  mismatch: { label: "Mismatch", tone: "missed", icon: <CircleX /> },
  unknown: { label: "Unknown", tone: "logged", icon: <TriangleAlert /> },
  not_replicated: { label: "Not copied", tone: "outline", icon: <RotateCcw /> },
};

export function TwinPreview({ rows = 7 }: { rows?: number }) {
  const twin = twins[0]!;
  const report = twin.fidelity_report!;
  const items = (report.items ?? []).filter((i, idx) => i.status !== "match" || idx < 4).slice(0, rows);
  return (
    <Box title="Fidelity report" meta={`${report.matched} of ${report.compared} compared`}>
      <div className="flex items-center gap-4 border-b border-line px-3 py-3">
        <ScoreGauge value={report.score} size={72} label="Twin fidelity" />
        <p className="text-xs text-subtle">
          Matched ÷ compared, measured inside the twin after its configuration was applied. Settings the lab cannot copy are listed as known
          gaps instead of being counted.
        </p>
      </div>
      <ul className="divide-y divide-line">
        {items.map((i) => {
          const m = FIDELITY[i.status];
          return (
            <Row key={i.setting}>
              <span className="w-20 shrink-0 font-mono text-2xs text-subtle">{i.category}</span>
              <span className="min-w-0 flex-1 truncate text-fg">{i.setting}</span>
              <span className="hidden w-24 truncate text-right font-mono text-2xs text-muted sm:block">
                {i.source || "—"} → {i.twin || "—"}
              </span>
              <StatusPill tone={m.tone} icon={m.icon} label={m.label} className="h-[18px] text-2xs" />
            </Row>
          );
        })}
      </ul>
    </Box>
  );
}

export function AssessPreview({ rows = 6 }: { rows?: number }) {
  const shown = [...findings].sort((a, b) => (a.status === "fail" ? -1 : 0) - (b.status === "fail" ? -1 : 0)).slice(0, rows);
  const c = latestAssessment.counts;
  return (
    <Box title="Assessment · native 1.4.0" meta="lab-ws-01 twin">
      <div className="flex items-center gap-5 border-b border-line px-3 py-3">
        <ScoreGauge value={latestAssessment.score} size={72} label="Posture score" />
        <StackedBar
          className="min-w-0 flex-1"
          label="Controls"
          segments={[
            { key: "p", label: "Passed", value: c.passed, tone: "blocked" },
            { key: "f", label: "Failed", value: c.failed, tone: "missed" },
            { key: "u", label: "Unknown", value: c.unknown, tone: "logged" },
          ]}
        />
      </div>
      <ul className="divide-y divide-line">
        {shown.map((f) => (
          <Row key={f.control_id}>
            <span className="w-[74px] shrink-0 font-mono text-2xs text-subtle">{f.control_id}</span>
            <span className="min-w-0 flex-1 truncate text-fg">{f.title}</span>
            <span className="hidden sm:block">
              <SeverityLabel severity={f.severity} />
            </span>
            <FindingStatusPill status={f.status} />
          </Row>
        ))}
      </ul>
    </Box>
  );
}

export function AttackPreview() {
  return (
    <div className="grid gap-3">
      <Box title="Preflight" meta="every check recorded on the run">
        <ul className="grid gap-x-4 gap-y-1.5 px-3 py-2.5 text-xs sm:grid-cols-2">
          {credentialRun.preflight.map((p) => (
            <li key={p.id} className="flex items-center gap-2 text-muted">
              <Check className="size-3.5 shrink-0 text-blocked" aria-hidden />
              {p.name}
            </li>
          ))}
        </ul>
      </Box>
      <Box title="Run · credential access" meta={`${credentialRun.executions.length} tests · qemu twin`}>
        <ul className="divide-y divide-line">
          {credentialRun.executions.map((e) => (
            <Row key={e.test_guid}>
              <span className="w-[74px] shrink-0 font-mono text-2xs text-subtle">{e.technique_id}</span>
              <span className="min-w-0 flex-1 truncate text-fg">{e.test_name}</span>
              <OutcomePill outcome={e.outcome} />
            </Row>
          ))}
        </ul>
      </Box>
    </div>
  );
}

export function FixPreview() {
  const gap = gaps.gaps[0]!;
  const max = Math.max(...gap.factors.map((f) => f.value));
  return (
    <div className="grid gap-3">
      <Box title={`${gap.control_id} · ${gap.title}`} meta={`priority ${gap.priority}`}>
        <div className="space-y-3 px-3 py-3">
          {gap.factors.map((f) => (
            <FactorBar key={f.name} name={f.name} value={f.value} max={max} explanation={f.explanation} />
          ))}
          <p className="flex items-center gap-2 text-xs text-muted">
            <span className="font-mono text-2xs text-subtle">T1003.001</span>
            succeeded on a twin of this snapshot
            <OutcomePill outcome="missed" />
          </p>
        </div>
      </Box>
      <Box title={remediation.filename} meta="dry run by default">
        <ul className="divide-y divide-line">
          {remediation.automated.slice(0, 3).map((r) => (
            <Row key={r.control_id}>
              <FileCode2 className="size-3.5 shrink-0 text-subtle" aria-hidden />
              <span className="w-[74px] shrink-0 font-mono text-2xs text-subtle">{r.control_id}</span>
              <span className="min-w-0 flex-1 truncate text-fg">{r.summary}</span>
              {r.reboot_required && <Badge size="sm">reboot</Badge>}
            </Row>
          ))}
        </ul>
        <p className="border-t border-line bg-inset px-3 py-2 font-mono text-2xs text-subtle">
          -Apply saves current values to a rollback file first · -Rollback restores them
        </p>
      </Box>
    </div>
  );
}

export function RetestPreview() {
  return (
    <Box title="Compare assessments" meta={`${diff.before.score} → ${diff.after.score}`}>
      <ul className="divide-y divide-line">
        {diff.changes.map((c) => (
          <Row key={c.control_id}>
            <span className="w-[74px] shrink-0 font-mono text-2xs text-subtle">{c.control_id}</span>
            <span className="min-w-0 flex-1 truncate text-fg">{c.title}</span>
            <span className="hidden items-center gap-1.5 sm:flex">
              {c.before ? <FindingStatusPill status={c.before} /> : null}
              <ArrowRight className="size-3 text-faint" aria-hidden />
              {c.after ? <FindingStatusPill status={c.after} /> : null}
            </span>
            <Badge size="sm" tone={c.direction === "improved" ? "blocked" : c.direction === "regressed" ? "missed" : "outline"}>
              {c.direction}
            </Badge>
          </Row>
        ))}
      </ul>
    </Box>
  );
}

/** A compact ATT&CK heatmap: catalog techniques by tactic, best observed outcome. */
export function MiniHeatmap() {
  const best = new Map<string, keyof typeof OUTCOME>();
  const rank = ["blocked", "detected", "logged", "missed"] as const;
  for (const r of runs) {
    for (const e of r.executions) {
      if (!(rank as readonly string[]).includes(e.outcome)) continue;
      const cur = best.get(e.technique_id);
      if (!cur || rank.indexOf(e.outcome as (typeof rank)[number]) < rank.indexOf(cur as (typeof rank)[number])) best.set(e.technique_id, e.outcome);
    }
  }
  const cols = [
    { tactic: "Execution", ids: ["T1059.001", "T1053.005"] },
    { tactic: "Priv. Esc.", ids: ["T1548.002", "T1053.005"] },
    { tactic: "Def. Evasion", ids: ["T1562.004", "T1548.002"] },
    { tactic: "Cred. Access", ids: ["T1003.001", "T1003.002"] },
    { tactic: "Discovery", ids: ["T1087.001", "T1082"] },
  ];
  const tone: Record<string, string> = {
    blocked: "border-blocked/40 bg-blocked/[0.13] text-blocked",
    detected: "border-detected/40 bg-detected/[0.13] text-detected",
    // Amber text is too light on a tinted cell in the light theme; the border and fill carry the tone.
    logged: "border-logged/50 bg-logged/[0.13] text-fg",
    missed: "border-missed/45 bg-missed/[0.15] text-missed",
  };
  const names = new Map(catalog.tests.map((t) => [t.technique_id, t.technique_name.split(": ").pop() ?? t.technique_name]));
  return (
    <div className="grid grid-cols-5 gap-1.5">
      {cols.map((c) => (
        <div key={c.tactic} className="min-w-0">
          <p className="mb-1.5 truncate text-2xs text-subtle">{c.tactic}</p>
          <ul className="space-y-1.5">
            {c.ids.map((id) => {
              const o = best.get(id);
              return (
                <li key={c.tactic + id} className={cn("rounded-[5px] border px-1.5 py-1", o ? tone[o] : "border-dashed border-line-strong text-faint")}>
                  <span className="flex items-center justify-between gap-1">
                    <span className="font-mono text-2xs">{id}</span>
                    <span aria-hidden className="[&_svg]:size-3">
                      {o ? OUTCOME[o].icon : null}
                    </span>
                  </span>
                  <span className="block truncate text-2xs text-subtle">{names.get(id) ?? "Untested"}</span>
                  <span className="sr-only">{o ? OUTCOME[o].label : "untested"}</span>
                </li>
              );
            })}
          </ul>
        </div>
      ))}
    </div>
  );
}
