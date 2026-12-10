"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { ArrowRight, GitCompareArrows, History, ShieldAlert, TrendingDown, TrendingUp } from "lucide-react";
import { Badge, EmptyState, ErrorNotice, Panel, PanelHeader, SkeletonRows, Tooltip } from "@cyberditto/ui";
import type { Assessment, FindingStatus, SnapshotSummary } from "@/lib/api";
import { loadMachineDrift, stoppedVerb, type DriftChange, type MachineDrift } from "@/lib/drift";
import { formatDateTime, formatRelative, plural } from "@/lib/format";
import { SeverityLabel } from "@/lib/status";

/** The id Home links to (`/assets/<id>#changes`). */
export const CHANGES_ANCHOR = "changes";

const STATUS_WORDS: Record<FindingStatus, string> = { pass: "passing", fail: "failing", unknown: "unreadable", not_applicable: "not applicable" };
const STATUS_WORD = (s: FindingStatus | "") => (s ? STATUS_WORDS[s] : "not checked");

/**
 * "Changes since the last scan" on a machine's page: what got worse and
 * what got better between its two most recent scans, with any fix a twin
 * had proved that has since been undone called out first.
 */
export function DriftPanel({ assetId, history, snapshots }: { assetId: string; history: Assessment[] | null; snapshots: SnapshotSummary[] | null }) {
  const [drift, setDrift] = useState<MachineDrift | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (history === null || snapshots === null) return;
    let cancelled = false;
    loadMachineDrift(assetId, { history, snapshots })
      .then((d) => {
        if (cancelled) return;
        setDrift(d);
        setError(null);
      })
      .catch(() => !cancelled && setError("Could not compare the last two scans."));
    return () => {
      cancelled = true;
    };
  }, [assetId, history, snapshots]);

  // Arriving from Home's alert (#changes): the panel renders after its data,
  // so the browser's own jump to the anchor may have missed it.
  useEffect(() => {
    if (drift && window.location.hash === `#${CHANGES_ANCHOR}`) {
      document.getElementById(CHANGES_ANCHOR)?.scrollIntoView({ block: "start" });
    }
  }, [drift]);

  const compared = drift?.state === "compared" ? drift : null;
  const description =
    drift && drift.state !== "none" && drift.state !== "one"
      ? `The latest scan (${formatRelative(drift.latest.created_at)}) against the one before it (${formatDateTime(drift.previous.created_at)}).`
      : "Each scan is compared with the one before it, so a setting that changes on its own is caught.";

  return (
    <Panel id={CHANGES_ANCHOR} aria-labelledby="changes-h" className="scroll-mt-20">
      <PanelHeader
        id="changes-h"
        title="Changes since the last scan"
        description={description}
        actions={
          compared && (
            <Link
              href={`/assessments/${compared.latest.id}/diff?against=${compared.previous.id}`}
              className="inline-flex items-center gap-1 text-xs text-subtle hover:text-fg"
            >
              <GitCompareArrows className="size-3.5" aria-hidden />
              Full comparison
            </Link>
          )
        }
      />
      {error ? (
        <ErrorNotice className="m-4">{error}</ErrorNotice>
      ) : drift === null ? (
        <SkeletonRows rows={2} />
      ) : drift.state === "none" ? (
        <EmptyState compact icon={<History />} title="No scans yet" description="Scan this machine, then scan again later to start tracking changes." />
      ) : drift.state === "one" ? (
        <EmptyState
          compact
          icon={<History />}
          title="Only one scan so far"
          description="Scan again to start tracking changes. Each new scan is compared with the one before it."
        />
      ) : drift.state === "incomparable" ? (
        <EmptyState
          compact
          icon={<History />}
          title="These two scans can't be compared"
          description="They were checked by different versions of CyberDitto's rules, so a difference could come from the rules rather than the machine. Scan again to compare like with like."
        />
      ) : drift.regressed.length + drift.improved.length + drift.other.length === 0 ? (
        <EmptyState compact icon={<History />} title="No setting changed between the last two scans" description="Every setting checked has the same result as in the scan before." />
      ) : (
        <DriftBody drift={drift} />
      )}
    </Panel>
  );
}

function DriftBody({ drift }: { drift: Extract<MachineDrift, { state: "compared" }> }) {
  const { regressed, improved, other, undone } = drift;
  return (
    <div>
      {undone.length > 0 && (
        <div role="alert" className="m-4 mb-0 flex items-start gap-3 rounded-lg border border-danger/40 bg-danger/[0.08] px-4 py-3">
          <ShieldAlert className="mt-0.5 size-5 shrink-0 text-danger" aria-hidden />
          <div className="min-w-0 text-sm">
            <p className="font-medium text-fg">
              {undone.length === 1 ? "A fix the twin proved has been undone" : `${undone.length} fixes the twin proved have been undone`}
            </p>
            <p className="mt-0.5 text-muted">
              A twin of this machine showed {undone.length === 1 ? "this fix" : "these fixes"} working, but the latest scan finds{" "}
              {undone.length === 1 ? "the setting" : "the settings"} back as before. Something on the machine put {undone.length === 1 ? "it" : "them"} back, such as a
              Windows update, a group policy change or an exception an administrator made. Apply the fix again, then scan to confirm.
            </p>
          </div>
        </div>
      )}
      <p className="px-4 pt-3 text-xs text-subtle">
        {[
          regressed.length > 0 && `${plural(regressed.length, "setting")} got worse`,
          improved.length > 0 && `${plural(improved.length, "setting")} got better`,
          other.length > 0 && `${plural(other.length, "other change")}`,
        ]
          .filter(Boolean)
          .join(" · ")}
      </p>
      <ul className="divide-y divide-line" aria-label="Settings that changed">
        {regressed.map((c) => (
          <ChangeRow key={c.control_id} change={c} />
        ))}
        {improved.map((c) => (
          <ChangeRow key={c.control_id} change={c} />
        ))}
        {other.map((c) => (
          <ChangeRow key={c.control_id} change={c} />
        ))}
      </ul>
    </div>
  );
}

const DIRECTION = {
  regressed: { label: "Got worse", tone: "missed", icon: <TrendingDown />, hint: "It passed in the previous scan and fails now." },
  improved: { label: "Got better", tone: "blocked", icon: <TrendingUp />, hint: "It failed in the previous scan and passes now." },
  changed: { label: "Changed", tone: "outline", icon: <ArrowRight />, hint: "Its result changed, for example the scan could no longer read it." },
} as const;

function ChangeRow({ change: c }: { change: DriftChange }) {
  const d = DIRECTION[c.direction];
  const undone = c.proven !== null;
  return (
    <li className={undone ? "border-l-2 border-l-danger bg-danger/[0.04] px-4 py-3" : "px-4 py-2.5"}>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Tooltip content={d.hint}>
          <Badge tone={d.tone} tabIndex={0} className="w-[88px] justify-center">
            {d.icon}
            {d.label}
          </Badge>
        </Tooltip>
        <span className="min-w-0 flex-1">
          <span className="block text-sm text-fg">{c.title}</span>
          <span className="block text-2xs text-subtle">
            <span className="font-mono">{c.control_id}</span> · was {STATUS_WORD(c.before)}, now {STATUS_WORD(c.after)}
          </span>
        </span>
        <SeverityLabel severity={c.severity} />
      </div>
      {c.proven && (
        <div className="mt-2 pl-[100px] max-sm:pl-0">
          <Badge tone="danger">
            <ShieldAlert aria-hidden />A fix the twin proved has been undone
          </Badge>
          {c.proven.attacks.length > 0 ? (
            <>
              <p className="mt-1.5 text-xs text-muted">In a twin of this machine, this fix had:</p>
              <ul className="mt-1 space-y-0.5 text-xs">
                {c.proven.attacks.map((a) => (
                  <li key={`${a.technique_id}-${a.test_name}`} className="text-muted">
                    <span className="font-medium text-fg">{stoppedVerb(a.after)}</span> the attack <span className="text-fg">{a.test_name}</span>{" "}
                    <span className="font-mono text-subtle" title="The attack technique's ID in MITRE ATT&CK, the public catalogue of attacker techniques">
                      ({a.technique_id})
                    </span>
                  </li>
                ))}
              </ul>
              <p className="mt-1 text-xs text-muted">
                With the setting undone, the machine is open to {c.proven.attacks.length === 1 ? "that attack" : "those attacks"} again.
                {c.proven.runId && (
                  <>
                    {" "}
                    <Link href={`/emulation/runs/${c.proven.runId}`} className="whitespace-nowrap text-fg underline underline-offset-2 hover:text-accent">
                      See the proof
                    </Link>
                  </>
                )}
              </p>
            </>
          ) : (
            <p className="mt-1.5 text-xs text-muted">
              A twin of this machine confirmed the fix: the setting passed its check once the fix was applied there.
              {c.proven.runId && (
                <>
                  {" "}
                  <Link href={`/emulation/runs/${c.proven.runId}`} className="whitespace-nowrap text-fg underline underline-offset-2 hover:text-accent">
                    See the proof
                  </Link>
                </>
              )}
            </p>
          )}
        </div>
      )}
    </li>
  );
}
