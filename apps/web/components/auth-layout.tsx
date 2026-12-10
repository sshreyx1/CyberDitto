import Link from "next/link";
import type { ReactNode } from "react";
import { ClipboardCheck, Crosshair, Layers, RotateCcw, ShieldAlert, Upload, Wrench } from "lucide-react";
import { Wordmark } from "@/components/shell/logo";

const STEPS = [
  // The same six stages as the landing page, the README and the console.
  { n: "01", icon: Upload, title: "Collect", body: "Read a machine's security settings, read-only, with consent." },
  { n: "02", icon: Layers, title: "Twin", body: "Build an isolated lab copy of that machine." },
  { n: "03", icon: ClipboardCheck, title: "Assess", body: "Check 28 controls, each backed by the value it saw." },
  { n: "04", icon: Crosshair, title: "Attack", body: "Run ATT&CK techniques against the twin. Never against production." },
  { n: "05", icon: Wrench, title: "Fix", body: "Rank gaps by what the attacks proved and apply the fixes in the twin." },
  { n: "06", icon: RotateCcw, title: "Re-test", body: "Run the same attacks again, then export only the fixes that worked." },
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
        <div className="relative w-full max-w-md px-10">
          <p className="font-mono text-2xs uppercase tracking-[0.12em] text-faint">Attack your twin, not your production</p>
          <ol className="mt-6">
            {STEPS.map((s, i) => {
              const Icon = s.icon;
              return (
                <li key={s.n} className="relative flex gap-4 pb-5 last:pb-0">
                  {i < STEPS.length - 1 && <span aria-hidden className="absolute left-[15px] top-9 h-[calc(100%-2.25rem)] w-px bg-line-strong" />}
                  <span className="relative inline-flex size-8 shrink-0 items-center justify-center rounded-md border border-line-strong bg-bg text-muted">
                    <Icon className="size-4" aria-hidden />
                  </span>
                  <div className="pt-1">
                    <p className="flex items-baseline gap-2 text-sm font-medium text-fg">
                      <span className="font-mono text-2xs text-faint">{s.n}</span>
                      {s.title}
                    </p>
                    <p className="mt-1 text-sm text-subtle">{s.body}</p>
                  </div>
                </li>
              );
            })}
          </ol>
        </div>
      </aside>
    </div>
  );
}
