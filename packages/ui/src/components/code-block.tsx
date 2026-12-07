"use client";

import { useState, type ReactNode } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "../cn";

/** Monospace block with an optional caption and a copy button. */
export function CodeBlock({
  children,
  caption,
  className,
  copy = true,
  wrap,
}: {
  children: string;
  caption?: ReactNode;
  className?: string;
  copy?: boolean;
  wrap?: boolean;
}) {
  const [copied, setCopied] = useState(false);

  async function onCopy() {
    try {
      await navigator.clipboard.writeText(children);
      setCopied(true);
      setTimeout(() => setCopied(false), 1200);
    } catch {
      // Clipboard can be unavailable (insecure context); the text stays selectable.
    }
  }

  return (
    <div className={cn("group relative overflow-hidden rounded-md border border-line bg-inset", className)}>
      {caption && <div className="border-b border-line px-3 py-1.5 text-2xs font-medium uppercase tracking-[0.04em] text-subtle">{caption}</div>}
      <pre className={cn("overflow-x-auto px-3 py-2.5 font-mono text-xs leading-relaxed text-fg", wrap && "whitespace-pre-wrap break-all")}>
        {children}
      </pre>
      {copy && (
        <button
          type="button"
          onClick={onCopy}
          aria-label={copied ? "Copied" : "Copy to clipboard"}
          className={cn(
            "absolute right-1.5 inline-flex size-6 items-center justify-center rounded-md border border-line bg-surface text-subtle opacity-0 transition-opacity duration-100 hover:text-fg focus-visible:opacity-100 group-hover:opacity-100",
            caption ? "top-9" : "top-1.5",
          )}
        >
          {copied ? <Check className="size-3.5" aria-hidden /> : <Copy className="size-3.5" aria-hidden />}
        </button>
      )}
    </div>
  );
}
