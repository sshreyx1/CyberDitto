import Link from "next/link";
import type { ReactNode } from "react";
import { ShieldAlert } from "lucide-react";
import { Wordmark } from "@/components/shell/logo";
import { SnakeSteps } from "@/components/snake-steps";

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
          <SnakeSteps className="mt-7 -mx-2" />
        </div>
      </aside>
    </div>
  );
}
