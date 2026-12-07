import { ShieldAlert } from "lucide-react";

/**
 * docs/MASTER_PLAN.md §6.4 invariant 10: a persistent notice, on every
 * console page. Not dismissible, by design.
 */
export function AuthorisedNotice() {
  return (
    <p
      role="note"
      className="flex items-center gap-2 border-b border-logged/20 bg-logged/[0.06] px-4 py-1.5 text-xs text-muted lg:px-6"
    >
      <ShieldAlert className="size-3.5 shrink-0 text-logged" aria-hidden />
      <span>
        <span className="font-medium text-fg">Authorised testing only.</span> Attack runs execute real attacker techniques,
        and only against lab twins of machines you are permitted to test. See{" "}
        <span className="font-mono text-2xs">docs/ACCEPTABLE_USE.md</span>.
      </span>
    </p>
  );
}
