// Facts about the public site, in one place. Nothing here is a claim about
// users, adoption or benchmarks: the project is a portfolio build, all
// rights reserved (docs/adr/0001).

/** Canonical origin for metadata, the sitemap and OG images. */
export const SITE_URL = (process.env.NEXT_PUBLIC_SITE_URL ?? "http://localhost:3000").replace(/\/$/, "");

export const SITE_NAME = "CyberDitto";
export const TAGLINE = "Attack your twin, not your production.";
export const DESCRIPTION =
  "CyberDitto copies a Windows machine's configuration into an isolated lab VM, runs MITRE ATT&CK techniques against the copy, and ranks the fixes by what the attacks actually proved.";

export const GITHUB_URL = "https://github.com/sshreyx1/CyberDitto";
export const repoFile = (path: string) => `${GITHUB_URL}/blob/main/${path}`;
export const repoTree = (path: string) => `${GITHUB_URL}/tree/main/${path}`;

export const MARKETING_NAV = [
  { href: "/product", label: "Product" },
  { href: "/how-it-works", label: "How it works" },
  { href: "/security", label: "Security" },
  { href: "/docs", label: "Docs" },
  { href: "/blog", label: "Blog" },
  { href: "/changelog", label: "Changelog" },
] as const;
