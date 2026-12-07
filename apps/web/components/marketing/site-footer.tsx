import Link from "next/link";
import { ShieldAlert } from "lucide-react";
import { Wordmark } from "@/components/shell/logo";
import { GITHUB_URL, repoFile } from "@/lib/site";
import { CtaLink } from "./primitives";

const COLUMNS: { title: string; links: { href: string; label: string; external?: boolean }[] }[] = [
  {
    title: "Product",
    links: [
      { href: "/product", label: "Product" },
      { href: "/how-it-works", label: "How it works" },
      { href: "/demo", label: "Demo" },
      { href: "/changelog", label: "Changelog" },
    ],
  },
  {
    title: "Docs",
    links: [
      { href: "/docs", label: "Quickstart" },
      { href: "/docs/lab", label: "Lab guide" },
      { href: "/docs/outcome-classification", label: "Outcome classification" },
      { href: "/docs/copilot", label: "Copilot and MCP" },
    ],
  },
  {
    title: "Project",
    links: [
      { href: "/about", label: "About" },
      { href: "/blog", label: "Blog" },
      { href: GITHUB_URL, label: "GitHub", external: true },
    ],
  },
  {
    title: "Policies",
    links: [
      { href: "/security", label: "Security" },
      { href: "/docs/acceptable-use", label: "Acceptable use" },
      { href: repoFile("SECURITY.md"), label: "Report a vulnerability", external: true },
      { href: repoFile("LICENSE"), label: "Licence", external: true },
    ],
  },
];

export function SiteFooter() {
  return (
    <footer>
      <div className="relative mx-auto max-w-[1200px] border-x border-t border-line px-6 py-16 sm:px-10">
        <div className="flex flex-col items-start justify-between gap-8 md:flex-row md:items-end">
          <div className="max-w-xl">
            <h2 className="text-balance text-[28px] font-semibold leading-tight tracking-[-0.03em] text-fg sm:text-[34px]">
              See the whole loop in two minutes.
            </h2>
            <p className="mt-3 text-[15px] leading-7 text-muted">
              The demo is the real console running in your browser on synthetic data, with a seven-step tour. Nothing to install, and
              nothing leaves the tab.
            </p>
          </div>
          <div className="flex flex-wrap gap-3">
            <CtaLink href="/demo">Try the demo</CtaLink>
            <CtaLink href="/docs" variant="secondary">
              Read the docs
            </CtaLink>
          </div>
        </div>
      </div>
      <div className="border-t border-line">
        <div className="mx-auto grid max-w-[1200px] gap-10 border-x border-line px-6 py-12 sm:px-10 md:grid-cols-[1.4fr_repeat(4,1fr)]">
          <div className="space-y-4">
            <Wordmark className="text-sm" />
            <p className="flex max-w-[16rem] items-start gap-2 text-xs leading-5 text-subtle">
              <ShieldAlert className="mt-0.5 size-3.5 shrink-0 text-logged" aria-hidden />
              For authorised testing only, on machines you own or have written permission to assess.
            </p>
          </div>
          {COLUMNS.map((c) => (
            <nav key={c.title} aria-label={c.title}>
              <h2 className="text-xs font-medium text-fg">{c.title}</h2>
              <ul className="mt-3 space-y-2">
                {c.links.map((l) => (
                  <li key={l.href}>
                    {l.external ? (
                      <a href={l.href} target="_blank" rel="noreferrer" className="text-[13px] text-subtle hover:text-fg">
                        {l.label}
                        <span className="sr-only"> (opens in a new tab)</span>
                      </a>
                    ) : (
                      <Link href={l.href} className="text-[13px] text-subtle hover:text-fg">
                        {l.label}
                      </Link>
                    )}
                  </li>
                ))}
              </ul>
            </nav>
          ))}
        </div>
        <div className="mx-auto flex max-w-[1200px] flex-col gap-2 border-x border-t border-line px-6 py-5 text-xs text-subtle sm:flex-row sm:items-center sm:justify-between sm:px-10">
          <p>© 2026 CyberDitto. All rights reserved. The code is public for review; it is not open source.</p>
          <p>No analytics and no tracking cookies on this site.</p>
        </div>
      </div>
    </footer>
  );
}
