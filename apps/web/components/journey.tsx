"use client";

import Link from "next/link";
import { useState, type ReactNode } from "react";
import { useRouter } from "next/navigation";
import { ArrowRight, Check, ChevronDown, LoaderCircle } from "lucide-react";
import { Button, cn, ErrorNotice } from "@cyberditto/ui";
import { api, ApiError, type Assessment, type EmulationRun, type GapsResult, type Twin } from "@/lib/api";
import { formatScore, newestFirst } from "@/lib/format";
import { TWIN_BUILD_STATES } from "@/lib/status";
import { AddMachineChoices, useScanStatus } from "./scan-actions";
import { announceWork } from "@/lib/background";
import { summarize } from "@/lib/verification";

type StepState = "done" | "current" | "waiting" | "working";

function Step({
  n,
  title,
  state,
  summary,
  children,
  last,
}: {
  n: number;
  title: string;
  state: StepState;
  summary?: ReactNode;
  children?: ReactNode;
  last?: boolean;
}) {
  return (
    <li className="relative flex gap-4 pb-6 last:pb-0">
      {!last && <span className={cn("absolute left-[15px] top-9 bottom-1 w-px", state === "done" ? "bg-accent/50" : "bg-line-strong")} aria-hidden />}
      <span
        className={cn(
          "relative z-10 flex size-8 shrink-0 items-center justify-center rounded-full border text-sm font-semibold tabular-nums",
          state === "done" && "border-transparent bg-brand text-[oklch(0.2_0.04_140)]",
          state === "current" && "border-accent bg-accent-soft text-accent",
          state === "working" && "border-accent/60 bg-surface text-accent",
          state === "waiting" && "border-line-strong bg-surface text-faint",
        )}
        aria-hidden
      >
        {state === "done" ? <Check className="size-4" strokeWidth={3} /> : state === "working" ? <LoaderCircle className="size-4 animate-spin" /> : n}
      </span>
      <div className="min-w-0 flex-1 pt-1">
        <p className={cn("font-display text-base font-semibold", state === "waiting" ? "text-subtle" : "text-fg")}>
          <span className="sr-only">
            Step {n}, {state === "done" ? "done" : state === "working" ? "in progress" : state === "current" ? "next" : "not yet"}:{" "}
          </span>
          {title}
        </p>
        {summary && <div className="mt-0.5 text-sm text-subtle">{summary}</div>}
        {state !== "waiting" && children && <div className="mt-3">{children}</div>}
      </div>
    </li>
  );
}

const READY: Twin["state"][] = ["ready", "running", "stopped"];

/**
 * The whole job as the six stages the site and README name (Collect, Twin,
 * Assess, Attack, Fix, Re-test), ticking themselves off. One attack run with
 * "verify fixes" covers the last three: attack, fix in the twin, attack again.
 */
export function Journey({
  assessments,
  twins,
  runs,
  gaps,
  onChanged,
}: {
  assessments: Assessment[];
  twins: Twin[];
  runs: EmulationRun[];
  gaps: GapsResult | null;
  onChanged: () => void;
}) {
  const router = useRouter();
  const scan = useScanStatus();
  const [building, setBuilding] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const latest = newestFirst(assessments.filter((a) => !a.twin_id))[0];
  const live = twins.filter((t) => t.state !== "destroyed");
  const ready = live.find((t) => READY.includes(t.state));
  const inProgress = live.find((t) => TWIN_BUILD_STATES.includes(t.state));
  const verified = newestFirst(runs).find((r) => r.verification?.status === "completed");
  const liveRun = runs.find((r) => r.status === "running");
  // Only a fix-verifying run goes on to the Fix and Re-test stages.
  const verifying = liveRun?.verify_fixes ? liveRun : undefined;

  const s1: StepState = latest ? "done" : "current";
  const s2: StepState = ready ? "done" : inProgress ? "working" : latest ? "current" : "waiting";
  const s3: StepState = latest ? "done" : "waiting";
  const attacked = runs.some((r) => r.status === "completed");
  const s4: StepState = attacked || verified ? "done" : liveRun ? "working" : ready ? "current" : "waiting";
  const s5: StepState = verified ? "done" : verifying ? "working" : "waiting";
  const s6: StepState = verified ? "done" : verifying ? "working" : "waiting";
  const summary = verified?.verification ? summarize(verified.verification) : null;
  // Once a cycle is under way the full guide becomes a one-line strip.
  const [expanded, setExpanded] = useState(false);
  const compact = (attacked || !!verified || !!liveRun) && !expanded;

  async function buildTwin() {
    if (!latest) return;
    setError(null);
    setBuilding(true);
    try {
      await api.createTwin(latest.snapshot_id);
      announceWork();
      onChanged();
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not start the twin.");
    } finally {
      setBuilding(false);
    }
  }

  const topGaps = gaps?.gaps.slice(0, 3) ?? [];

  if (compact) {
    const stages: [string, StepState][] = [
      ["Collect", s1],
      ["Twin", s2],
      ["Assess", s3],
      ["Attack", s4],
      ["Fix", s5],
      ["Re-test", s6],
    ];
    const run = liveRun ?? verified;
    return (
      <section aria-labelledby="journey-h" className="mb-6 rounded-xl border border-line bg-surface px-5 py-4">
        <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
          <div className="min-w-0">
            <h2 id="journey-h" className="font-display text-base font-semibold tracking-tight text-fg">
              {liveRun ? (verifying ? "A cycle is running" : "An attack is running") : verified ? "Latest cycle" : "Cycle in progress"}
            </h2>
            <ol className="mt-2 flex flex-wrap items-center gap-1.5" aria-label="Stages">
              {stages.map(([name, st], i) => (
                <li key={name} className="flex items-center gap-1.5">
                  <span
                    className={cn(
                      "inline-flex h-6 items-center gap-1 rounded-full border px-2 text-xs",
                      st === "done" && "border-accent/40 bg-accent-soft text-fg",
                      st === "working" && "border-accent text-accent",
                      st === "current" && "border-accent/60 text-fg",
                      st === "waiting" && "border-line text-faint",
                    )}
                  >
                    {st === "done" ? (
                      <Check className="size-3 text-accent" strokeWidth={3} aria-hidden />
                    ) : st === "working" ? (
                      <LoaderCircle className="size-3 animate-spin" aria-hidden />
                    ) : (
                      <span className="font-mono text-2xs">{i + 1}</span>
                    )}
                    {name}
                    <span className="sr-only">: {st === "done" ? "done" : st === "working" ? "in progress" : st === "current" ? "next" : "not yet"}</span>
                  </span>
                  {i < stages.length - 1 && <span className="h-px w-2 bg-line-strong" aria-hidden />}
                </li>
              ))}
            </ol>
          </div>
          <div className="min-w-[16rem] flex-1 text-sm text-subtle">
            {liveRun
              ? verifying
                ? "Attacks, fixes and the re-test run inside the twin. Nothing touches the real machine."
                : "Attacks are running inside the twin. Nothing touches the real machine."
              : summary
                ? (
                  <>
                    <span className="text-fg">{summary.attackSentence}</span> {summary.settingsSentence}
                  </>
                )
                : "The twin was attacked. Start a run with \u201cverify the fixes\u201d on to prove which fixes work."}
          </div>
          <div className="flex flex-wrap items-center gap-2">
            {run && (
              <Button asChild size="sm" variant={liveRun ? "primary" : "secondary"}>
                <Link href={`/emulation/runs/${run.id}`}>{liveRun ? "Watch it live" : "Before and after"}</Link>
              </Button>
            )}
            {verified && !liveRun && latest && (
              <Button asChild size="sm" variant="primary">
                <Link href={`/assessments/${latest.id}#remediation`}>
                  Fix script <ArrowRight aria-hidden />
                </Link>
              </Button>
            )}
            {!verified && !liveRun && ready && (
              <Button size="sm" variant="primary" onClick={() => router.push(`/emulation?twin=${ready.id}`)}>
                Attack and verify <ArrowRight aria-hidden />
              </Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => setExpanded(true)} aria-expanded={false}>
              Steps <ChevronDown aria-hidden />
            </Button>
          </div>
        </div>
      </section>
    );
  }

  return (
    <section aria-labelledby="journey-h" className="mb-6 rounded-xl border border-line bg-surface p-5 lg:p-6">
      <div className="mb-5 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 id="journey-h" className="font-display text-xl font-semibold tracking-tight text-fg">
            Make this machine harder to attack
          </h2>
          <p className="mt-0.5 text-sm text-subtle">Six steps. Attacks only ever run on a sealed copy, never on the real machine.</p>
        </div>
        {expanded && (
          <Button size="sm" variant="ghost" onClick={() => setExpanded(false)} aria-expanded>
            Hide the steps
          </Button>
        )}
      </div>
      <ol>
        <Step
          n={1}
          title="Collect: scan the machine"
          state={s1}
          summary={
            latest ? (
              <>Scanned. Every security setting CyberDitto can read is stored, and nothing was changed on the machine.</>
            ) : (
              "Add the first machine you want to assess."
            )
          }
        >
          {!latest && <AddMachineChoices status={scan} />}
        </Step>
        <Step
          n={2}
          title="Twin: build its copy"
          state={s2}
          summary={
            ready ? (
              <>
                <Link href="/twins" className="text-fg underline underline-offset-2">
                  {ready.name || "Twin"}
                </Link>{" "}
                is ready{ready.fidelity_score !== null ? `, a ${formatScore(ready.fidelity_score)}% match of the real settings` : ""}.
              </>
            ) : inProgress ? (
              <>
                Building {inProgress.name || "the twin"} ({inProgress.state}). It boots a Windows VM and copies the scanned settings into it.{" "}
                <Link href="/twins" className="text-fg underline underline-offset-2">
                  Watch the build
                </Link>
              </>
            ) : (
              "A disposable Windows VM with the same security settings, sealed off from your network."
            )
          }
        >
          {!ready && !inProgress && latest && (
            <Button variant="primary" onClick={buildTwin} loading={building}>
              Build the twin <ArrowRight aria-hidden />
            </Button>
          )}
          {error && <ErrorNotice className="mt-2">{error}</ErrorNotice>}
        </Step>
        <Step
          n={3}
          title="Assess: see what's weak"
          state={s3}
          summary={
            latest ? (
              <>
                Scored <span className="font-medium text-fg tabular-nums">{formatScore(latest.score)}/100</span> · {latest.counts.failed} settings
                need attention.
              </>
            ) : (
              "Each setting is checked against a hardening baseline and explained in plain words."
            )
          }
        >
          {latest && (
            <div className="space-y-2">
              {topGaps.length > 0 && (
                <ul className="divide-y divide-line overflow-hidden rounded-lg border border-line">
                  {topGaps.map((g) => (
                    <li key={g.control_id} className="px-3 py-2">
                      <p className="text-sm text-fg">{g.problem || g.title}</p>
                      {g.risk && <p className="text-xs text-subtle">{g.risk}</p>}
                    </li>
                  ))}
                </ul>
              )}
              <Button asChild size="sm" variant="ghost">
                <Link href={`/assessments/${latest.id}`}>
                  See every check <ArrowRight aria-hidden />
                </Link>
              </Button>
            </div>
          )}
        </Step>
        <Step
          n={4}
          title="Attack the twin"
          state={s4}
          summary={
            liveRun && !attacked ? (
              "Running real attacker techniques inside the twin."
            ) : attacked || verified ? (
              "Attacked. Each technique was judged blocked, detected, logged or missed from the twin's own logs."
            ) : (
              "Real MITRE ATT&CK techniques run inside the twin, never on the real machine."
            )
          }
        >
          {liveRun ? (
            <Button asChild size="sm">
              <Link href={`/emulation/runs/${liveRun.id}`}>Watch it live</Link>
            </Button>
          ) : (
            ready &&
            !verified && (
              <Button variant="primary" onClick={() => router.push(`/emulation?twin=${ready.id}`)}>
                Choose attacks <ArrowRight aria-hidden />
              </Button>
            )
          )}
        </Step>
        <Step
          n={5}
          title="Fix: in the twin first"
          state={s5}
          summary={
            verified
              ? "The fixes for the weaknesses the attacks used were applied inside the twin."
              : verifying
                ? "When the attacks finish, the fixes are applied inside the twin, not on the real machine."
                : "Keep \u201cVerify fixes\u201d on when you start the attack: the fixes are then applied inside the twin, not on the real machine."
          }
        />
        <Step
          n={6}
          title="Re-test, then fix the real machine"
          state={s6}
          last
          summary={
            summary ? (
              <>
                The same attacks ran again. <span className="text-fg">{summary.attackSentence}</span> {summary.settingsSentence}
              </>
            ) : verifying ? (
              "Then the same attacks run again on the fixed twin, to show which fixes worked."
            ) : (
              "The same attacks run again on the fixed twin. Then download only the fixes that proved themselves, as one PowerShell script with an undo for each change."
            )
          }
        >
          {verified && (
            <div className="flex flex-wrap gap-2">
              <Button asChild variant="primary">
                <Link href={latest ? `/assessments/${latest.id}#remediation` : `/emulation/runs/${verified.id}`}>
                  Get the fix script <ArrowRight aria-hidden />
                </Link>
              </Button>
              <Button asChild size="sm" variant="ghost">
                <Link href={`/emulation/runs/${verified.id}`}>Before and after</Link>
              </Button>
            </div>
          )}
        </Step>
      </ol>
    </section>
  );
}
