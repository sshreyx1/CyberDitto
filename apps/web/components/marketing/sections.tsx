import type { ReactNode } from "react";
import {
  ArrowRight,
  BadgeCheck,
  Ban,
  Bot,
  Check,
  Clock,
  FileJson,
  FileLock2,
  Fingerprint,
  GitCommitHorizontal,
  KeyRound,
  Lock,
  Network,
  Package,
  ScrollText,
  ShieldAlert,
  Target,
  Timer,
} from "lucide-react";
import { Badge, cn, FactorBar } from "@cyberditto/ui";
import { gaps } from "@/fixtures/demo-data";
import { repoFile, repoTree } from "@/lib/site";
import { MiniHeatmap, TwinPreview } from "./previews";

/* ------------------------------------------------------------------ bento */

function Tile({ title, body, children, className }: { title: string; body: ReactNode; children?: ReactNode; className?: string }) {
  return (
    <div className={cn("flex flex-col bg-bg p-6 sm:p-7", className)}>
      <h3 className="text-[15px] font-medium text-fg">{title}</h3>
      <p className="mt-1.5 max-w-md text-[13px] leading-6 text-subtle">{body}</p>
      {children && <div className="mt-6 flex-1">{children}</div>}
    </div>
  );
}

export function Bento() {
  const gap = gaps.gaps[0]!;
  const max = Math.max(...gap.factors.map((f) => f.value));
  return (
    <div className="grid gap-px overflow-hidden rounded-lg border border-line bg-line md:grid-cols-3">
      <Tile
        className="md:col-span-2"
        title="ATT&CK heatmap from evidence"
        body="Each technique shows the best outcome actually observed on a twin. Untested stays untested, and a test the fake provider did not execute is shown as not executed, never as an outcome."
      >
        <MiniHeatmap />
      </Tile>
      <Tile title="Measured fidelity" body="How closely the twin matches its source, measured inside the twin setting by setting, with what it could not copy listed.">
        <TwinPreview rows={4} />
      </Tile>
      <Tile title="Evidence-weighted gaps" body="Priority = severity × attack evidence × prevalence × exposure. Every factor is shown with its reason.">
        <div className="space-y-3 rounded-md border border-line bg-surface p-3">
          <p className="truncate text-xs text-fg">
            <span className="mr-1.5 font-mono text-2xs text-subtle">{gap.control_id}</span>
            {gap.title}
          </p>
          {gap.factors.map((f) => (
            <FactorBar key={f.name} name={f.name} value={f.value} max={max} />
          ))}
        </div>
      </Tile>
      <Tile title="A Copilot that stays local" body="A self-trained intent router picks read-only tools and cites every claim. An optional local model only rewrites the draft. No API key.">
        <ul className="space-y-1.5 rounded-md border border-line bg-surface p-3 text-xs text-muted">
          {[
            "Deterministic tools, numbered evidence E1…En",
            "Citations checked after generation",
            "Names pseudonymised before any model sees them",
            "Run proposals wait for an approver",
          ].map((t) => (
            <li key={t} className="flex gap-2">
              <Check className="mt-0.5 size-3.5 shrink-0 text-blocked" aria-hidden />
              {t}
            </li>
          ))}
        </ul>
      </Tile>
      <Tile title="A lab that reaches nothing" body="QEMU/KVM in a container, UEFI Secure Boot and a virtual TPM. The twin's only network path is its own agent socket.">
        <ul className="grid gap-1.5 font-mono text-2xs text-muted">
          {[
            ["-netdev user,restrict=on", "no host, LAN or internet"],
            ["Ed25519-signed jobs", "closed set of kinds"],
            ["mTLS, agent dials out", "pinned gateway cert"],
            ["qcow2 clean snapshot", "every run reverts"],
          ].map(([a, b]) => (
            <li key={a} className="flex items-center justify-between gap-3 rounded-md border border-line bg-surface px-2.5 py-1.5">
              <span className="text-fg">{a}</span>
              <span className="truncate text-subtle">{b}</span>
            </li>
          ))}
        </ul>
      </Tile>
      <Tile
        className="md:col-span-3"
        title="Exports that fit your tools"
        body="Reports in the formats other tools already read, and a remediation bundle you review and run yourself. Every export is audit-logged."
      >
        <ul className="grid gap-px overflow-hidden rounded-md border border-line bg-line sm:grid-cols-2 lg:grid-cols-4">
          {[
            { icon: <FileJson />, name: "JSON report", meta: "assessment, findings, gaps, formula" },
            { icon: <ScrollText />, name: "SARIF 2.1.0", meta: "one rule per control, validated against the schema" },
            { icon: <Target />, name: "ATT&CK Navigator layer", meta: "techniques scored by gap priority" },
            { icon: <FileLock2 />, name: "PowerShell bundle", meta: "dry run, -Apply with rollback, -Rollback" },
          ].map((x) => (
            <li key={x.name} className="flex items-start gap-3 bg-surface p-3 [&>svg]:mt-0.5 [&>svg]:size-4 [&>svg]:shrink-0 [&>svg]:text-subtle">
              {x.icon}
              <span>
                <span className="block text-xs font-medium text-fg">{x.name}</span>
                <span className="block text-2xs text-subtle">{x.meta}</span>
              </span>
            </li>
          ))}
        </ul>
      </Tile>
    </div>
  );
}

/* ------------------------------------------------------------- invariants */

export const INVARIANTS: { icon: ReactNode; title: string; body: string }[] = [
  { icon: <Target />, title: "Twins are the only target", body: "A run has a required twin reference. No code path accepts an asset or a host address." },
  { icon: <Network />, title: "Isolation is checked before every run", body: "labd verifies the running VM's real network arguments, and a signed egress probe must fail to reach every target." },
  { icon: <Ban />, title: "Destructive techniques cannot be scheduled", body: "Ransomware-style encryption, disk wipes, recovery inhibition and similar are denied in code, by technique and by command pattern." },
  { icon: <BadgeCheck />, title: "An approver authorises every run", body: "The acknowledgement, who gave it and the preflight results are stored with the run and in the hash-chained audit log." },
  { icon: <Timer />, title: "Hard limits and a kill switch", body: "At most 25 tests, 30 minutes per run and 2 minutes per test. Abort powers the twin off and discards everything since its clean snapshot." },
  { icon: <KeyRound />, title: "The agent runs signed jobs only", body: "Ed25519-signed by the control plane, addressed to one twin, unexpired, not replayed, from a closed set of kinds. There is no free-form command job." },
  { icon: <GitCommitHorizontal />, title: "The catalog is pinned and verified", body: "Atomic Red Team tests at one commit, hash-checked at startup. An unverified catalog refuses every run." },
  { icon: <Bot />, title: "AI can propose, never execute", body: "The Copilot creates a pending approval at most. Starting the run takes an approver and the same preflight as any other run." },
  { icon: <ShieldAlert />, title: "Authorised use, stated plainly", body: "A persistent notice on every console page and an acceptable use policy that the run acknowledgement refers to." },
];

export function InvariantList({ columns = 3 }: { columns?: 2 | 3 }) {
  return (
    <ol className={cn("grid gap-px overflow-hidden rounded-lg border border-line bg-line sm:grid-cols-2", columns === 3 && "lg:grid-cols-3")}>
      {INVARIANTS.map((inv, i) => (
        <li key={inv.title} className="flex gap-3 bg-bg p-5">
          <span
            aria-hidden
            className="inline-flex size-5 shrink-0 items-center justify-center rounded-[5px] border border-blocked/40 bg-blocked/10 text-blocked"
          >
            <Check className="size-3.5" />
          </span>
          <div>
            <p className="text-sm font-medium text-fg">
              <span className="mr-2 font-mono text-2xs text-faint">{String(i + 1).padStart(2, "0")}</span>
              {inv.title}
            </p>
            <p className="mt-1 text-[13px] leading-6 text-subtle">{inv.body}</p>
          </div>
        </li>
      ))}
    </ol>
  );
}

/* ----------------------------------------------------------- architecture */

function Node({ title, meta, children, className }: { title: string; meta?: string; children?: ReactNode; className?: string }) {
  return (
    <div className={cn("rounded-md border border-line-strong bg-surface px-3 py-2.5", className)}>
      <p className="text-xs font-medium text-fg">{title}</p>
      {meta && <p className="mt-0.5 font-mono text-2xs text-subtle">{meta}</p>}
      {children}
    </div>
  );
}

function Zone({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  return (
    <div className={cn("relative rounded-lg border border-dashed border-line-strong p-3 pt-7", className)}>
      <p className="absolute left-3 top-2 font-mono text-2xs uppercase tracking-[0.1em] text-subtle">{label}</p>
      <div className="space-y-2">{children}</div>
    </div>
  );
}

function Link_({ label, className }: { label: string; className?: string }) {
  return (
    <div className={cn("flex items-center justify-center gap-2 py-2 lg:flex-col lg:py-0", className)} aria-hidden>
      <span className="h-px w-8 bg-line-strong lg:h-8 lg:w-px" />
      <span className="max-w-[9rem] text-center font-mono text-2xs leading-4 text-subtle">{label}</span>
      <ArrowRight className="size-3.5 rotate-90 text-faint lg:rotate-0" />
    </div>
  );
}

/** System context: who talks to whom, and over what. Matches docs/adr/0015 and 0017. */
export function ArchitectureDiagram() {
  return (
    <figure aria-labelledby="arch-caption" className="rounded-lg border border-line bg-bg p-4 sm:p-6">
      <div className="grid items-center gap-2 lg:grid-cols-[1fr_auto_2.1fr_auto_1.5fr]">
        <Zone label="Source machine">
          <Node title="Collector" meta="read-only · consent-gated">
            <p className="mt-1.5 text-2xs text-subtle">20 configuration categories. No file content, no credentials.</p>
          </Node>
        </Zone>
        <Link_ label="snapshot upload · SHA-256" />
        <Zone label="Control plane host">
          <div className="grid gap-2 sm:grid-cols-2">
            <Node title="Web console" meta="Next.js" />
            <Node title="API + workers" meta="Go · domain / ports / adapters" />
            <Node title="PostgreSQL" meta="row-level security · audit chain" />
            <Node title="Copilot" meta="intent router · read-only tools">
              <p className="mt-1.5 text-2xs text-subtle">Optional local model on loopback (Ollama).</p>
            </Node>
            <Node title="MCP server" meta="stdio · read-scoped token" className="sm:col-span-2" />
          </div>
        </Zone>
        <Link_ label="loopback control API · signed jobs relayed" />
        <Zone label="Lab container">
          <Node title="labd" meta="VM lifecycle · no signing key" />
          <Node title="QEMU/KVM" meta="Secure Boot · vTPM 2.0" />
          <div className="rounded-md border border-blocked/35 bg-blocked/[0.06] px-3 py-2.5">
            <p className="text-xs font-medium text-fg">Twin VM</p>
            <p className="mt-0.5 font-mono text-2xs text-subtle">restrict=on · one agent socket</p>
            <p className="mt-1.5 text-2xs text-subtle">Twin agent dials out over mTLS and runs signed jobs only.</p>
          </div>
        </Zone>
      </div>
      <figcaption id="arch-caption" className="mt-4 text-xs text-subtle">
        Three trust levels: the control plane decides what runs, labd runs VMs but cannot sign a job, and the agent inside the twin
        executes only what the control plane signed.
      </figcaption>
    </figure>
  );
}

/* ----------------------------------------------------------- transparency */

export function Transparency() {
  const items: { icon: ReactNode; title: string; body: string; href: string; status: "in CI" | "in code" | "planned" }[] = [
    { icon: <Check />, title: "ci", body: "Go build, vet and race tests including Postgres integration tests with RLS; the lab module for Linux and Windows; web typecheck and build.", href: repoFile(".github/workflows/ci.yml"), status: "in CI" },
    { icon: <Fingerprint />, title: "security", body: "Secret scanning with gitleaks and Go vulnerability checks with govulncheck.", href: repoFile(".github/workflows/security.yml"), status: "in CI" },
    { icon: <ScrollText />, title: "commit-hygiene", body: "Commit messages are checked against the repository's commit policy on every pull request.", href: repoFile(".github/workflows/commit-hygiene.yml"), status: "in CI" },
    { icon: <Lock />, title: "Pinned actions and packages", body: "Every GitHub Action is pinned to a commit SHA, JavaScript packages to exact versions, installed under pnpm's minimum release age.", href: repoTree(".github/workflows"), status: "in code" },
    { icon: <GitCommitHorizontal />, title: "Pinned attack catalog", body: "Atomic Red Team at one commit, with a SHA-256 per source file checked at startup.", href: repoFile("THIRD_PARTY_NOTICES.md"), status: "in code" },
    { icon: <Package />, title: "Signed releases, SBOM, Scorecard", body: "cosign-signed artefacts, an SBOM per release and an OpenSSF Scorecard target come with the launch phase.", href: repoFile("docs/MASTER_PLAN.md"), status: "planned" },
  ];
  return (
    <ul className="grid gap-px overflow-hidden rounded-lg border border-line bg-line md:grid-cols-2 lg:grid-cols-3">
      {items.map((x) => (
        <li key={x.title} className="bg-bg">
          <a href={x.href} target="_blank" rel="noreferrer" className="group flex h-full flex-col gap-2 p-5 hover:bg-hover">
            <span className="flex items-center justify-between gap-2">
              <span className="flex items-center gap-2 text-sm font-medium text-fg [&_svg]:size-4 [&_svg]:text-subtle">
                {x.icon}
                <span className={x.status === "in CI" ? "font-mono text-[13px]" : undefined}>{x.title}</span>
              </span>
              <Badge size="sm" tone={x.status === "planned" ? "outline" : "neutral"}>
                {x.status === "planned" ? <Clock aria-hidden /> : null}
                {x.status}
              </Badge>
            </span>
            <span className="text-[13px] leading-6 text-subtle">{x.body}</span>
            <span className="sr-only"> (opens on GitHub in a new tab)</span>
          </a>
        </li>
      ))}
    </ul>
  );
}
