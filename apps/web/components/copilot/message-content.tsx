import Link from "next/link";
import type { ReactNode } from "react";
import { ArrowUpRight } from "lucide-react";
import { Tooltip } from "@cyberditto/ui";
import type { CopilotEvidence } from "@/lib/api";

const chip =
  "mx-0.5 inline-flex h-[18px] items-center rounded-[4px] border px-1 align-[1px] font-mono text-2xs font-medium leading-none transition-colors";

type Block =
  | { kind: "p"; text: string }
  | { kind: "h"; text: string }
  | { kind: "ul" | "ol"; items: string[] }
  | { kind: "code"; text: string };

/**
 * Splits an answer into blocks. Only the small subset of Markdown the
 * model is asked to use is understood: paragraphs, ### headings, - and 1.
 * lists, ``` code fences, **bold** and `code`. Anything else stays text,
 * and nothing is ever rendered as HTML.
 */
export function parseBlocks(text: string): Block[] {
  const blocks: Block[] = [];
  const lines = text.replace(/\r\n/g, "\n").split("\n");
  let para: string[] = [];
  const flush = () => {
    if (para.length) blocks.push({ kind: "p", text: para.join(" ") });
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
      const item = (bullet ?? numbered)![1] ?? "";
      const last = blocks[blocks.length - 1];
      if (last && last.kind === kind) last.items.push(item);
      else blocks.push({ kind, items: [item] });
      continue;
    }
    // A continuation line of a list item (indented) joins that item.
    const last = blocks[blocks.length - 1];
    if (/^\s{2,}/.test(line) && para.length === 0 && last && (last.kind === "ul" || last.kind === "ol")) {
      last.items[last.items.length - 1] += ` ${t}`;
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

/** Inline formatting: citations, **bold** and `code`. */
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
              <p key={i} className="pt-1 font-semibold text-fg">
                <Inline text={b.text} evidence={byId} />
              </p>
            );
          case "ul":
          case "ol": {
            const List = b.kind;
            return (
              <List key={i} className={`space-y-1 pl-5 marker:text-faint ${b.kind === "ul" ? "list-disc" : "list-decimal"}`}>
                {b.items.map((item, j) => (
                  <li key={j} className="pl-0.5">
                    <Inline text={item} evidence={byId} />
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
              <p key={i}>
                <Inline text={b.text} evidence={byId} />
              </p>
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
