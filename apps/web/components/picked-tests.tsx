"use client";

import Link from "next/link";
import { ListChecks, X } from "lucide-react";
import { Badge, Button, Panel, PanelHeader } from "@cyberditto/ui";
import type { CatalogTest } from "@/lib/api";
import { plural } from "@/lib/format";

/** Where a preselection came from: `group:G0007` or `run:<id>`. Anything else is ignored. */
export function parsePickSource(source: string | null): { label: React.ReactNode } | null {
  if (!source) return null;
  const [kind, id] = source.split(":");
  if (kind === "group" && id && /^G\d{4}$/.test(id)) {
    return {
      label: (
        <>
          the techniques of threat group{" "}
          <Link href={`/attack/groups?group=${id}`} className="font-mono underline underline-offset-2 hover:text-fg">
            {id}
          </Link>{" "}
          (technique overlap, not an emulation of the group)
        </>
      ),
    };
  }
  if (kind === "run" && id && /^[0-9a-f-]{36}$/i.test(id)) {
    return {
      label: (
        <>
          the suggestions after{" "}
          <Link href={`/emulation/runs/${id}`} className="font-mono underline underline-offset-2 hover:text-fg">
            run {id.slice(0, 8)}
          </Link>
        </>
      ),
    };
  }
  return null;
}

/**
 * Tests preselected from another page (a threat group, or the tests to run
 * next after a run). They join the chosen scenarios in one run; nothing
 * starts until an approver acknowledges and starts it below.
 */
export function PickedTests({ tests, source, onRemove, onClear }: { tests: CatalogTest[]; source: string | null; onRemove: (guid: string) => void; onClear: () => void }) {
  if (tests.length === 0) return null;
  const from = parsePickSource(source);
  return (
    <Panel aria-labelledby="picked-h">
      <PanelHeader
        id="picked-h"
        title={`Picked tests (${tests.length})`}
        description={
          <>
            {from ? <>Preselected from {from.label}. </> : "Preselected from another page. "}
            They run with any scenarios chosen below. Remove any you don&apos;t want.
          </>
        }
        actions={
          <Button size="sm" variant="ghost" onClick={onClear}>
            Clear all
          </Button>
        }
      />
      <ul className="divide-y divide-line" aria-label="Picked tests">
        {tests.map((t) => (
          <li key={t.guid} className="flex items-center gap-3 px-4 py-2">
            <ListChecks aria-hidden className="size-4 shrink-0 text-subtle" />
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm text-fg">{t.name}</span>
              <span className="block truncate text-2xs text-subtle">
                <span className="font-mono">{t.technique_id}</span> · {t.technique_name}
              </span>
            </span>
            <Badge size="sm" tone={t.risk_tier === "intrusive" ? "logged" : "outline"}>
              {t.risk_tier}
            </Badge>
            <button
              type="button"
              onClick={() => onRemove(t.guid)}
              aria-label={`Remove ${t.name}`}
              className="inline-flex size-6 items-center justify-center rounded text-faint hover:bg-hover hover:text-fg"
            >
              <X aria-hidden className="size-3.5" />
            </button>
          </li>
        ))}
      </ul>
      <p className="border-t border-line px-4 py-2 text-2xs text-subtle">{plural(tests.length, "test")} picked. Only tests from the pinned catalog can be picked.</p>
    </Panel>
  );
}
