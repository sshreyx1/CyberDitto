import { ArchitectureLive } from "@/components/marketing/architecture-live";
import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { LOOP_STEPS } from "@/components/marketing/loop-steps";
import { CtaLink, Eyebrow, ProductFrame, Section, SectionHeading } from "@/components/marketing/primitives";
import { OutcomePill } from "@/lib/status";

export const metadata: Metadata = {
  title: "How it works",
  description:
    "Collect, twin, assess, attack, fix, re-test: how CyberDitto turns a configuration snapshot into evidence about what an attacker can do, and which fix to make first.",
  alternates: { canonical: "/how-it-works" },
};

// The six rules people ask about most, in the order they are checked. The full
// table, with every error rule, is in the outcome classification docs.
const RULES = [
  { outcome: "blocked", rule: "amsi · defender_action", meaning: "AMSI refused the script, or Defender took action or an ASR rule blocked it." },
  { outcome: "detected", rule: "defender_detect_completed", meaning: "Defender raised a detection, but the command still completed." },
  { outcome: "blocked", rule: "os_denied", meaning: "A Windows control, not antivirus, stopped it: access denied or a missing privilege." },
  { outcome: "logged", rule: "logged", meaning: "It completed with no alert, but process-creation or script-block logging recorded it." },
  { outcome: "missed", rule: "missed", meaning: "It completed, every log was readable, and none recorded it." },
  { outcome: "not_executed", rule: "fake provider", meaning: "No VM exists, so nothing ran. Never presented as an outcome." },
] as const;

export default function HowItWorksPage() {
  return (
    <>
      <Section>
        <SectionHeading
          as="h1"
          eyebrow="How it works"
          title="Six steps, one machine, zero attacks on production."
          lede="Each step stores what it saw and which rule it applied, so you can follow any number on the screen back to the evidence that produced it."
        />
        <ol className="mt-12 grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-3 lg:grid-cols-6">
          {LOOP_STEPS.map((s, i) => (
            <li key={s.id} className="bg-bg">
              <a href={`#${s.id}`} className="block h-full p-4 hover:bg-hover">
                <span className="font-mono text-2xs text-faint">{String(i + 1).padStart(2, "0")}</span>
                <span className="mt-1 block text-sm font-medium text-fg">{s.title}</span>
                <span className="mt-1 block text-xs leading-5 text-subtle">{s.summary}</span>
              </a>
            </li>
          ))}
        </ol>
      </Section>

      {LOOP_STEPS.map((s, i) => (
        <Section key={s.id} id={s.id} aria-labelledby={`${s.id}-title`} className="scroll-mt-14">
          <div className="grid gap-10 lg:grid-cols-[0.9fr_1.1fr] lg:items-center lg:gap-14">
            <div className={i % 2 === 1 ? "lg:order-2" : undefined}>
              <Eyebrow className="mb-4">
                Step {i + 1} · {s.title}
              </Eyebrow>
              <h2 id={`${s.id}-title`} className="text-balance text-[26px] font-semibold leading-[1.15] tracking-[-0.03em] text-fg sm:text-[30px]">
                {s.summary}
              </h2>
              <p className="mt-4 text-pretty text-[15px] leading-7 text-muted">{s.detail}</p>
            </div>
            <ProductFrame path={`console / ${s.title.toLowerCase()}`} label={`${s.title} step, product view`} bodyClassName="p-4 sm:p-5">
              {s.preview}
            </ProductFrame>
          </div>
        </Section>
      ))}

      <Section aria-labelledby="outcomes-title">
        <div className="grid gap-10 lg:grid-cols-[0.8fr_1.2fr] lg:gap-14">
          <div>
            <SectionHeading
              eyebrow="Outcomes"
              title={<span id="outcomes-title">Outcomes come from the twin&apos;s own logs.</span>}
              lede="For each test the agent captures the exit code, output and the twin's Defender, Security and PowerShell events in a short window around it. The first matching rule decides the outcome, and both the rule and the raw evidence are stored."
            />
            <Link href="/docs/outcome-classification" className="mt-6 inline-flex items-center gap-1.5 text-sm text-muted hover:text-fg">
              All rules and their limits <ArrowRight className="size-3.5" aria-hidden />
            </Link>
          </div>
          <div className="overflow-x-auto rounded-lg border border-line">
            <table className="w-full min-w-[520px] text-left text-[13px]">
              <caption className="sr-only">Outcome rules, in the order they are checked</caption>
              <thead className="bg-sidebar text-2xs uppercase tracking-[0.08em] text-subtle">
                <tr>
                  <th scope="col" className="px-4 py-2.5 font-medium">Outcome</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">Rule</th>
                  <th scope="col" className="px-4 py-2.5 font-medium">Meaning</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {RULES.map((r) => (
                  <tr key={r.rule}>
                    <td className="whitespace-nowrap px-4 py-3">
                      <OutcomePill outcome={r.outcome} />
                    </td>
                    <td className="px-4 py-3 font-mono text-2xs text-muted">{r.rule}</td>
                    <td className="px-4 py-3 leading-6 text-subtle">{r.meaning}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      </Section>

      <Section aria-labelledby="arch-title">
        <SectionHeading
          eyebrow="Where it runs"
          title={<span id="arch-title">On one host you control.</span>}
          lede="The collector runs on the machine being assessed. Everything else, including the lab, runs on a control plane host you operate. Nothing is sent to a hosted service."
          className="mb-12"
        />
        <ArchitectureLive />
        <div className="mt-10 flex flex-wrap gap-3">
          <CtaLink href="/docs">Read the quickstart</CtaLink>
          <CtaLink href="/demo" variant="secondary">
            Try the demo
          </CtaLink>
        </div>
      </Section>
    </>
  );
}
