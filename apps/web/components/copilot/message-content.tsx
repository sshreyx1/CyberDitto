import Link from "next/link";
import type { ReactNode } from "react";
import { ArrowUpRight, TrendingDown, TrendingUp, Repeat } from "lucide-react";
import { StatusPill, Tooltip } from "@cyberditto/ui";
import type { CopilotEvidence } from "@/lib/api";
import { FINDING_STATUS, OUTCOME, SEVERITY, type StatusMeta } from "@/lib/status";

const chip =
  "mx-0.5 inline-flex h-[18px] items-center rounded-[4px] border px-1 align-[1px] font-mono text-2xs font-medium leading-none transition-colors";

/** A list item: its first line, then any indented lines under it. */
export interface Item {
  text: string;
  sub: string[];
}

type Block =
  | { kind: "p"; text: string; sub: string[] }
  | { kind: "h"; text: string }
  | { kind: "ul" | "ol"; items: Item[] }
  | { kind: "code"; text: string };

/**
 * Splits an answer into blocks. Only the small subset of Markdown the
 * model is asked to use is understood: paragraphs, ### headings, - and 1.
 * lists, ``` code fences, **bold** and `code`. Anything else stays text,
 * and nothing is ever rendered as HTML.
 *
 * Ditto's composed answers put detail on its own line: under a list item
 * (indented) and under a summary paragraph. Those lines are kept apart
 * so they can be shown as secondary text.
 */
export function parseBlocks(text: string): Block[] {
  const blocks: Block[] = [];
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  let para: string[] = [];
  const flush = () => {
    if (para.length) blocks.push({ kind: "p", text: para[0] ?? "", sub: para.slice(1) });
    para = [];
  };
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i] ?? "";
    const t = line.trim();
    if (t.startsWith("```")) {
      flush();
      const code: string[] = [];
      for (i++; i < lines.length && !(lines[i] ?? "").trim().startsWith("```"); i++) code.push(lines[i] ?? "");
      blocks.push({ kind: "code", text: code.join("\n") });
      continue;
    }
    if (t === "") {
      flush();
      continue;
    }
    const heading = /^#{1,4}\s+(.*)$/.exec(t);
    if (heading) {
      flush();
      blocks.push({ kind: "h", text: heading[1] ?? "" });
      continue;
    }
    const bullet = /^[-*•]\s+(.*)$/.exec(t);
    const numbered = /^\d+[.)]\s+(.*)$/.exec(t);
    if (bullet || numbered) {
      flush();
      const kind = bullet ? "ul" : "ol";
      const item = { text: (bullet ?? numbered)![1] ?? "", sub: [] };
      const last = blocks[blocks.length - 1];
      if (last && last.kind === kind) last.items.push(item);
      else blocks.push({ kind, items: [item] });
      continue;
    }
    // An indented line under a list item belongs to that item.
    const last = blocks[blocks.length - 1];
    if (/^\s{2,}/.test(line) && para.length === 0 && last && (last.kind === "ul" || last.kind === "ol")) {
      last.items[last.items.length - 1]!.sub.push(t);
      continue;
    }
    para.push(t);
  }
  flush();
  return blocks;
}

function Citation({ id, evidence }: { id: string; evidence: Map<string, CopilotEvidence> }) {
  const ev = evidence.get(id);
  if (!ev) return <span>[{id}]</span>;
  const label = <span className={`${chip} border-accent/30 bg-accent-soft text-accent hover:border-accent/60`}>{ev.id}</span>;
  return (
    <Tooltip content={`${ev.title}: ${ev.detail}`}>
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

const CHANGE: Record<string, StatusMeta> = {
  regressed: { label: "Regressed", tone: "missed", icon: <TrendingDown /> },
  improved: { label: "Improved", tone: "blocked", icon: <TrendingUp /> },
  changed: { label: "Changed", tone: "outline", icon: <Repeat /> },
};

/** A `code` span holding a severity, status or outcome word reads as a tag. */
function tagMeta(word: string): StatusMeta | undefined {
  const w = word.trim().toLowerCase();
  return (
    (SEVERITY as Record<string, StatusMeta>)[w] ??
    (OUTCOME as Record<string, StatusMeta>)[w] ??
    (FINDING_STATUS as Record<string, StatusMeta>)[w] ??
    CHANGE[w]
  );
}

/** Inline formatting: citations, **bold**, `code` and status tags. */
function Inline({ text, evidence }: { text: string; evidence: Map<string, CopilotEvidence> }) {
  const parts = text.split(/(\[E\d+\]|\[unverified\]|\*\*[^*]+\*\*|`[^`]+`)/g);
  const out: ReactNode[] = [];
  parts.forEach((part, i) => {
    if (!part) return;
    const cite = /^\[(E\d+)\]$/.exec(part);
    if (cite) {
      out.push(<Citation key={i} id={cite[1] ?? ""} evidence={evidence} />);
    } else if (part === "[unverified]") {
      out.push(
        <Tooltip key={i} content="The answer cited a record that does not exist, so this claim is not backed by evidence.">
          <span tabIndex={0} className={`${chip} border-detected/30 bg-detected/10 text-detected`}>
            unverified
          </span>
        </Tooltip>,
      );
    } else if (part.startsWith("**") && part.endsWith("**") && part.length > 4) {
      out.push(
        <strong key={i} className="font-semibold text-fg">
          {part.slice(2, -2)}
        </strong>,
      );
    } else if (part.startsWith("`") && part.endsWith("`") && part.length > 2 && tagMeta(part.slice(1, -1))) {
      const meta = tagMeta(part.slice(1, -1))!;
      out.push(
        <StatusPill
          key={i}
          tone={meta.tone}
          icon={meta.icon}
          label={meta.label}
          title={meta.description}
          className="mx-0.5 h-[18px] align-[1px] text-2xs [&_svg]:size-3"
        />,
      );
    } else if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      out.push(
        <code key={i} className="rounded-[4px] bg-inset px-1 py-px font-mono text-xs text-fg">
          {part.slice(1, -1)}
        </code>,
      );
    } else {
      out.push(<span key={i}>{part}</span>);
    }
  });
  return <>{out}</>;
}

/**
 * One detailed item: the headline (title, tag, citation), the plain line
 * on why it matters, then reference detail (IDs, observed vs expected) in
 * muted type. With a single detail line, a " · " list is reference detail.
 */
function ItemBody({ item, evidence }: { item: Item; evidence: Map<string, CopilotEvidence> }) {
  const sub = item.sub;
  const metaFrom = sub.length >= 2 ? sub.length - 1 : sub.length === 1 && sub[0]!.includes(" · ") ? 0 : sub.length;
  return (
    <>
      <p className="leading-6">
        <Inline text={item.text} evidence={evidence} />
      </p>
      {sub.slice(0, metaFrom).map((line, k) => (
        <p key={k} className="leading-5 text-muted">
          <Inline text={line} evidence={evidence} />
        </p>
      ))}
      {sub.slice(metaFrom).map((line, k) => (
        <p key={`m${k}`} className="mt-1 break-words text-xs leading-5 text-faint">
          <Inline text={line} evidence={evidence} />
        </p>
      ))}
    </>
  );
}

/**
 * An answer rendered as light Markdown, with its [E#] citations as chips
 * that link to the cited record. A citation the server could not verify
 * arrives as [unverified].
 */
export function MessageContent({ text, evidence }: { text: string; evidence: CopilotEvidence[] }) {
  const byId = new Map(evidence.map((e) => [e.id, e]));
  return (
    <div className="space-y-2.5 text-sm leading-6 text-fg">
      {parseBlocks(text).map((b, i) => {
        switch (b.kind) {
          case "h":
            return (
              <p key={i} className="pt-1.5 text-2xs font-medium uppercase tracking-[0.06em] text-faint">
                <Inline text={b.text} evidence={byId} />
              </p>
            );
          case "ul":
          case "ol": {
            const List = b.kind;
            // Items with detail lines read as a stack of compact cards.
            const detailed = b.items.some((it) => it.sub.length > 0);
            if (detailed) {
              return (
                <List key={i} className="divide-y divide-line overflow-hidden rounded-md border border-line">
                  {b.items.map((item, j) => (
                    <li key={j} className="px-3 py-2">
                      <ItemBody item={item} evidence={byId} />
                    </li>
                  ))}
                </List>
              );
            }
            return (
              <List key={i} className={`space-y-1 pl-5 marker:text-faint ${b.kind === "ul" ? "list-disc" : "list-decimal"}`}>
                {b.items.map((item, j) => (
                  <li key={j} className="pl-0.5">
                    <Inline text={item.text} evidence={byId} />
                  </li>
                ))}
              </List>
            );
          }
          case "code":
            return (
              <pre key={i} className="overflow-x-auto rounded-md border border-line bg-inset p-2.5 font-mono text-xs leading-5 text-fg">
                {b.text}
              </pre>
            );
          default:
            return (
              <div key={i}>
                <p>
                  <Inline text={b.text} evidence={byId} />
                </p>
                {b.sub.map((line, j) => (
                  <p key={j} className="text-xs leading-5 text-subtle">
                    <Inline text={line} evidence={byId} />
                  </p>
                ))}
              </div>
            );
        }
      })}
    </div>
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
