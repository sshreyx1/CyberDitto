import type { Metadata } from "next";
import { Badge } from "@cyberditto/ui";
import { Section, SectionHeading } from "@/components/marketing/primitives";
import { formatLongDate } from "@/lib/dates";
import { GITHUB_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Changelog",
  description: "What changed in CyberDitto, and when. Taken from the repository's commit history.",
  alternates: { canonical: "/changelog" },
};

interface Entry {
  date: string;
  title: string;
  tags: string[];
  items: string[];
}

// Written from `git log` on the main line of development. Dates are commit
// dates; nothing here is a release, because there has not been one yet.
const ENTRIES: Entry[] = [
  {
    date: "2026-12-08",
    title: "Website, docs and an offline demo",
    tags: ["web", "docs"],
    items: [
      "This site: product pages, documentation with static search, and a blog.",
      "An offline demo of the real console on synthetic data, served by a mock service worker in your browser, with a guided tour.",
    ],
  },
  {
    date: "2026-12-08",
    title: "Ditto Copilot and a read-only MCP server",
    tags: ["copilot", "api", "web"],
    items: [
      "A self-trained intent router picks read-only tools; every claim cites a numbered record and citations are checked after generation.",
      "Optional local model through Ollama on loopback; a template narrator answers when no model is configured. No hosted model API.",
      "Run proposals from the Copilot become pending approvals that an approver must accept.",
      "Read-only MCP server over stdio with read-scoped, revocable API tokens.",
      "Twin fidelity reports and per-test evidence in the console.",
      "Next.js upgraded to 16.4.6 for a security fix.",
    ],
  },
  {
    date: "2026-12-07",
    title: "Real twins on QEMU/KVM",
    tags: ["lab", "security"],
    items: [
      "Lab daemon, twin agent and an Ed25519-signed job protocol with a closed set of job kinds.",
      "Twins run under QEMU/KVM in a container with UEFI Secure Boot, a virtual TPM and restricted user networking, from an unattended golden image build.",
      "Measured fidelity: settings applied to the twin, re-collected inside it, and compared.",
      "Outcomes classified blocked, detected, logged or missed from the twin's own Defender, Security and PowerShell logs.",
      "A doctor that checks and prepares a machine for CyberDitto, and a lab setup guide.",
    ],
  },
  {
    date: "2026-12-07",
    title: "A redesigned console",
    tags: ["web"],
    items: [
      "Shared design system, sidebar shell, command palette, and dark and light themes.",
      "Overview dashboard with an ATT&CK coverage heatmap.",
      "Playwright and axe smoke tests against a mocked API.",
    ],
  },
  {
    date: "2026-11-23",
    title: "Collector, assessment, emulation and remediation",
    tags: ["collector", "engine", "lab", "api", "web"],
    items: [
      "Read-only, consent-gated Go collector covering 20 configuration categories, with account-name pseudonymisation.",
      "Native compliance engine with 28 controls, severity-weighted posture scoring, history and diffs.",
      "Pinned Atomic Red Team catalog with a destructive-test denylist; runs gated by a preflight policy engine, with a kill switch.",
      "Gaps prioritised by joining failed controls with attack evidence.",
      "Remediation bundles with dry run, verify and rollback; exports as JSON, SARIF and ATT&CK Navigator layers.",
      "Twin lifecycle with live progress, using the fake lab provider.",
    ],
  },
  {
    date: "2026-11-11",
    title: "Authentication and audit",
    tags: ["api", "security"],
    items: [
      "Postgres-backed accounts with row-level security and Argon2id password hashing.",
      "Hash-chained, per-workspace audit log.",
      "Session cookies, origin-based CSRF checks and first-run setup.",
    ],
  },
  {
    date: "2026-11-10",
    title: "A fresh start",
    tags: ["repo"],
    items: [
      "New repository with CI, secret scanning, vulnerability checks and a commit-message policy.",
      "Threat model, architecture notes and the first decision records.",
      "Licensed all rights reserved: the code is public for review, not open source.",
    ],
  },
];

export default function ChangelogPage() {
  return (
    <Section>
      <SectionHeading
        as="h1"
        eyebrow="Changelog"
        title="What changed, and when."
        lede={
          <>
            Grouped from the{" "}
            <a href={`${GITHUB_URL}/commits/main`} target="_blank" rel="noreferrer" className="text-fg underline underline-offset-4">
              commit history
              <span className="sr-only"> (opens on GitHub in a new tab)</span>
            </a>
            . There is no tagged release yet.
          </>
        }
      />
      <ol className="mt-14 border-t border-line">
        {ENTRIES.map((e) => (
          <li key={e.title} className="grid gap-4 border-b border-line py-10 md:grid-cols-[12rem_1fr] md:gap-10">
            <div>
              <time dateTime={e.date} className="font-mono text-xs text-subtle md:sticky md:top-20">
                {formatLongDate(e.date)}
              </time>
            </div>
            <div className="max-w-[44rem]">
              <h2 className="text-xl font-semibold tracking-[-0.02em] text-fg">{e.title}</h2>
              <div className="mt-3 flex flex-wrap gap-1.5">
                {e.tags.map((t) => (
                  <Badge key={t} size="sm" tone="outline">
                    {t}
                  </Badge>
                ))}
              </div>
              <ul className="mt-5 space-y-2.5">
                {e.items.map((it) => (
                  <li key={it} className="flex gap-3 text-[15px] leading-7 text-muted">
                    <span aria-hidden className="mt-[13px] h-px w-3 shrink-0 bg-line-strong" />
                    {it}
                  </li>
                ))}
              </ul>
            </div>
          </li>
        ))}
      </ol>
    </Section>
  );
}
