import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight, Cpu, HardDrive, KeyRound, ShieldCheck } from "lucide-react";
import { HeroBrand } from "@/components/marketing/hero-brand";
// Below the fold: hydrated only when scrolled near.
import { ArchitectureLive, BeforeAfter, CopilotLoop, LoopStepper } from "@/components/marketing/deferred";
import { HeroVisual } from "@/components/marketing/hero-visual";
import { LOOP_STEPS } from "@/components/marketing/loop-steps";
import { CtaLink, Eyebrow, ProductFrame, Section, SectionHeading } from "@/components/marketing/primitives";
import { Bento, InvariantList, Transparency } from "@/components/marketing/sections";
import { DESCRIPTION, GITHUB_URL, TAGLINE } from "@/lib/site";
import { copilotData, heroData } from "@/lib/marketing-data";

export const metadata: Metadata = {
  title: { absolute: `CyberDitto · ${TAGLINE}` },
  description: DESCRIPTION,
  alternates: { canonical: "/" },
};

const [taglineHead, taglineTail] = TAGLINE.split(", ");

const BUILT_ON = ["MITRE ATT&CK", "Atomic Red Team", "QEMU/KVM", "Ollama", "Go", "PostgreSQL", "Kubernetes", "Docker", "Next.js", "Tailwind CSS", "Playwright"];

export default function LandingPage() {
  return (
    <>
      {/* Hero */}
      <section className="relative overflow-hidden">
        <div
          aria-hidden
          className="pointer-events-none absolute inset-0 [background-image:linear-gradient(var(--cd-line)_1px,transparent_1px),linear-gradient(90deg,var(--cd-line)_1px,transparent_1px)] [background-size:56px_56px] [mask-image:linear-gradient(to_bottom,black,transparent_70%)] opacity-50"
        />
        <div className="relative mx-auto max-w-[1200px] border-x border-line px-6 text-center sm:px-10">
          {/* The first screen holds the brand, the claim and the two actions,
              and nothing else: it is the whole viewport (the 64px header floats over it),
              with the content centred and room above and below. */}
          <div className="flex min-h-svh flex-col items-center justify-center pb-[clamp(2rem,6vh,4.5rem)] pt-[calc(4rem+clamp(1.5rem,5vh,4rem))]">
            <h1 className="flex flex-col items-center">
              <span className="sr-only">CyberDitto: {TAGLINE}</span>
              {/* The brand, large; scrolling flies it into the header. */}
              <HeroBrand />
              <span aria-hidden className="cd-hero-rise mt-[clamp(1.25rem,4vh,2.5rem)] block text-balance text-[clamp(24px,min(3.4vw,4.8vh),44px)] font-semibold leading-[1.08] tracking-[-0.035em] [animation-delay:520ms]">
                <span className="text-fg">{taglineHead},</span> <span className="text-subtle">{taglineTail}</span>
              </span>
            </h1>
            <p className="cd-hero-rise mt-[clamp(0.875rem,2.6vh,1.5rem)] max-w-[40rem] text-pretty text-[15px] leading-7 text-muted [animation-delay:640ms] sm:text-[clamp(15px,2.1vh,17px)] sm:leading-[1.75]">
              CyberDitto copies a Windows machine&apos;s configuration into an isolated lab VM, runs MITRE ATT&CK techniques against the
              copy, and ranks every fix by what the attacks actually proved.
            </p>
            <div className="cd-hero-rise mt-[clamp(1.25rem,4vh,2.25rem)] flex flex-wrap items-center justify-center gap-3 [animation-delay:760ms]">
              <CtaLink href="/demo">Try the demo</CtaLink>
              <CtaLink href={GITHUB_URL} variant="secondary" external>
                View on GitHub
              </CtaLink>
            </div>
            <p className="mt-4 text-xs text-subtle">The demo is the real console on synthetic data, running entirely in your browser.</p>
          </div>

          <ProductFrame
            path="console / twins / lab-ws-01 / run credential-access"
            label="Animated product view on synthetic data: a source machine's settings are applied to its twin, then attack techniques light up an ATT&CK grid"
            className="mb-16 w-full text-left"
          >
            <HeroVisual data={heroData} />
          </ProductFrame>
        </div>
      </section>

      {/* Built on: text only, no logos, no endorsement implied. A slow
          marquee; it pauses on hover and stands still for reduced motion. */}
      <section aria-label="Built on">
        <div className="mx-auto flex max-w-[1200px] flex-col gap-4 border-x border-t border-line px-6 py-7 sm:px-10 md:flex-row md:items-center md:gap-10">
          <p className="shrink-0 text-xs text-subtle">Built on public frameworks and tools</p>
          <div className="cd-marquee relative min-w-0 flex-1 overflow-hidden [mask-image:linear-gradient(90deg,transparent,black_12%,black_88%,transparent)]">
            <div className="cd-marquee-track flex w-max">
              {[0, 1].map((copy) => (
                <ul key={copy} aria-hidden={copy === 1 || undefined} className="flex shrink-0 items-center">
                  {BUILT_ON.map((b) => (
                    <li key={b} className="flex items-center whitespace-nowrap text-[13px] font-medium tracking-tight text-muted">
                      {b}
                      <span aria-hidden className="mx-7 size-1 rounded-full bg-line-strong" />
                    </li>
                  ))}
                </ul>
              ))}
            </div>
          </div>
        </div>
      </section>

      {/* Problem -> loop */}
      <Section aria-labelledby="loop-title">
        <div className="mb-12 grid gap-8 lg:grid-cols-2 lg:items-end">
          <SectionHeading
            eyebrow="The loop"
            title={<span id="loop-title">Scanners tell you what is misconfigured. The twin shows what an attacker can do with it.</span>}
          />
          <p className="text-pretty text-[15px] leading-7 text-muted lg:pb-1">
            A failed control is a guess about risk until something exploits it. CyberDitto closes the loop on a copy of the machine:
            collect, twin, assess, attack, fix, re-test. Production is never the test bed.
          </p>
        </div>
        <LoopStepper steps={LOOP_STEPS} />
      </Section>

      {/* Bento */}
      <Section aria-labelledby="bento-title">
        <SectionHeading
          eyebrow="What you get"
          title={<span id="bento-title">Every number links back to evidence.</span>}
          lede="No black-box scores. Fidelity, posture, outcomes and priorities are each computed by a documented rule from stored records you can open."
          className="mb-12"
        />
        <Bento />
      </Section>

      {/* Before / after */}
      <Section aria-labelledby="ba-title">
        <div className="grid gap-10 lg:grid-cols-[0.8fr_1.2fr] lg:items-center">
          <div>
            <SectionHeading
              eyebrow="Before and after"
              title={<span id="ba-title">One gap, from proof to fix to re-test.</span>}
              lede="LSA protection is off and an LSASS dump worked on the twin. Move the slider to export the fix, then re-run the same test against a twin built from the fixed machine."
            />
            <p className="mt-6 text-xs leading-5 text-subtle">
              Synthetic data. The outcome rules are the real ones from the{" "}
              <Link href="/docs/outcome-classification" className="text-muted underline underline-offset-4 hover:text-fg">
                classification docs
              </Link>
              .
            </p>
          </div>
          <BeforeAfter />
        </div>
      </Section>

      {/* Copilot */}
      <Section aria-labelledby="copilot-title">
        <div className="grid gap-12 lg:grid-cols-2 lg:items-center">
          <div>
            <SectionHeading
              eyebrow="Ditto"
              title={<span id="copilot-title">Answers with citations. Runs only with an approver.</span>}
              lede="Ask about posture, gaps, findings, runs or twins. Ditto classifies the question with a model trained in this repository, fetches the records with read-only tools and cites each one."
            />
            <ul className="mt-8 grid gap-4 sm:grid-cols-2">
              {[
                { icon: <HardDrive />, title: "Local only", body: "No hosted model API and no API key. A local model through Ollama writes the answer, on loopback." },
                { icon: <ShieldCheck />, title: "Grounded", body: "Unknown citations are replaced with [unverified]; uncited answers get their evidence appended." },
                { icon: <KeyRound />, title: "Pseudonymised", body: "Host and account names are replaced before any model sees them, and restored after." },
                { icon: <Cpu />, title: "Useful without a model", body: "With no model configured, a template narrator writes the same cited answer." },
              ].map((x) => (
                <li key={x.title} className="flex gap-3">
                  <span className="mt-0.5 text-subtle [&_svg]:size-4" aria-hidden>
                    {x.icon}
                  </span>
                  <span>
                    <span className="block text-sm font-medium text-fg">{x.title}</span>
                    <span className="mt-1 block text-[13px] leading-6 text-subtle">{x.body}</span>
                  </span>
                </li>
              ))}
            </ul>
          </div>
          <CopilotLoop data={copilotData} />
        </div>
      </Section>

      {/* Safety */}
      <Section aria-labelledby="safety-title">
        <div className="mb-12 grid gap-8 lg:grid-cols-2 lg:items-end">
          <SectionHeading
            eyebrow="Safe by design"
            title={<span id="safety-title">A tool that runs attacks has to be stricter than the machines it tests.</span>}
          />
          <p className="text-pretty text-[15px] leading-7 text-muted lg:pb-1">
            These invariants are enforced in code, each with a test in the Go suite. They are not settings, and there is no switch that
            turns them off.
          </p>
        </div>
        <InvariantList />
        <div className="mt-6">
          <Link href="/security" className="inline-flex items-center gap-1.5 text-sm text-muted hover:text-fg">
            The full security model <ArrowRight className="size-3.5" aria-hidden />
          </Link>
        </div>
      </Section>

      {/* Architecture */}
      <Section aria-labelledby="arch-title">
        <SectionHeading
          eyebrow="Architecture"
          title={<span id="arch-title">Follow one scan through the system.</span>}
          lede="Stateless API replicas, a job queue in Postgres, workers on leases and a sealed lab that runs only signed work. Watch a scan become a ranked fix, or step through it yourself."
          className="mb-12"
        />
        <ArchitectureLive />
      </Section>

      {/* Transparency */}
      <Section aria-labelledby="transparency-title">
        <div className="mb-12 grid gap-8 lg:grid-cols-2 lg:items-end">
          <SectionHeading eyebrow="Public code" title={<span id="transparency-title">Read the code, the checks and the decisions.</span>} />
          <p className="text-pretty text-[15px] leading-7 text-muted lg:pb-1">
            The repository is public for review: every architecture decision record, the threat model, the build log and the CI that
            gates each change. It is a portfolio project under an all-rights-reserved licence, not open source.
          </p>
        </div>
        <Transparency />
        <Eyebrow className="mt-8">
          <a href={`${GITHUB_URL}/tree/main/docs/adr`} target="_blank" rel="noreferrer" className="hover:text-fg">
            docs/adr: 18 decision records
            <span className="sr-only"> (opens on GitHub in a new tab)</span>
          </a>
        </Eyebrow>
      </Section>
    </>
  );
}
