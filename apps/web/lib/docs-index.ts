import "server-only";
import fs from "node:fs";
import path from "node:path";
import { slugify } from "@/mdx-components";
import { DOCS, docHref } from "./content";

// Build-time index of the docs: headings for each page's table of contents,
// and plain-text sections for the in-browser search. Read from the MDX
// sources when pages are statically generated; nothing is fetched at runtime.

export interface DocHeading {
  id: string;
  text: string;
  level: 2 | 3;
}

export interface SearchEntry {
  href: string;
  page: string;
  heading: string;
  text: string;
}

function source(file: string): string {
  return fs.readFileSync(path.join(process.cwd(), "content", "docs", file), "utf8");
}

function plain(md: string): string {
  return md
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    // Markdown syntax only: keep `_` and `-` inside words (os_denied, re-test).
    .replace(/\*\*|__|[*>|#]|-{3,}|(^|\s)-(?=\s)/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

export function headingsFor(file: string): DocHeading[] {
  const out: DocHeading[] = [];
  let inCode = false;
  for (const line of source(file).split(/\r?\n/)) {
    if (line.startsWith("```")) inCode = !inCode;
    if (inCode) continue;
    const m = /^(##|###) (.+)$/.exec(line);
    if (m) out.push({ id: slugify(m[2]!.replace(/`/g, "")), text: m[2]!.replace(/`/g, ""), level: m[1] === "##" ? 2 : 3 });
  }
  return out;
}

export function searchIndex(): SearchEntry[] {
  const entries: SearchEntry[] = [];
  for (const doc of DOCS) {
    const parts = source(doc.file).split(/\r?\n(?=## )/);
    parts.forEach((part, i) => {
      const heading = i === 0 ? doc.title : (/^## (.+)/.exec(part)?.[1] ?? doc.title).replace(/`/g, "");
      const body = i === 0 ? part.replace(/^# .+$/m, "") : part.replace(/^## .+$/m, "");
      entries.push({
        href: i === 0 ? docHref(doc.slug) : `${docHref(doc.slug)}#${slugify(heading)}`,
        page: doc.title,
        heading,
        text: plain(body).slice(0, 600),
      });
    });
  }
  return entries;
}
