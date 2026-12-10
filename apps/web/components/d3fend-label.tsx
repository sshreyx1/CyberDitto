import { ExternalLink } from "lucide-react";
import { cn } from "@cyberditto/ui";
import { attackName, d3fendFor, D3FEND_RELEASE } from "@/lib/d3fend";

/**
 * "Implements D3FEND X (name), which counters ATT&CK Y" for a fix. The
 * "counters" part appears only where D3FEND's own ATT&CK mapping links
 * the two; the D3FEND choice itself is CyberDitto's reviewed label.
 */
export function D3fendLabel({ controlId, attack, className }: { controlId: string; attack?: string | string[]; className?: string }) {
  const l = d3fendFor(controlId, attack);
  if (!l || l.techniques.length === 0) return null;
  return (
    <p
      className={cn("text-2xs leading-4 text-subtle", className)}
      title={`${l.why} Label from CyberDitto's review against MITRE D3FEND ${D3FEND_RELEASE.version}; "counters" only where D3FEND's own ATT&CK mapping agrees.`}
    >
      Implements D3FEND{" "}
      {l.techniques.map((t, i) => (
        <span key={t.id}>
          {i > 0 && " and "}
          <a href={t.url} target="_blank" rel="noreferrer noopener" className="text-muted underline decoration-line-strong underline-offset-2 hover:text-fg">
            <span className="font-mono">{t.id}</span> ({t.name})
            <ExternalLink aria-hidden className="ml-0.5 inline size-2.5" />
            <span className="sr-only"> (opens in a new tab)</span>
          </a>
        </span>
      ))}
      {l.counters.length > 0 && (
        <>
          , which counters ATT&amp;CK{" "}
          {l.counters.map((c, i) => (
            <span key={c.attack}>
              {i > 0 && ", "}
              <span className="font-mono">{c.attack}</span> ({attackName(c.attack)})
            </span>
          ))}
        </>
      )}
      .
    </p>
  );
}
