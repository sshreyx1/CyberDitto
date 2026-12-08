import type { Metadata } from "next";
import { CtaLink, Eyebrow, Section, SectionHeading } from "@/components/marketing/primitives";
import { GITHUB_URL, repoFile, repoTree } from "@/lib/site";

export const metadata: Metadata = {
  title: "About",
  description: "Why CyberDitto exists, what changed from the first version, where it stands today and what comes next.",
  alternates: { canonical: "/about" },
};

const LESSONS = [
  { was: "Authentication that could be bypassed from the browser.", now: "Server-side sessions, deny-by-default authorisation and a test for every route and role." },
  { was: "Checks that reported a setting as on without reading it.", now: "A collector that records what it could not read as unknown, with the reason, and tests against golden data." },
  { was: "A “twin” that was a stock VM image plus a JSON file.", now: "A twin configured from the snapshot, re-collected inside, and scored on how closely it matches." },
  { was: "State held in memory and lost on restart.", now: "PostgreSQL with row-level security and a hash-chained audit log." },
];

const STATUS: { label: string; state: "done" | "next" | "later"; body: string }[] = [
  { label: "Collect, assess, attack, prioritise, export", state: "done", body: "Built and tested, with the fake provider and with real QEMU/KVM twins." },
  { label: "Local-only Ditto assistant and MCP server", state: "done", body: "Answer quality with a real local model has not been measured yet." },
  { label: "Website, docs and demo", state: "done", body: "This site." },
  { label: "Apply a fix on the twin, then re-test", state: "next", body: "Today the re-test needs a new snapshot from the fixed machine." },
  { label: "Hardening and launch", state: "next", body: "Self penetration test, signed releases with an SBOM, self-host and backup guides, a tagged v2.0.0." },
  { label: "Richer telemetry and Caldera", state: "later", body: "Sysmon or Wazuh evidence for detections, and multi-step adversary operations." },
];

export default function AboutPage() {
  return (
    <>
      <Section>
        <div className="grid gap-12 lg:grid-cols-[1.1fr_0.9fr] lg:gap-16">
          <div>
            <SectionHeading as="h1" eyebrow="About" title="Proof over guesses." />
            <div className="mt-8 max-w-[40rem] space-y-5 text-[15px] leading-7 text-muted">
              <p>
                Configuration scanners are good at listing what is wrong. They are less good at saying which of those things an attacker
                could actually use, so every finding arrives with the same urgency. Testing that on the real machine is the obvious answer
                and the wrong one.
              </p>
              <p>
                CyberDitto tests on a copy instead. It builds a twin of the machine in an isolated lab, runs the same techniques an attacker
                would, and lets what happened decide which fix comes first. Then it does the loop again to show the fix worked.
              </p>
              <p>
                It is a personal portfolio project by one developer, built in public. The repository is public so the code, the tests and
                every design decision can be read. It is licensed all rights reserved, which means it is not open source.
              </p>
            </div>
          </div>
          <aside className="self-start rounded-lg border border-line bg-surface p-6">
            <Eyebrow>Facts</Eyebrow>
            <dl className="mt-4 divide-y divide-line text-sm">
              {[
                ["Started", "November 2026, as a rewrite"],
                ["Licence", "All rights reserved"],
                ["Stack", "Go, PostgreSQL, Next.js, QEMU/KVM"],
                ["Decision records", "18"],
                ["Status", "Pre-release, no tagged version"],
              ].map(([k, v]) => (
                <div key={k} className="flex justify-between gap-4 py-2.5">
                  <dt className="text-subtle">{k}</dt>
                  <dd className="text-right text-fg">{v}</dd>
                </div>
              ))}
            </dl>
            <div className="mt-6 flex flex-col gap-2">
              <CtaLink href={GITHUB_URL} variant="secondary" external className="w-full justify-between">
                Repository
              </CtaLink>
              <CtaLink href={repoTree("docs/adr")} variant="ghost" external className="w-full justify-between">
                Decision records
              </CtaLink>
            </div>
          </aside>
        </div>
      </Section>

      <Section aria-labelledby="v1-title">
        <SectionHeading
          eyebrow="Version 2"
          title={<span id="v1-title">The first version taught what not to do.</span>}
          lede="An earlier prototype shipped with problems that are easy to make and expensive to keep. Version 2 was started from an empty repository, with each of them written down as a requirement."
          className="mb-12"
        />
        <div className="overflow-hidden rounded-lg border border-line">
          <div className="hidden grid-cols-2 border-b border-line bg-sidebar px-5 py-2.5 font-mono text-2xs uppercase tracking-[0.1em] text-subtle sm:grid">
            <span>Then</span>
            <span>Now</span>
          </div>
          <ul className="divide-y divide-line">
            {LESSONS.map((l) => (
              <li key={l.was} className="grid gap-2 px-5 py-4 text-[13px] leading-6 sm:grid-cols-2 sm:gap-8">
                <span className="text-subtle">
                  <span className="sr-only">Then: </span>
                  {l.was}
                </span>
                <span className="text-fg">
                  <span className="sr-only">Now: </span>
                  {l.now}
                </span>
              </li>
            ))}
          </ul>
        </div>
      </Section>

      <Section aria-labelledby="status-title">
        <SectionHeading
          eyebrow="Where it stands"
          title={<span id="status-title">Status and roadmap.</span>}
          lede={
            <>
              Kept in step with the{" "}
              <a href={repoFile("docs/PROGRESS.md")} target="_blank" rel="noreferrer" className="text-fg underline underline-offset-4">
                build log
                <span className="sr-only"> (opens on GitHub in a new tab)</span>
              </a>{" "}
              in the repository. No dates are promised.
            </>
          }
          className="mb-12"
        />
        <ol className="grid gap-px overflow-hidden rounded-lg border border-line bg-line md:grid-cols-2 lg:grid-cols-3">
          {STATUS.map((s) => (
            <li key={s.label} className="bg-bg p-5">
              <p className="font-mono text-2xs uppercase tracking-[0.1em] text-subtle">
                {s.state === "done" ? "Built" : s.state === "next" ? "Next" : "Later"}
              </p>
              <p className="mt-2 text-sm font-medium text-fg">{s.label}</p>
              <p className="mt-1 text-[13px] leading-6 text-subtle">{s.body}</p>
            </li>
          ))}
        </ol>
      </Section>
    </>
  );
}
