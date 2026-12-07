import type { MetadataRoute } from "next";
import { SITE_URL } from "@/lib/site";

// The marketing site, docs, blog and demo are public. The console routes are
// behind sign-in on a self-hosted instance and have nothing to index.
const CONSOLE = [
  "/overview",
  "/assets",
  "/assessments",
  "/twins",
  "/emulation",
  "/copilot",
  "/attack",
  "/login",
  "/setup",
];

export default function robots(): MetadataRoute.Robots {
  return {
    rules: [{ userAgent: "*", allow: "/", disallow: CONSOLE }],
    sitemap: `${SITE_URL}/sitemap.xml`,
    host: SITE_URL,
  };
}
