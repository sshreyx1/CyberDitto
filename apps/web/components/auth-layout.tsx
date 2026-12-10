import Link from "next/link";
import type { ReactNode } from "react";
import { ClipboardCheck, Crosshair, Layers, RotateCcw, ShieldAlert, Upload, Wrench } from "lucide-react";
import { Wordmark } from "@/components/shell/logo";

const STEPS = [
  // The same six stages as the landing page, the README and the console.
  { n: "01", icon: Upload, title: "Collect", body: "Read security settings, read-only, with consent." },
  { n: "02", icon: Layers, title: "Twin", body: "Build an isolated lab copy." },
  { n: "03", icon: ClipboardCheck, title: "Assess", body: "Check 28 controls against what was seen." },
  { n: "04", icon: Crosshair, title: "Attack", body: "Run ATT&CK techniques on the twin only." },
  { n: "05", icon: Wrench, title: "Fix", body: "Apply the fixes in the twin." },
  { n: "06", icon: RotateCcw, title: "Re-test", body: "Re-run the attacks, export only proven fixes." },
];

/** Split layout for sign-in and first-run setup. */
export function AuthLayout({ children }: { children: ReactNode }) {
  return (
    <div className="grid min-h-dvh bg-bg lg:grid-cols-[minmax(420px,520px)_1fr]">
      <div className="flex flex-col px-6 py-6 sm:px-12">
        <Link href="/" aria-label="CyberDitto home" className="self-start rounded-md">
          <Wordmark className="text-sm" />
        </Link>
        <main className="flex flex-1 items-center py-12">
          <div className="w-full max-w-[340px]">{children}</div>
        </main>
        <p className="flex items-start gap-2 text-xs text-subtle">
          <ShieldAlert className="mt-px size-3.5 shrink-0 text-logged" aria-hidden />
          <span>
            Authorised testing only. Attack runs execute real attacker techniques, and only against lab twins of machines
            you are permitted to test.
          </span>
        </p>
      </div>

      <aside
        aria-label="How CyberDitto works"
        className="relative hidden overflow-hidden border-l border-line bg-sidebar lg:flex lg:items-center lg:justify-center"
      >
        {/* Hairline grid, purely decorative. */}
        <div
          aria-hidden
          className="absolute inset-0 opacity-60 [background-image:linear-gradient(var(--cd-line)_1px,transparent_1px),linear-gradient(90deg,var(--cd-line)_1px,transparent_1px)] [background-size:48px_48px] [mask-image:radial-gradient(ellipse_at_center,black_30%,transparent_75%)]"
        />
        <div className="relative w-full max-w-[640px] px-10">
          <p className="font-mono text-2xs uppercase tracking-[0.12em] text-faint">How it works</p>
          <p className="mt-2 font-display text-xl font-semibold tracking-tight text-fg">
            Attack your twin, <span className="text-subtle">not your production.</span>
          </p>
          <ol className="mt-6 grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-line-strong bg-line-strong">
            {STEPS.map((s) => {
              const Icon = s.icon;
              return (
                <li key={s.n} className="flex flex-col gap-2 bg-bg/90 p-4">
                  <span className="flex items-center justify-between">
                    <span className="inline-flex size-7 items-center justify-center rounded-md border border-line-strong bg-sidebar text-accent">
                      <Icon className="size-3.5" aria-hidden />
                    </span>
                    <span className="font-mono text-2xs tabular-nums text-faint">{s.n}</span>
                  </span>
                  <span>
                    <span className="block text-sm font-medium text-fg">{s.title}</span>
                    <span className="mt-0.5 block text-xs leading-5 text-subtle">{s.body}</span>
                  </span>
                </li>
              );
            })}
          </ol>
        </div>
      </aside>
    </div>
  );
}
