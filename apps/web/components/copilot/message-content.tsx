import Link from "next/link";
import type { CopilotEvidence } from "@/lib/api";

// Renders an answer with its [E#] citations as chips linking to the cited
// record. A citation the server couldn't verify arrives as [unverified].
export function MessageContent({ text, evidence }: { text: string; evidence: CopilotEvidence[] }) {
  const byId = new Map(evidence.map((e) => [e.id, e]));
  const parts = text.split(/(\[E\d+\]|\[unverified\])/g);
  return (
    <p className="whitespace-pre-wrap text-sm leading-relaxed">
      {parts.map((part, i) => {
        const m = /^\[(E\d+)\]$/.exec(part);
        if (m) {
          const ev = byId.get(m[1] ?? "");
          if (!ev) return <span key={i}>{part}</span>;
          const chip = (
            <span
              title={`${ev.title}: ${ev.detail}`}
              className="mx-0.5 inline-block rounded border border-sky-500/30 bg-sky-500/10 px-1 font-mono text-[11px] text-sky-300"
            >
              {ev.id}
            </span>
          );
          return ev.link ? (
            <Link key={i} href={ev.link} className="hover:opacity-80">
              {chip}
            </Link>
          ) : (
            <span key={i}>{chip}</span>
          );
        }
        if (part === "[unverified]") {
          return (
            <span
              key={i}
              title="The answer cited evidence that doesn't exist; this claim is not backed by a record."
              className="mx-0.5 inline-block rounded border border-amber-500/30 bg-amber-500/10 px-1 font-mono text-[11px] text-amber-300"
            >
              unverified
            </span>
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
    <ul className="space-y-1 text-xs text-zinc-400">
      {evidence.map((e) => (
        <li key={e.id} className="flex gap-2">
          <span className="font-mono text-sky-300">{e.id}</span>
          <span>
            {e.link ? (
              <Link href={e.link} className="text-zinc-200 hover:underline">
                {e.title}
              </Link>
            ) : (
              <span className="text-zinc-200">{e.title}</span>
            )}{" "}
            <span className="text-zinc-500">({e.kind})</span> {e.detail}
          </span>
        </li>
      ))}
    </ul>
  );
}
