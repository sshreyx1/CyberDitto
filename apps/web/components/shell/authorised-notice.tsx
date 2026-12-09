import { ShieldAlert } from "lucide-react";
import { Tooltip } from "@cyberditto/ui";

/**
 * docs/MASTER_PLAN.md §6.4 invariant 10: a persistent notice on every
 * console page, not dismissible. It sits in the top bar as a compact
 * note; the full warning is shown where attacks are started
 * (AttackWarning).
 */
export function AuthorisedNotice() {
  return (
    <Tooltip content="Attack runs execute real attacker techniques, and only against lab twins of machines you are permitted to test. See docs/ACCEPTABLE_USE.md.">
      <p
        role="note"
        tabIndex={0}
        className="inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border border-logged/25 bg-logged/[0.07] px-2.5 py-0.5 text-2xs font-medium text-muted"
      >
        <ShieldAlert className="size-3 shrink-0 text-logged" aria-hidden />
        <span className="max-md:sr-only">Authorised testing only.</span>
      </p>
    </Tooltip>
  );
}

/** The full authorised-use warning, shown wherever an attack run is started. */
export function AttackWarning({ className = "" }: { className?: string }) {
  return (
    <div role="note" className={`flex gap-3 rounded-lg border border-logged/25 bg-logged/[0.06] px-4 py-3 text-sm ${className}`}>
      <ShieldAlert className="mt-0.5 size-4 shrink-0 text-logged" aria-hidden />
      <p className="text-muted">
        <span className="font-medium text-fg">Authorised testing only.</span> These are real attacker techniques. They run only inside a
        lab twin with no network route out, never on your real PC, and only for machines you are allowed to test (
        <span className="font-mono text-2xs">docs/ACCEPTABLE_USE.md</span>).
      </p>
    </div>
  );
}
