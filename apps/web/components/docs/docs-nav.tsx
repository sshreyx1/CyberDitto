"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import { Search } from "lucide-react";
import { cn, Kbd } from "@cyberditto/ui";
import type { SearchEntry } from "@/lib/docs-index";

export interface NavGroup {
  section: string;
  items: { href: string; title: string }[];
}

function score(entry: SearchEntry, terms: string[]): number {
  const h = entry.heading.toLowerCase();
  const p = entry.page.toLowerCase();
  const t = entry.text.toLowerCase();
  let s = 0;
  for (const term of terms) {
    if (h.includes(term)) s += 5;
    else if (p.includes(term)) s += 3;
    else if (t.includes(term)) s += 1;
    else return 0;
  }
  return s;
}

function snippet(text: string, term: string): string {
  const i = text.toLowerCase().indexOf(term);
  if (i < 0) return text.slice(0, 110);
  const start = Math.max(0, i - 40);
  return `${start > 0 ? "…" : ""}${text.slice(start, start + 120)}…`;
}

/** Static, in-browser search over the docs (no server, no hosted model). */
function DocsSearch({ index }: { index: SearchEntry[] }) {
  const [q, setQ] = useState("");
  const [active, setActive] = useState(0);
  const router = useRouter();
  const inputRef = useRef<HTMLInputElement>(null);
  const listId = useId();
  const terms = q.trim().toLowerCase().split(/\s+/).filter(Boolean);
  const results = useMemo(
    () =>
      terms.length === 0
        ? []
        : index
            .map((e) => ({ e, s: score(e, terms) }))
            .filter((r) => r.s > 0)
            .sort((a, b) => b.s - a.s)
            .slice(0, 8)
            .map((r) => r.e),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- terms derives from q
    [q, index],
  );

  useEffect(() => {
    function onKey(e: KeyboardEvent) {
      if (e.key === "/" && !(e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement)) {
        e.preventDefault();
        inputRef.current?.focus();
      }
    }
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  return (
    <div className="relative">
      <label className="flex h-9 items-center gap-2 rounded-md border border-line-strong bg-surface px-2.5 text-sm focus-within:outline focus-within:outline-2 focus-within:outline-ring">
        <Search className="size-3.5 shrink-0 text-subtle" aria-hidden />
        <span className="sr-only">Search the docs</span>
        <input
          ref={inputRef}
          type="search"
          role="combobox"
          aria-expanded={results.length > 0}
          aria-controls={listId}
          aria-autocomplete="list"
          aria-activedescendant={results.length > 0 ? `${listId}-${active}` : undefined}
          value={q}
          onChange={(e) => {
            setQ(e.target.value);
            setActive(0);
          }}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown") {
              e.preventDefault();
              setActive((a) => Math.min(a + 1, results.length - 1));
            } else if (e.key === "ArrowUp") {
              e.preventDefault();
              setActive((a) => Math.max(a - 1, 0));
            } else if (e.key === "Enter" && results[active]) {
              router.push(results[active]!.href);
              setQ("");
            } else if (e.key === "Escape") {
              setQ("");
            }
          }}
          placeholder="Search docs"
          className="min-w-0 flex-1 bg-transparent text-sm text-fg placeholder:text-faint focus:outline-none"
        />
        <Kbd aria-hidden>/</Kbd>
      </label>
      {terms.length > 0 && (
        <ul
          id={listId}
          role="listbox"
          aria-label="Search results"
          className="absolute left-0 right-0 top-11 z-30 max-h-[60vh] overflow-auto rounded-md border border-line-strong bg-raised p-1 shadow-pop"
        >
          {results.length === 0 ? (
            <li className="px-2.5 py-2 text-xs text-subtle" role="presentation">
              No matches.
            </li>
          ) : (
            results.map((r, i) => (
              <li key={r.href} id={`${listId}-${i}`} role="option" aria-selected={i === active}>
                <Link
                  href={r.href}
                  onClick={() => setQ("")}
                  className={cn("block rounded-[5px] px-2.5 py-2", i === active ? "bg-active" : "hover:bg-hover")}
                  tabIndex={-1}
                >
                  <span className="block text-xs font-medium text-fg">
                    {r.heading}
                    {r.heading !== r.page && <span className="font-normal text-subtle"> · {r.page}</span>}
                  </span>
                  <span className="mt-0.5 block text-2xs leading-4 text-subtle">{snippet(r.text, terms[0]!)}</span>
                </Link>
              </li>
            ))
          )}
        </ul>
      )}
    </div>
  );
}

export function DocsNav({ groups, index }: { groups: NavGroup[]; index: SearchEntry[] }) {
  const pathname = usePathname();
  return (
    <div className="space-y-6">
      <DocsSearch index={index} />
      <nav aria-label="Docs">
        {groups.map((g) => (
          <div key={g.section} className="mb-6">
            <h2 className="mb-2 px-2.5 font-mono text-2xs uppercase tracking-[0.12em] text-subtle">{g.section}</h2>
            <ul className="space-y-0.5">
              {g.items.map((i) => {
                const current = pathname === i.href;
                return (
                  <li key={i.href}>
                    <Link
                      href={i.href}
                      aria-current={current ? "page" : undefined}
                      className={cn(
                        "relative block rounded-md px-2.5 py-1.5 text-[13px] transition-colors duration-100",
                        current ? "bg-active font-medium text-fg" : "text-muted hover:bg-hover hover:text-fg",
                      )}
                    >
                      {current && <span aria-hidden className="absolute inset-y-1.5 left-0 w-0.5 rounded-full bg-accent" />}
                      {i.title}
                    </Link>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>
    </div>
  );
}
