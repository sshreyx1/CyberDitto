import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import { Tooltip } from "@cyberditto/ui";
import type { CopilotEvidence } from "@/lib/api";

const chip =
  "mx-0.5 inline-flex h-[18px] items-center rounded-[4px] border px-1 align-[1px] font-mono text-2xs font-medium leading-none transition-colors";

/**
 * An answer with its [E#] citations rendered as chips that link to the cited
 * record. A citation the server could not verify arrives as [unverified].
 */
export function MessageContent({ text, evidence }: { text: string; evidence: CopilotEvidence[] }) {
  const byId = new Map(evidence.map((e) => [e.id, e]));
  const parts = text.split(/(\[E\d+\]|\[unverified\])/g);
  return (
    <p className="whitespace-pre-wrap text-sm leading-6 text-fg">
      {parts.map((part, i) => {
        const m = /^\[(E\d+)\]$/.exec(part);
        if (m) {
          const ev = byId.get(m[1] ?? "");
          if (!ev) return <span key={i}>{part}</span>;
          const label = <span className={`${chip} border-accent/30 bg-accent-soft text-accent hover:border-accent/60`}>{ev.id}</span>;
          return (
            <Tooltip key={i} content={`${ev.title}: ${ev.detail}`}>
              {ev.link ? (
                <Link href={ev.link} aria-label={`Evidence ${ev.id}: ${ev.title}`}>
                  {label}
                </Link>
              ) : (
                <span tabIndex={0}>{label}</span>
              )}
            </Tooltip>
          );
        }
        if (part === "[unverified]") {
          return (
            <Tooltip key={i} content="The answer cited a record that does not exist, so this claim is not backed by evidence.">
              <span tabIndex={0} className={`${chip} border-detected/30 bg-detected/10 text-detected`}>
                unverified
              </span>
            </Tooltip>
          );
        }
        return <span key={i}>{part}</span>;
      })}
    </p>
  );
}

export function EvidenceList({ evidence }: { evidence: CopilotEvidence[] }) {
  if (evidence.length === 0) return null;
  return (
    <ol className="divide-y divide-line overflow-hidden rounded-md border border-line">
      {evidence.map((e) => {
        const body = (
          <>
            <span className="w-7 shrink-0 font-mono text-2xs font-medium text-accent">{e.id}</span>
            <span className="min-w-0 flex-1">
              <span className="flex items-center gap-1.5 text-xs text-fg">
                <span className="truncate">{e.title}</span>
                <span className="shrink-0 text-2xs text-faint">{e.kind}</span>
              </span>
              {e.detail && <span className="mt-0.5 block text-xs text-subtle">{e.detail}</span>}
            </span>
            {e.link && <ArrowUpRight className="size-3.5 shrink-0 text-faint group-hover:text-fg" aria-hidden />}
          </>
        );
        return (
          <li key={e.id}>
            {e.link ? (
              <Link href={e.link} className="group flex gap-2 px-2.5 py-2 hover:bg-hover">
                {body}
              </Link>
            ) : (
              <div className="flex gap-2 px-2.5 py-2">{body}</div>
            )}
          </li>
        );
      })}
    </ol>
  );
}
