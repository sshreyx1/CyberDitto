"use client";

import { Fragment, useEffect, useId, useMemo, useState } from "react";
import { ArrowDown, ArrowUpRight, CircleOff, Info, KeyRound, OctagonX, ShieldCheck, Wrench } from "lucide-react";
import { Badge, Panel, PanelHeader, Tooltip, cn } from "@cyberditto/ui";
import { api, type AttackCatalog, type ChainReport, type ChainStepReport, type EmulationRun, type FactValue } from "@/lib/api";
import { OutcomePill } from "@/lib/status";
import { attackUrl } from "@/lib/efficacy";
import { chainBreakers } from "@/lib/chain-breakers";
import { plural } from "@/lib/format";

const FACT_LABEL: Record<FactValue["type"], string> = {
  path: "path",
  account: "account",
  task: "task",
  service: "service",
  hostname: "host",
};

function FactChip({ f, consumed }: { f: FactValue; consumed?: boolean }) {
  return (
    <span className="inline-flex max-w-full items-center gap-1 rounded-md border border-line bg-bg px-2 py-0.5 text-2xs">
      <KeyRound aria-hidden className="size-3 shrink-0 text-accent" />
      <span className="font-mono text-muted">{f.name}</span>
      <span className="text-faint">({FACT_LABEL[f.type] ?? f.type})</span>
      <span className="truncate font-mono text-fg">= {f.value}</span>
      {consumed && f.input && (
        <span className="text-faint">
          → <span className="font-mono text-subtle">{f.input}</span>
        </span>
      )}
    </span>
  );
}

function Step({ s, verify, controlTitle }: { s: ChainStepReport; verify: boolean; controlTitle: (id: string) => string }) {
  return (
    <li className="relative">
      <div
        className={cn(
          "rounded-lg border bg-bg p-3.5",
          s.broke_here ? "border-l-[3px] border-missed/50" : s.reached ? "border-line" : "border-dashed border-line opacity-70",
        )}
      >
        <div className="flex flex-wrap items-center gap-2">
          <span
            aria-hidden
            className={cn(
              "inline-flex size-6 shrink-0 items-center justify-center rounded-full border text-2xs font-semibold tabular-nums",
              s.reached ? "border-fg/30 text-fg" : "border-line text-faint",
            )}
          >
            {s.index}
          </span>
          <Badge tone="outline" className="uppercase tracking-wide">
            {s.tactic}
          </Badge>
          <span className="font-mono text-xs text-muted">{s.technique_id}</span>
          <span className="min-w-0 flex-1 text-sm text-fg">{s.test_name}</span>
          {s.reached ? (
            <span className="inline-flex items-center gap-1.5">
              <OutcomePill outcome={s.outcome} />
              {verify && s.after_outcome && (
                <>
                  <span className="sr-only">after the fixes:</span>
                  <span aria-hidden className="text-faint">
                    →
                  </span>
                  <OutcomePill outcome={s.after_outcome} />
                </>
              )}
            </span>
          ) : (
            <span className="inline-flex items-center gap-1 text-xs text-muted">
              <CircleOff aria-hidden className="size-3.5" /> not reached
            </span>
          )}
        </div>

        {(s.consumed.length > 0 || s.produced.length > 0) && (
          <div className="mt-2 grid gap-2 sm:grid-cols-2">
            {s.consumed.length > 0 && (
              <div>
                <p className="mb-1 text-2xs font-medium uppercase tracking-wide text-faint">Uses facts from earlier</p>
                <ul className="flex flex-wrap gap-1">
                  {s.consumed.map((f) => (
                    <li key={f.name} className="min-w-0">
                      <FactChip f={f} consumed />
                    </li>
                  ))}
                </ul>
              </div>
            )}
            {s.produced.length > 0 && (
              <div>
                <p className="mb-1 text-2xs font-medium uppercase tracking-wide text-faint">Produces</p>
                <ul className="flex flex-wrap gap-1">
                  {s.produced.map((f) => (
                    <li key={f.name} className="min-w-0">
                      <FactChip f={f} />
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}

        {s.broke_here && (
          <div className="mt-2.5 rounded-md border border-missed/30 bg-missed/5 px-3 py-2 text-xs">
            <p className="flex items-center gap-1.5 font-medium text-missed">
              <OctagonX aria-hidden className="size-3.5" /> The chain stopped here
            </p>
            <p className="mt-0.5 text-muted">This step did not advance the chain, so the later steps never ran.</p>
            {s.credited_controls && s.credited_controls.length > 0 && (
              <p className="mt-1 text-subtle">
                Credited to{" "}
                {s.credited_controls.map((id, i) => (
                  <span key={id}>
                    {i > 0 && ", "}
                    <span className="font-mono text-fg">{id}</span>
                    <span className="text-muted"> ({controlTitle(id)})</span>
                  </span>
                ))}
                .
              </p>
            )}
            <a
              href={attackUrl(s.technique_id)}
              target="_blank"
              rel="noreferrer"
              className="mt-1 inline-flex items-center gap-1 text-subtle underline underline-offset-4 hover:text-fg"
            >
              {s.technique_id} on MITRE ATT&CK
              <ArrowUpRight aria-hidden className="size-3" />
              <span className="sr-only"> (opens in a new tab)</span>
            </a>
          </div>
        )}
      </div>
    </li>
  );
}

function Connector({ facts }: { facts: FactValue[] }) {
  return (
    <li aria-hidden className="flex items-center gap-2 py-1 pl-7 text-2xs text-faint">
      <ArrowDown className="size-3.5" />
      {facts.length > 0 ? (
        <span>
          passes {facts.map((f) => f.name).join(", ")}
        </span>
      ) : (
        <span>then</span>
      )}
    </li>
  );
}

function ChainBreakers({ catalog, run }: { catalog: AttackCatalog; run: EmulationRun }) {
  const breakers = useMemo(() => chainBreakers(catalog, run).slice(0, 6), [catalog, run]);
  const [open, setOpen] = useState(false);
  const panelId = useId();
  if (breakers.length === 0) return null;
  return (
    <div className="mt-4 rounded-lg border border-line bg-inset p-3.5">
      <div className="flex items-center gap-1.5">
        <h3 className="text-sm font-semibold text-fg">Chain breakers</h3>
        <Tooltip content={open ? "Hide the explanation" : "What this means"}>
          <button
            type="button"
            onClick={() => setOpen((v) => !v)}
            aria-expanded={open}
            aria-controls={panelId}
            aria-label="What chain breakers means"
            className="inline-flex size-4 items-center justify-center rounded-full text-faint hover:text-fg focus-visible:ring-2 focus-visible:ring-primary"
          >
            <Info className="size-3.5" aria-hidden />
          </button>
        </Tooltip>
      </div>
      {open && (
        <p id={panelId} className="mt-1 text-xs leading-5 text-muted">
          Each chain is only as strong as its weakest link: break any one step and the steps after it never run. This ranks the fixes
          by how many of the {plural(breakers[0]!.totalCampaigns, "campaign")} each one would stop, and at which step. Turning on the
          fix nearest the top closes the most chains for the least effort.
        </p>
      )}
      <ol className="mt-2 space-y-1.5">
        {breakers.map((b) => (
          <li key={b.control} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 rounded-md border border-line bg-bg px-2.5 py-1.5 text-xs">
            {b.automated ? (
              <Wrench aria-hidden className="size-3.5 shrink-0 text-primary" />
            ) : (
              <ShieldCheck aria-hidden className="size-3.5 shrink-0 text-subtle" />
            )}
            <span className="font-mono text-2xs text-muted">{b.control}</span>
            <span className="min-w-0 flex-1 text-fg">{b.title}</span>
            <span className="text-subtle">
              breaks <span className="font-semibold text-fg">{b.campaignsBroken}</span> of {b.totalCampaigns}
              {b.campaignsBroken > 0 && <span className="text-faint"> · earliest at step {b.earliestStep}</span>}
            </span>
            {b.provenOnTwin && <Badge tone="blocked">proven on this twin</Badge>}
            {!b.automated && (
              <span className="text-2xs text-faint">manual</span>
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}

/**
 * The attack-path view for a kill-chain run: the steps in order with their
 * tactic and outcome, the typed facts passed between them, and where the
 * chain broke and which control gets the credit — then the chain breakers
 * ranked across every campaign.
 */
export function AttackPath({ run }: { run: EmulationRun }) {
  const [catalog, setCatalog] = useState<AttackCatalog | null>(null);
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const hasChain = !!run.chain && run.chain.steps.length > 0;
  useEffect(() => {
    if (!hasChain) return;
    let cancelled = false;
    api
      .getAttackCatalog()
      .then((c) => {
        if (!cancelled) setCatalog(c);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [hasChain]);

  const chain: ChainReport | null | undefined = run.chain;
  if (!chain || chain.steps.length === 0) return null;

  const controlTitle = (id: string) => catalog?.controls?.find((c) => c.id === id)?.title ?? "";
  const verify = !!run.verify_fixes;

  return (
    <Panel aria-labelledby="attack-path-h" className="mb-4">
      <PanelHeader
        id="attack-path-h"
        title={
          <span className="inline-flex items-center gap-1.5">
            Attack path
            <Tooltip content={open ? "Hide the explanation" : "What a kill-chain is"}>
              <button
                type="button"
                onClick={() => setOpen((v) => !v)}
                aria-expanded={open}
                aria-controls={panelId}
                aria-label="What a kill-chain is"
                className="inline-flex size-4 items-center justify-center rounded-full text-faint hover:text-fg focus-visible:ring-2 focus-visible:ring-primary"
              >
                <Info className="size-3.5" aria-hidden />
              </button>
            </Tooltip>
          </span>
        }
        description={chain.name}
      />
      <div className="p-4">
        {open && (
          <p id={panelId} className="mb-3 rounded-md border border-line bg-inset px-3 py-2 text-xs leading-5 text-muted">
            A kill-chain runs curated attacks in order, the way a real intruder works: each step uses a fact an earlier step produced
            (a file it created, an account it added), so the chain only continues while every link holds. Where a control breaks a
            step, the chain stops and the steps after it never run.
          </p>
        )}
        <p className="mb-3 text-sm text-muted">{chain.description}</p>

        <ol className="space-y-0">
          {chain.steps.map((s, i) => (
            <Fragment key={`${s.test_guid}-${i}`}>
              <Step s={s} verify={verify} controlTitle={controlTitle} />
              {i < chain.steps.length - 1 && <Connector facts={s.produced} />}
            </Fragment>
          ))}
        </ol>

        <div
          className={cn(
            "mt-3 rounded-md border px-3 py-2 text-sm",
            chain.completed ? "border-missed/30 bg-missed/5 text-missed" : "border-blocked/30 bg-blocked/5 text-blocked",
          )}
        >
          {chain.completed ? (
            <p>
              <span className="font-medium">The whole chain ran.</span>{" "}
              <span className="text-muted">Every step landed: nothing on this twin broke the attacker&apos;s path end to end.</span>
            </p>
          ) : chain.broke_at_step > 0 ? (
            <p>
              <span className="font-medium">The chain broke at step {chain.broke_at_step}.</span>{" "}
              <span className="text-muted">{chain.broke_reason || "An earlier step did not advance the chain."}</span>
            </p>
          ) : (
            <p className="text-muted">The chain did not run (nothing was executed on this provider).</p>
          )}
        </div>

        {catalog && <ChainBreakers catalog={catalog} run={run} />}
      </div>
    </Panel>
  );
}
