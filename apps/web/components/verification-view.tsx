"use client";

import { useState, type ReactNode } from "react";
import { ArrowRight, CircleAlert, Info, ShieldCheck, ShieldX, SlidersHorizontal, Swords, TriangleAlert } from "lucide-react";
import { Callout, cn, Panel, PanelHeader, ScoreGauge, Segmented } from "@cyberditto/ui";
import type { EmulationRun, FindingStatus, Outcome, Verification, VerifiedTest } from "@/lib/api";
import { formatScore } from "@/lib/format";
import { OutcomePill } from "@/lib/status";
import { CHANGE_LABEL, changeKind, summarize, type TestChangeKind } from "@/lib/verification";

type View = "compare" | "before" | "after";

const STATUS_TEXT: Record<FindingStatus | "", string> = {
  pass: "passes",
  fail: "fails",
  unknown: "couldn't tell",
  not_applicable: "n/a",
  "": "—",
};

const STOPPED: Outcome[] = ["blocked", "detected"];

const KIND_CLASS: Record<TestChangeKind, string> = {
  stopped: "border-blocked/40 bg-blocked/10 text-blocked",
  caught: "border-detected/40 bg-detected/10 text-detected",
  now_logged: "border-logged/40 bg-logged/10 text-logged",
  still_through: "border-missed/40 bg-missed/10 text-missed",
  already_stopped: "border-line text-subtle",
  worse: "border-missed/40 bg-missed/10 text-missed",
  no_result: "border-line text-subtle",
};

function ChangeTag({ kind }: { kind: TestChangeKind }) {
  return <span className={cn("inline-flex h-5 items-center rounded-full border px-2 text-2xs font-medium", KIND_CLASS[kind])}>{CHANGE_LABEL[kind]}</span>;
}

function SettingStatus({ s }: { s: FindingStatus | "" }) {
  return <span className={cn("text-xs font-medium", s === "pass" ? "text-blocked" : s === "fail" ? "text-missed" : "text-subtle")}>{STATUS_TEXT[s]}</span>;
}

/** Why this attack ended the way it did after the fixes, in one line. */
function why(t: VerifiedTest, kind: TestChangeKind): string | null {
  if (!Array.isArray(t.fixes)) return null; // runs recorded before fixes were linked (null or absent)
  const named = t.fixes.join(", ");
  switch (kind) {
    case "stopped":
    case "caught":
      return t.fixes.length ? `Changed by ${named}.` : "Changed, but no fix in this run targets this technique: re-run to rule out chance.";
    case "now_logged":
      return t.fixes.length ? `Now recorded in the twin's logs thanks to ${named}.` : "Now recorded in the twin's logs.";
    case "still_through":
      return t.fixes.length
        ? `${named} applied, but the attack still works: it needs a stronger control.`
        : `No reviewed fix in this run targets ${t.technique_id}, so its outcome couldn't change.`;
    case "worse":
      return "It did better after the fixes: review this before applying the script.";
    default:
      return null;
  }
}

function PassList({ tests, phase }: { tests: VerifiedTest[]; phase: "before" | "after" }) {
  const stopped = tests.filter((t) => STOPPED.includes(t[phase]));
  const through = tests.filter((t) => !STOPPED.includes(t[phase]));
  const group = (title: string, icon: ReactNode, list: VerifiedTest[], empty: string) => (
    <div>
      <p className="flex items-center gap-2 px-4 pb-1 pt-3 text-xs font-medium text-fg">
        {icon}
        {title}
        <span className="tabular-nums text-subtle">{list.length}</span>
      </p>
      {list.length === 0 ? (
        <p className="px-4 pb-3 text-xs text-subtle">{empty}</p>
      ) : (
        <ul className="divide-y divide-line">
          {list.map((t) => (
            <li key={t.test_guid} className="flex items-center gap-3 px-4 py-2">
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm text-fg">{t.test_name}</span>
                <span className="font-mono text-2xs text-subtle">{t.technique_id}</span>
              </span>
              <OutcomePill outcome={t[phase]} />
            </li>
          ))}
        </ul>
      )}
    </div>
  );
  return (
    <div className="grid divide-y divide-line md:grid-cols-2 md:divide-x md:divide-y-0">
      {group("Stopped or caught", <ShieldCheck className="size-4 text-blocked" aria-hidden />, stopped, "None.")}
      {group("Got through", <ShieldX className="size-4 text-missed" aria-hidden />, through, "None: every attack was stopped or caught.")}
    </div>
  );
}

function CompareList({ tests }: { tests: VerifiedTest[] }) {
  const order: TestChangeKind[] = ["worse", "stopped", "caught", "now_logged", "still_through", "already_stopped", "no_result"];
  const sorted = [...tests].sort((a, b) => order.indexOf(changeKind(a)) - order.indexOf(changeKind(b)));
  return (
    <ul className="divide-y divide-line">
      {sorted.map((t) => {
        const kind = changeKind(t);
        const reason = why(t, kind);
        return (
          <li key={t.test_guid} className="grid gap-x-4 gap-y-1 px-4 py-2.5 md:grid-cols-[minmax(0,1fr)_auto]">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="truncate text-sm text-fg">{t.test_name}</span>
                <ChangeTag kind={kind} />
              </div>
              <p className="text-2xs text-subtle">
                <span className="font-mono">{t.technique_id}</span>
                {reason && <> · {reason}</>}
              </p>
            </div>
            <div className="flex items-center gap-2 self-center">
              <OutcomePill outcome={t.before} />
              <ArrowRight className="size-3.5 text-faint" aria-hidden />
              <OutcomePill outcome={t.after} />
            </div>
          </li>
        );
      })}
    </ul>
  );
}

function SettingsList({ v, view }: { v: Verification; view: View }) {
  return (
    <ul className="divide-y divide-line">
      {v.controls.map((c) => (
        <li key={c.control_id} className="flex flex-wrap items-center gap-x-3 gap-y-1 px-4 py-2">
          <span className="min-w-0 flex-1">
            <span className="block truncate text-sm text-fg">{c.title}</span>
            <span className="text-2xs text-subtle">
              <span className="font-mono">{c.control_id}</span> · {c.automated ? "fix in the script" : "manual fix, not in the script"}
            </span>
          </span>
          {view === "compare" ? (
            <span className="flex items-center gap-2">
              <SettingStatus s={c.before} />
              <ArrowRight className="size-3.5 text-faint" aria-hidden />
              <SettingStatus s={c.after} />
            </span>
          ) : (
            <SettingStatus s={view === "before" ? c.before : c.after} />
          )}
        </li>
      ))}
    </ul>
  );
}

/**
 * The fix-and-retest result. Settings (the posture score) and attacks are
 * kept apart: a fix can make a check pass without changing how an attack
 * ends, and the page says so instead of letting a higher score imply it.
 */
export function VerificationView({ run }: { run: EmulationRun }) {
  const [view, setView] = useState<View>("compare");
  if (!run.verify_fixes) return null;
  const v = run.verification;
  if (!v || v.status === "running") return null; // the stage tracker shows progress
  if (v.status !== "completed") {
    return (
      <Callout icon={<CircleAlert />} tone="caution" className="mb-4">
        <span className="font-medium text-fg">The fixes could not be proven in this run.</span> {v.detail}
      </Callout>
    );
  }
  const s = summarize(v);
  const changed = s.counts.stopped + s.counts.caught + s.counts.now_logged;
  const scoreOnly = s.fixedSettings > 0 && s.gotThrough > 0 && changed === 0;

  return (
    <Panel className="mb-4" aria-labelledby="verify-h">
      <PanelHeader
        id="verify-h"
        title="Before and after the fixes"
        description={`${v.fixes_applied} fix settings applied inside the twin${v.fixes_failed ? `, ${v.fixes_failed} refused by Windows` : ""}. Nothing was changed on the real machine.`}
        actions={
          <Segmented<View>
            label="Show"
            value={view}
            onValueChange={setView}
            options={[
              { value: "before", label: "Before" },
              { value: "after", label: "After" },
              { value: "compare", label: "Compare" },
            ]}
          />
        }
      />

      <div className="grid gap-px border-b border-line bg-line md:grid-cols-2">
        <div className="flex items-center gap-4 bg-surface p-4">
          <div className="flex items-center gap-2">
            <ScoreGauge value={v.score_before} label="Settings score before the fixes" caption="before" size={72} />
            <ArrowRight className="size-4 text-faint" aria-hidden />
            <ScoreGauge value={v.score_after} label="Settings score after the fixes" caption="after" size={72} />
          </div>
          <div className="min-w-0">
            <p className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-[0.06em] text-faint">
              <SlidersHorizontal className="size-3.5" aria-hidden /> Settings
            </p>
            <p className="mt-1 text-sm text-fg">
              {s.fixedSettings} of {s.failingSettings} failing settings now pass.
            </p>
            <p className="text-xs text-subtle">The score counts settings, not attacks.</p>
          </div>
        </div>
        <div className="bg-surface p-4">
          <p className="flex items-center gap-1.5 text-xs font-medium uppercase tracking-[0.06em] text-faint">
            <Swords className="size-3.5" aria-hidden /> Attacks
          </p>
          <div className="mt-2 flex flex-wrap gap-1.5">
            {(["stopped", "caught", "now_logged", "still_through", "already_stopped", "worse"] as TestChangeKind[])
              .filter((k) => s.counts[k] > 0)
              .map((k) => (
                <span key={k} className={cn("inline-flex h-6 items-center gap-1.5 rounded-full border px-2.5 text-xs", KIND_CLASS[k])}>
                  <span className="font-semibold tabular-nums">{s.counts[k]}</span> {CHANGE_LABEL[k].toLowerCase()}
                </span>
              ))}
          </div>
          <p className="mt-2 text-sm text-fg">{s.attackSentence}</p>
        </div>
      </div>

      {scoreOnly && (
        <Callout icon={<Info />} className="m-4 mb-0">
          The score went from {formatScore(s.scoreBefore)} to {formatScore(s.scoreAfter)} because settings were fixed, but none of the attacks
          that got through ended differently.{" "}
          {s.untargeted.length > 0
            ? `No reviewed fix in this run targets ${[...new Set(s.untargeted.map((t) => t.technique_id))].join(", ")}: those need another control (for example EDR alerting or Credential Guard).`
            : "The fixes that target them weren't enough on their own."}
        </Callout>
      )}
      {s.counts.worse > 0 && (
        <Callout icon={<TriangleAlert />} tone="caution" className="m-4 mb-0">
          {s.counts.worse} attack{s.counts.worse === 1 ? "" : "s"} did better after the fixes. Review {s.counts.worse === 1 ? "it" : "them"} before applying the script.
        </Callout>
      )}

      {v.tests.length > 0 && (
        <section aria-label="Attacks" className="mt-2">
          <p className="px-4 pt-3 text-2xs font-medium uppercase tracking-[0.06em] text-faint">
            {view === "compare" ? "Each attack, before → after" : view === "before" ? "Attacks on the twin as copied" : "The same attacks on the fixed twin"}
          </p>
          {view === "compare" ? <CompareList tests={v.tests} /> : <PassList tests={v.tests} phase={view} />}
        </section>
      )}

      {v.controls.length > 0 && (
        <details className="group border-t border-line" open={view !== "compare"}>
          <summary className="cursor-pointer list-none px-4 py-3 text-2xs font-medium uppercase tracking-[0.06em] text-faint hover:text-fg">
            Settings ({s.fixedSettings} of {s.failingSettings} fixed) <span className="normal-case tracking-normal group-open:hidden">· show</span>
          </summary>
          <SettingsList v={v} view={view} />
        </details>
      )}
      {v.fix_errors && v.fix_errors.length > 0 && (
        <details className="border-t border-line px-4 py-3 text-xs text-subtle">
          <summary className="cursor-pointer">What Windows refused ({v.fix_errors.length})</summary>
          <ul className="mt-2 space-y-1 font-mono text-2xs">
            {v.fix_errors.map((e, i) => (
              <li key={i}>{e}</li>
            ))}
          </ul>
        </details>
      )}
    </Panel>
  );
}
