import path from "node:path";
import type { NextConfig } from "next";
import createMDX from "@next/mdx";

// The API origin the console calls; empty means same origin (behind the
// reverse proxy in deploy/caddy).
const apiOrigin = (() => {
  const raw = process.env.NEXT_PUBLIC_API_URL ?? (process.env.NODE_ENV === "production" ? "" : "http://localhost:8080");
  try {
    return raw ? new URL(raw).origin : "";
  } catch {
    return "";
  }
})();

// Next.js inlines its bootstrap scripts and the theme script, hence
// 'unsafe-inline' for scripts and styles; everything else is same-origin.
// Production only: the dev server needs eval and websockets for HMR.
const csp = [
  "default-src 'self'",
  "script-src 'self' 'unsafe-inline'",
  "style-src 'self' 'unsafe-inline'",
  "img-src 'self' data: blob:",
  "font-src 'self'",
  `connect-src 'self'${apiOrigin ? ` ${apiOrigin}` : ""}`,
  "worker-src 'self'",
  "object-src 'none'",
  "base-uri 'self'",
  "form-action 'self'",
  "frame-ancestors 'none'",
].join("; ");

const securityHeaders = [
  { key: "X-Content-Type-Options", value: "nosniff" },
  { key: "X-Frame-Options", value: "DENY" },
  { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
  { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=(), payment=(), usb=()" },
  { key: "Cross-Origin-Opener-Policy", value: "same-origin" },
  ...(process.env.NODE_ENV === "production" ? [{ key: "Content-Security-Policy", value: csp }] : []),
];

const nextConfig: NextConfig = {
  poweredByHeader: false,
  async headers() {
    return [{ source: "/:path*", headers: securityHeaders }];
  },
  reactStrictMode: true,
  // A self-contained server for the container image (deploy/docker/web.Dockerfile).
  // Tracing starts at the monorepo root so packages/ui is included.
  output: "standalone",
  outputFileTracingRoot: path.join(__dirname, "../.."),
  // packages/ui ships TypeScript source; Next compiles it with the app.
  transpilePackages: ["@cyberditto/ui"],
  // Docs pages and blog posts are MDX files under content/, imported by
  // their routes (docs/adr/0018-website-and-demo.md).
  pageExtensions: ["ts", "tsx", "mdx"],
  turbopack: {
    resolveAlias: {
      // The offline demo's worker runs only in the browser; msw/browser has
      // no Node build, so server bundles get a stub.
      "msw/browser": { browser: "./node_modules/msw/lib/browser/index.js", default: "./lib/demo/msw-server-stub.ts" },
    },
  },
};

// Plugins are given by name so Turbopack can load them.
const withMDX = createMDX({
  options: {
    remarkPlugins: [["remark-gfm", {}]],
  },
});

export default withMDX(nextConfig);
