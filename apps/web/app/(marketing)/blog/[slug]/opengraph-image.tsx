import { POSTS } from "@/lib/content";
import { formatLongDate } from "@/lib/dates";
import { OG_CONTENT_TYPE, OG_SIZE, ogImage } from "@/lib/og";

export const alt = "CyberDitto blog post";
export const size = OG_SIZE;
export const contentType = OG_CONTENT_TYPE;

export function generateStaticParams() {
  return POSTS.map((p) => ({ slug: p.slug }));
}

export default async function Image({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const post = POSTS.find((p) => p.slug === slug);
  return ogImage({
    eyebrow: post ? `Blog · ${formatLongDate(post.date)}` : "Blog",
    title: post?.title ?? "CyberDitto blog",
    subtitle: post?.summary,
  });
}
