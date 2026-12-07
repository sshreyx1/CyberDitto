import type { MetadataRoute } from "next";
import { DOCS, docHref, POSTS } from "@/lib/content";
import { SITE_URL } from "@/lib/site";

// Public pages only. The console, sign-in and setup are not listed (and are
// disallowed in robots.ts).
export default function sitemap(): MetadataRoute.Sitemap {
  const pages = ["/", "/product", "/how-it-works", "/security", "/demo", "/changelog", "/about", "/blog"];
  return [
    ...pages.map((p) => ({ url: `${SITE_URL}${p === "/" ? "" : p}`, changeFrequency: "weekly" as const, priority: p === "/" ? 1 : 0.7 })),
    ...DOCS.map((d) => ({ url: `${SITE_URL}${docHref(d.slug)}`, changeFrequency: "weekly" as const, priority: 0.6 })),
    ...POSTS.map((p) => ({ url: `${SITE_URL}/blog/${p.slug}`, lastModified: p.date, changeFrequency: "yearly" as const, priority: 0.5 })),
  ];
}
