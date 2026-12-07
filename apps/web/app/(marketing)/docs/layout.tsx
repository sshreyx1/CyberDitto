import { DocsNav, type NavGroup } from "@/components/docs/docs-nav";
import { DOC_SECTIONS, DOCS, docHref } from "@/lib/content";
import { searchIndex } from "@/lib/docs-index";

export default function DocsLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  const groups: NavGroup[] = DOC_SECTIONS.map((section) => ({
    section,
    items: DOCS.filter((d) => d.section === section).map((d) => ({ href: docHref(d.slug), title: d.title })),
  }));
  return (
    <div className="mx-auto grid max-w-[1200px] border-x border-t border-line lg:grid-cols-[240px_minmax(0,1fr)]">
      <aside className="border-b border-line px-6 py-6 lg:sticky lg:top-14 lg:h-[calc(100dvh-3.5rem)] lg:overflow-y-auto lg:border-b-0 lg:border-r lg:px-4 lg:py-8">
        <DocsNav groups={groups} index={searchIndex()} />
      </aside>
      <div className="min-w-0">{children}</div>
    </div>
  );
}
