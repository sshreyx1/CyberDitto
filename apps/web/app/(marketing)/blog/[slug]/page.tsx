import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { CtaLink } from "@/components/marketing/primitives";
import { POSTS } from "@/lib/content";
import { formatLongDate } from "@/lib/dates";

export const dynamicParams = false;

export function generateStaticParams() {
  return POSTS.map((p) => ({ slug: p.slug }));
}

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  const { slug } = await params;
  const post = POSTS.find((p) => p.slug === slug);
  if (!post) return {};
  return {
    title: post.title,
    description: post.summary,
    alternates: { canonical: `/blog/${post.slug}` },
    openGraph: { type: "article", publishedTime: post.date, title: post.title, description: post.summary },
  };
}

export default async function BlogPost({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const post = POSTS.find((p) => p.slug === slug);
  if (!post) notFound();
  const { default: Body } = await post.load();
  return (
    <div className="mx-auto max-w-[1200px] border-x border-t border-line px-6 py-16 sm:px-10 lg:py-20">
      <article className="mx-auto max-w-[44rem]">
        <Link href="/blog" className="inline-flex items-center gap-1.5 text-xs text-subtle hover:text-fg">
          <ArrowLeft className="size-3.5" aria-hidden /> All posts
        </Link>
        <header className="mt-8 border-b border-line pb-8">
          <time dateTime={post.date} className="font-mono text-xs text-subtle">
            {formatLongDate(post.date)}
          </time>
          <h1 className="mt-3 text-balance text-[34px] font-semibold leading-[1.1] tracking-[-0.03em] text-fg sm:text-[42px]">{post.title}</h1>
          <p className="mt-4 text-[17px] leading-8 text-muted">{post.summary}</p>
        </header>
        <div className="mt-8">
          <Body />
        </div>
        <footer className="mt-14 flex flex-wrap items-center justify-between gap-4 border-t border-line pt-8">
          <p className="text-sm text-muted">See it on synthetic data, in your browser.</p>
          <CtaLink href="/demo">Try the demo</CtaLink>
        </footer>
      </article>
    </div>
  );
}
