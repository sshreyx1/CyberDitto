import type { Metadata } from "next";
import type { ReactNode } from "react";
import { Command, Contrast, FileClock, Keyboard, Server, Users } from "lucide-react";
import { copilotData } from "@/lib/marketing-data";
import { CopilotLoop } from "@/components/marketing/copilot-loop";
import { AssessPreview, AttackPreview, CollectPreview, FixPreview, MiniHeatmap, RetestPreview, TwinPreview } from "@/components/marketing/previews";
import { CtaLink, Eyebrow, ProductFrame, Section, SectionHeading } from "@/components/marketing/primitives";
import { GITHUB_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: "Product",
  description:
    "Collector, digital twins with measured fidelity, a native assessment engine, ATT&CK emulation in an isolated lab, evidence-weighted gaps, reversible remediation and Ditto, a local-only assistant.",
  alternates: { canonical: "/product" },
};

function Feature({
  id,
  eyebrow,
  title,
  body,
  points,
  path,
  label,
  children,
  flip,
}: {
  id: string;
  eyebrow: string;
  title: string;
  body: string;
  points: string[];
  path: string;
  label: string;
  children: ReactNode;
  flip?: boolean;
}) {
  return (
    <Section aria-labelledby={`${id}-title`} id={id}>
      <div className="grid gap-10 lg:grid-cols-2 lg:items-center lg:gap-14">
        <div className={flip ? "lg:order-2" : undefined}>
          <Eyebrow className="mb-4">{eyebrow}</Eyebrow>
          <h2 id={`${id}-title`} className="text-balance text-[26px] font-semibold leading-[1.15] tracking-[-0.03em] text-fg sm:text-[30px]">
            {title}
          </h2>
          <p className="mt-4 text-pretty text-[15px] leading-7 text-muted">{body}</p>
          <ul className="mt-6 space-y-2.5 border-t border-line pt-6">
            {points.map((p) => (
              <li key={p} className="flex gap-3 text-[13px] leading-6 text-subtle">
                <span aria-hidden className="mt-[9px] h-px w-3 shrink-0 bg-line-strong" />
                {p}
              </li>
            ))}
          </ul>
        </div>
        <ProductFrame path={path} label={label} bodyClassName="p-4 sm:p-5">
          {children}
        </ProductFrame>
      </div>
    </Section>
  );
}

const CONSOLE: { icon: ReactNode; title: string; body: string }[] = [
  { icon: <Command />, title: "Command palette", body: "Jump to any asset, twin, assessment or run from the keyboard." },
  { icon: <Contrast />, title: "Dark and light", body: "Both themes are designed, not inverted, and both are checked for contrast." },
  { icon: <Users />, title: "Roles and approvers", body: "Owner, admin, analyst and viewer roles; running attacks needs the approver capability." },
  { icon: <FileClock />, title: "Audit log", body: "Every mutating action is appended to a per-workspace hash chain that can be verified." },
  { icon: <Keyboard />, title: "Accessible", body: "Keyboard reachable, labelled controls, reduced motion respected, checked with axe in end-to-end tests." },
  { icon: <Server />, title: "Self-hosted", body: "Runs on your own host. Nothing is sent to a hosted service." },
];

export default function ProductPage() {
  return (
    <>
      <Section>
        <SectionHeading
          as="h1"
          eyebrow="Product"
          title="A security assessment you can rerun on a copy."
          lede="CyberDitto is one console for the whole loop: what the machine looks like, what an attacker can do with it on a twin, which fixes matter most, and whether they worked."
        />
        <div className="mt-9 flex flex-wrap gap-3">
          <CtaLink href="/demo">Try the demo</CtaLink>
          <CtaLink href="/how-it-works" variant="secondary">
            How it works
          </CtaLink>
        </div>
      </Section>

      <Feature
        id="collect"
        eyebrow="Collector"
        title="A snapshot that says what it could not read."
        body="A single Go binary reads the machine's security configuration after explicit consent. It changes nothing, and every value it could not read is recorded as unknown with the reason."
        points={[
          "20 categories: UAC, LSA, firewall, Defender, SMB, RDP, Secure Boot, BitLocker, patches and more",
          "No file contents, no credentials, no browser data",
          "Optional pseudonymisation of host and account names before upload",
          "Uploads are checked against their SHA-256 and stored per workspace",
        ]}
        path="console / assets / ws-fin-014"
        label="Collected settings for a synthetic machine"
      >
        <CollectPreview />
      </Feature>

      <Feature
        flip
        id="twins"
        eyebrow="Digital twins"
        title="A twin with a fidelity score you can audit."
        body="The lab boots a Windows VM from a sealed golden image, applies the settings that differ from the snapshot, then collects again inside the twin. Fidelity is matched settings divided by compared settings."
        points={[
          "Every setting listed as matched, different or not reproducible, with the reason",
          "QEMU/KVM in a container with UEFI Secure Boot and a virtual TPM 2.0",
          "Copy-on-write disks with a clean snapshot; every run reverts",
          "Live build progress streamed to the console",
        ]}
        path="console / twins / lab-ws-01"
        label="Twin fidelity report"
      >
        <TwinPreview />
      </Feature>

      <Feature
        id="assess"
        eyebrow="Assessment"
        title="28 controls, each with the evidence behind it."
        body="The native engine judges each control against the observed values. Unset policies are compared to Windows' documented defaults, and unknowns are excluded from the score rather than counted as passes."
        points={[
          "Posture score weighted by severity, with the formula shown",
          "Assessment history per asset and control-by-control diffs",
          "Findings link to the exact collected value that decided them",
        ]}
        path="console / assessments / latest"
        label="Assessment findings"
      >
        <AssessPreview />
      </Feature>

      <Feature
        flip
        id="emulation"
        eyebrow="Emulation"
        title="ATT&CK techniques against the twin, classified from evidence."
        body="Curated Atomic Red Team tests at a pinned commit run inside the twin after a preflight. Each result is classified blocked, detected, logged or missed from what the twin itself recorded."
        points={[
          "Preflight checks the twin, its isolation, the catalog, run limits and an approver",
          "Destructive techniques are denied in code, not by configuration",
          "A kill switch powers the twin off and discards changes",
          "With the fake provider nothing is executed and every test is recorded as not executed",
        ]}
        path="console / emulation / runs / credential-access"
        label="Emulation run results"
      >
        <AttackPreview />
      </Feature>

      <Section aria-labelledby="heatmap-title">
        <div className="grid gap-10 lg:grid-cols-[0.8fr_1.2fr] lg:items-center lg:gap-14">
          <SectionHeading
            eyebrow="Coverage"
            title={<span id="heatmap-title">An ATT&CK heatmap that only shows what was tested.</span>}
            lede="Each cell is the best outcome actually observed for that technique across your runs. Untested techniques stay blank."
          />
          <ProductFrame path="console / overview" label="ATT&CK coverage heatmap" bodyClassName="p-4 sm:p-5">
            <MiniHeatmap />
          </ProductFrame>
        </div>
      </Section>

      <Feature
        id="fix"
        eyebrow="Remediation"
        title="Fixes ranked by proof, exported as a script you control."
        body="Failed controls are joined with the techniques they make easier. A gap with a working attack on the twin outranks one nobody has tested, and every factor in the priority is shown."
        points={[
          "Priority = severity × attack evidence × prevalence × exposure",
          "PowerShell bundle: dry run by default, -Apply writes a rollback file first, -Rollback restores it",
          "Each change is verified after it is applied",
        ]}
        path="console / assessments / latest / gaps"
        label="Prioritised gaps and remediation output"
      >
        <FixPreview />
      </Feature>

      <Feature
        flip
        id="retest"
        eyebrow="Re-test"
        title="Compare before and after, control by control."
        body="Collect again after a fix, rebuild the twin and re-run the same scenario. The diff shows which controls changed and which outcomes moved."
        points={[
          "Assessment diff with fixed, regressed and unchanged controls",
          "Same scenario, same pinned tests, same classification rules",
          "Applying a fix directly to the twin first is on the roadmap",
        ]}
        path="console / assessments / diff"
        label="Assessment diff"
      >
        <RetestPreview />
      </Feature>

      <Section aria-labelledby="copilot-title">
        <div className="grid gap-12 lg:grid-cols-2 lg:items-center">
          <div>
            <SectionHeading
              eyebrow="Ditto and MCP"
              title={<span id="copilot-title">Questions answered from your records, on your machine.</span>}
              lede="A self-trained intent router picks read-only tools, every claim cites a record, and an optional local model only rewrites the draft. A read-only MCP server exposes the same tools to a desktop client with a read-scoped token."
            />
            <ul className="mt-6 space-y-2.5 border-t border-line pt-6">
              {[
                "No hosted model API and no API key",
                "Host and account names pseudonymised before any model sees them",
                "Run proposals become pending approvals; an approver starts the run",
              ].map((p) => (
                <li key={p} className="flex gap-3 text-[13px] leading-6 text-subtle">
                  <span aria-hidden className="mt-[9px] h-px w-3 shrink-0 bg-line-strong" />
                  {p}
                </li>
              ))}
            </ul>
          </div>
          <CopilotLoop data={copilotData} />
        </div>
      </Section>

      <Section aria-labelledby="console-title">
        <SectionHeading eyebrow="The console" title={<span id="console-title">Built for people who read evidence.</span>} className="mb-12" />
        <ul className="grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-2 lg:grid-cols-3">
          {CONSOLE.map((c) => (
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
        <div className="mt-10 flex flex-wrap items-center gap-3">
          <CtaLink href="/demo">Open the demo console</CtaLink>
          <CtaLink href={GITHUB_URL} variant="secondary" external>
            Read the code
          </CtaLink>
        </div>
      </Section>
    </>
  );
}
