import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  reactStrictMode: true,
  // packages/ui ships TypeScript source; Next compiles it with the app.
  transpilePackages: ["@cyberditto/ui"],
};

export default nextConfig;
