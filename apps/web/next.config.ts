import type { NextConfig } from "next";
import createMDX from "@next/mdx";

const nextConfig: NextConfig = {
  reactStrictMode: true,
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
