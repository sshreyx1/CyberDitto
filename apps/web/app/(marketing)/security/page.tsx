import type { Metadata } from "next";
import type { ReactNode } from "react";
import Link from "next/link";
import { ArrowRight, ArrowUpRight, Database, EyeOff, FileClock, Gauge, KeyRound, Lock, ShieldCheck, Users } from "lucide-react";
import { CtaLink, Section, SectionHeading } from "@/components/marketing/primitives";
import { InvariantList, Transparency } from "@/components/marketing/sections";
import { GITHUB_URL, repoFile } from "@/lib/site";

export const metadata: Metadata = {
  title: "Security",
  description:
    "The safety invariants enforced in CyberDitto's code, how the lab is isolated, how accounts, data and the Copilot are protected, and how to report a vulnerability.",
  alternates: { canonical: "/security" },
};

function Grid({ items }: { items: { icon: ReactNode; title: string; body: string }[] }) {
  return (
    <ul className="grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-2 lg:grid-cols-3">
      {items.map((c) => (
        <li key={c.title} className="flex gap-3 bg-bg p-5">
          <span aria-hidden className="mt-0.5 text-subtle [&_svg]:size-4">
            {c.icon}
          </span>
          <span>
            <span className="block text-sm font-medium text-fg">{c.title}</span>
            <span className="mt-1 block text-[13px] leading-6 text-subtle">{c.body}</span>
          </span>
        </li>
      ))}
    </ul>
  );
}

const PLATFORM = [
  { icon: <KeyRound />, title: "Passwords and sessions", body: "Argon2id password hashes and server-side sessions in httpOnly, SameSite cookies. No tokens in browser storage." },
  { icon: <ShieldCheck />, title: "Deny by default", body: "Every route checks one capability. Running attacks and applying fixes also need the approver flag, tested for every role." },
  { icon: <Lock />, title: "CSRF and rate limits", body: "State-changing requests must come from an allowed origin. Sign-in and setup are rate limited." },
  { icon: <Database />, title: "Row-level security", body: "Workspace data is isolated by Postgres row-level security, and the app connects as a role that cannot bypass it." },
  { icon: <FileClock />, title: "Hash-chained audit log", body: "Every mutating action is appended to a per-workspace chain whose integrity can be verified." },
  { icon: <Users />, title: "Read-scoped API tokens", body: "Non-browser clients such as the MCP server get read-only tokens, stored hashed and revocable." },
];

const DATA = [
  { icon: <EyeOff />, title: "Collected with consent, read-only", body: "The collector changes nothing and reads no file contents, credentials or browser data. Host and account names can be pseudonymised before upload." },
  { icon: <Gauge />, title: "The Copilot stays local", body: "A self-trained intent router and an optional local model on loopback. No hosted model API and no API key. Names are pseudonymised before any model sees them." },
  { icon: <ShieldCheck />, title: "Tool output is untrusted", body: "The Copilot treats record contents as data. Its citations are checked after generation, and it can only ever create a pending approval." },
];

export default function SecurityPage() {
  return (
    <>
      <Section>
        <SectionHeading
          as="h1"
          eyebrow="Security"
          title="A tool that runs attacks has to be stricter than the machines it tests."
          lede="CyberDitto holds configuration data about real machines and can execute attack tooling. These are the rules it enforces about itself, where they live in the code, and what is not done yet."
        />
        <div className="mt-9 flex flex-wrap gap-3">
          <CtaLink href={repoFile("docs/threat-model.md")} external>
            Read the threat model
          </CtaLink>
          <CtaLink href="/docs/safety" variant="secondary">
            Safety model docs
          </CtaLink>
        </div>
      </Section>

      <Section aria-labelledby="invariants-title">
        <SectionHeading
          eyebrow="Safety invariants"
          title={<span id="invariants-title">Enforced in code, each with a test.</span>}
          lede="None of these is a setting. There is no switch that turns them off, and a change that weakens one fails the Go test suite."
          className="mb-12"
        />
        <InvariantList />
      </Section>

      <Section aria-labelledby="lab-title">
        <div className="grid gap-10 lg:grid-cols-2 lg:gap-14">
          <SectionHeading
            eyebrow="Lab isolation"
            title={<span id="lab-title">The twin can reach its own agent socket and nothing else.</span>}
            lede="Twins run under QEMU/KVM inside a container, with UEFI Secure Boot and a virtual TPM 2.0. The lab daemon starts VMs but holds no signing key, so it cannot create work for the agent."
          />
          <dl className="grid gap-px self-start overflow-hidden rounded-lg border border-line bg-line font-mono text-xs">
            {[
              ["network", "-netdev user,restrict=on: no host, LAN or internet"],
              ["before every run", "labd checks the running VM's real arguments; a signed egress probe must fail"],
              ["agent channel", "mTLS, the agent dials out to a pinned gateway certificate"],
              ["jobs", "Ed25519-signed, one twin, unexpired, not replayed, closed set of kinds"],
              ["state", "copy-on-write disk; every run reverts to the clean snapshot"],
              ["limits", "25 tests, 30 minutes per run, 2 minutes per test; kill switch"],
            ].map(([k, v]) => (
              <div key={k} className="grid gap-1 bg-bg px-4 py-3 sm:grid-cols-[9rem_1fr] sm:gap-4">
                <dt className="text-subtle">{k}</dt>
                <dd className="text-fg">{v}</dd>
              </div>
            ))}
          </dl>
        </div>
      </Section>

      <Section aria-labelledby="platform-title">
        <SectionHeading eyebrow="Platform" title={<span id="platform-title">Accounts, access and audit.</span>} className="mb-12" />
        <Grid items={PLATFORM} />
      </Section>

      <Section aria-labelledby="data-title">
        <SectionHeading eyebrow="Data" title={<span id="data-title">What leaves the machine, and what never does.</span>} className="mb-12" />
        <Grid items={DATA} />
      </Section>

      <Section aria-labelledby="supply-title">
        <SectionHeading
          eyebrow="Supply chain"
          title={<span id="supply-title">Checks you can read, and what is still planned.</span>}
          className="mb-12"
        />
        <Transparency />
      </Section>

      <Section aria-labelledby="gaps-title">
        <div className="grid gap-10 lg:grid-cols-2 lg:gap-14">
          <SectionHeading
            eyebrow="Known gaps"
            title={<span id="gaps-title">Not done yet.</span>}
            lede="Listed here so nobody has to find them by surprise. Each is tracked in the build log in the repository."
          />
          <ul className="space-y-3 self-start">
            {[
              "Two-factor sign-in (TOTP and passkeys) is planned; today it is password and session only.",
              "The sign-in rate limiter is in memory and suited to a single control-plane instance.",
              "A self penetration test against OWASP ASVS level 2, signed releases and an SBOM come with the launch phase.",
              "Outcome classification is heuristic. The rules, their limits and the raw evidence are published so each result can be checked.",
            ].map((t) => (
              <li key={t} className="flex gap-3 rounded-md border border-line bg-surface px-4 py-3 text-[13px] leading-6 text-muted">
                <span aria-hidden className="mt-[9px] h-px w-3 shrink-0 bg-line-strong" />
                {t}
              </li>
            ))}
          </ul>
        </div>
      </Section>

      <Section aria-labelledby="report-title">
        <div className="grid gap-10 lg:grid-cols-2 lg:gap-14">
          <SectionHeading
            eyebrow="Reporting"
            title={<span id="report-title">Found a vulnerability?</span>}
            lede="Please report it privately through GitHub's vulnerability reporting on the repository rather than in a public issue. Good-faith research against the published code is welcome. This is a personal project, so there is no SLA."
          />
          <ul className="space-y-2 self-start">
            {[
              { href: `${GITHUB_URL}/security/advisories/new`, label: "Report a vulnerability", external: true },
              { href: repoFile("SECURITY.md"), label: "SECURITY.md: scope and safe harbour", external: true },
              { href: "/docs/acceptable-use", label: "Acceptable use policy", external: false },
            ].map((l) =>
              l.external ? (
                <li key={l.href}>
                  <a href={l.href} target="_blank" rel="noreferrer" className="flex items-center justify-between rounded-md border border-line px-4 py-3 text-sm text-fg hover:bg-hover">
                    {l.label}
                    <ArrowUpRight className="size-4 text-subtle" aria-hidden />
                    <span className="sr-only"> (opens on GitHub in a new tab)</span>
                  </a>
                </li>
              ) : (
                <li key={l.href}>
                  <Link href={l.href} className="flex items-center justify-between rounded-md border border-line px-4 py-3 text-sm text-fg hover:bg-hover">
                    {l.label}
                    <ArrowRight className="size-4 text-subtle" aria-hidden />
                  </Link>
                </li>
              ),
            )}
          </ul>
        </div>
      </Section>
    </>
  );
}
