import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Section, SectionHeading } from "@/components/marketing/primitives";
import { POSTS } from "@/lib/content";
import { formatLongDate } from "@/lib/dates";

export const metadata: Metadata = {
  title: "Blog",
  description: "Notes on building CyberDitto: digital twins, evidence-based outcomes and a safe attack lab.",
  alternates: { canonical: "/blog" },
};

export default function BlogIndex() {
  return (
    <Section>
      <SectionHeading as="h1" eyebrow="Blog" title="Notes from the build." lede="Why the product works the way it does, written from the design records in the repository." />
      <ul className="mt-14 divide-y divide-line border-y border-line">
        {POSTS.map((p) => (
          <li key={p.slug}>
            <Link href={`/blog/${p.slug}`} className="group grid gap-2 py-7 sm:grid-cols-[10rem_1fr_auto] sm:items-baseline sm:gap-8">
              <time dateTime={p.date} className="font-mono text-xs text-subtle">
                {formatLongDate(p.date)}
              </time>
              <span>
                <span className="block text-lg font-medium tracking-tight text-fg group-hover:underline group-hover:underline-offset-4">{p.title}</span>
                <span className="mt-1.5 block max-w-2xl text-[15px] leading-7 text-muted">{p.summary}</span>
              </span>
              <ArrowRight className="hidden size-4 text-faint transition-transform duration-150 group-hover:translate-x-0.5 group-hover:text-fg sm:block" aria-hidden />
            </Link>
          </li>
        ))}
      </ul>
    </Section>
  );
}
