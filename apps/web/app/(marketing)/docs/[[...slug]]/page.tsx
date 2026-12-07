import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, ArrowRight, Pencil } from "lucide-react";
import { DOCS, docHref } from "@/lib/content";
import { headingsFor } from "@/lib/docs-index";
import { repoFile } from "@/lib/site";

export const dynamicParams = false;

export function generateStaticParams() {
  return DOCS.map((d) => ({ slug: d.slug ? [d.slug] : [] }));
}

function find(slug: string[] | undefined) {
  const key = slug?.join("/") ?? "";
  return DOCS.find((d) => d.slug === key);
}

export async function generateMetadata({ params }: { params: Promise<{ slug?: string[] }> }): Promise<Metadata> {
  const doc = find((await params).slug);
  if (!doc) return {};
  return {
    title: doc.slug ? `${doc.title} · Docs` : "Docs",
    description: doc.description,
    alternates: { canonical: docHref(doc.slug) },
  };
}

export default async function DocPage({ params }: { params: Promise<{ slug?: string[] }> }) {
  const doc = find((await params).slug);
  if (!doc) notFound();
  const { default: Body } = await doc.load();
  const headings = headingsFor(doc.file);
  const i = DOCS.indexOf(doc);
  const prev = DOCS[i - 1];
  const next = DOCS[i + 1];

  return (
    <div className="grid xl:grid-cols-[minmax(0,1fr)_200px]">
      <article className="min-w-0 px-6 py-10 sm:px-10 lg:px-14 lg:py-14">
        <p className="mb-3 font-mono text-2xs uppercase tracking-[0.12em] text-subtle">{doc.section}</p>
        <div className="max-w-[46rem]">
          <Body />
        </div>
        <nav aria-label="Previous and next page" className="mt-16 grid max-w-[46rem] gap-3 border-t border-line pt-8 sm:grid-cols-2">
          {prev ? (
            <Link href={docHref(prev.slug)} className="group rounded-md border border-line p-4 hover:bg-hover">
              <span className="flex items-center gap-1.5 text-2xs text-subtle">
                <ArrowLeft className="size-3" aria-hidden /> Previous
              </span>
              <span className="mt-1 block text-sm font-medium text-fg">{prev.title}</span>
            </Link>
          ) : (
            <span />
          )}
          {next && (
            <Link href={docHref(next.slug)} className="group rounded-md border border-line p-4 text-right hover:bg-hover">
              <span className="flex items-center justify-end gap-1.5 text-2xs text-subtle">
                Next <ArrowRight className="size-3" aria-hidden />
              </span>
              <span className="mt-1 block text-sm font-medium text-fg">{next.title}</span>
            </Link>
          )}
        </nav>
      </article>
      <aside className="hidden border-l border-line px-5 py-14 xl:block">
        <div className="sticky top-24">
          {headings.length > 0 && (
            <nav aria-label="On this page">
              <h2 className="font-mono text-2xs uppercase tracking-[0.12em] text-subtle">On this page</h2>
              <ul className="mt-3 space-y-1.5">
                {headings.map((h) => (
                  <li key={h.id} className={h.level === 3 ? "pl-3" : undefined}>
                    <a href={`#${h.id}`} className="block text-xs leading-5 text-subtle hover:text-fg">
                      {h.text}
                    </a>
                  </li>
                ))}
              </ul>
            </nav>
          )}
          <a
            href={repoFile(`apps/web/content/docs/${doc.file}`)}
            target="_blank"
            rel="noreferrer"
            className="mt-8 inline-flex items-center gap-1.5 text-xs text-subtle hover:text-fg"
          >
            <Pencil className="size-3" aria-hidden /> View source
            <span className="sr-only"> (opens on GitHub in a new tab)</span>
          </a>
        </div>
      </aside>
    </div>
  );
}
