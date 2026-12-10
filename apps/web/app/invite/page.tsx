"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import Link from "next/link";
import { Button, ErrorNotice, Skeleton } from "@cyberditto/ui";
import { api, ApiError, type InviteLookup } from "@/lib/api";
import { Field } from "@/components/form-field";
import { AuthLayout } from "@/components/auth-layout";

const ROLE_TEXT: Record<string, string> = {
  owner: "an owner",
  admin: "an admin",
  analyst: "an analyst",
  viewer: "a viewer",
};

/**
 * Accepting an invite. The token is in the URL fragment (/invite#<token>),
 * which the browser never sends to a server, so it can't end up in a log;
 * this page reads it and posts it.
 */
export default function InvitePage() {
  const router = useRouter();
  const [token, setToken] = useState<string | null>(null);
  const [invite, setInvite] = useState<InviteLookup | null>(null);
  const [state, setState] = useState<"loading" | "ready" | "invalid">("loading");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const t = window.location.hash.slice(1);
    // Keep the token out of the address bar (and so out of history and
    // screenshots) once it's read.
    if (t) window.history.replaceState(null, "", window.location.pathname);
    let cancelled = false;
    const done = (s: "ready" | "invalid", i: InviteLookup | null) => {
      if (cancelled) return;
      setToken(t || null);
      setInvite(i);
      setState(s);
    };
    if (!t) {
      queueMicrotask(() => done("invalid", null));
      return;
    }
    api
      .lookupInvite(t)
      .then((i) => done("ready", i))
      .catch(() => done("invalid", null));
    return () => {
      cancelled = true;
    };
  }, []);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (!token) return;
    if (password !== confirm) {
      setError("The passwords don't match.");
      return;
    }
    setError(null);
    setSubmitting(true);
    try {
      await api.acceptInvite(token, password);
      router.push("/overview");
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Could not accept the invite.");
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout>
      <p className="font-mono text-2xs uppercase tracking-[0.12em] text-faint">Invitation</p>
      {state === "loading" ? (
        <div className="mt-3 space-y-3" role="status" aria-label="Checking the invite">
          <Skeleton className="h-7 w-64" />
          <Skeleton className="h-4 w-80" />
        </div>
      ) : state === "invalid" || !invite ? (
        <>
          <h1 className="mt-2 text-xl font-semibold tracking-tight text-fg">This invite can&apos;t be used</h1>
          <p className="mt-2 text-sm leading-6 text-subtle">
            It may have expired (invites last 7 days), been withdrawn, or been used already. Ask whoever invited you for a new link.
          </p>
          <p className="mt-6 text-sm">
            <Link href="/login" className="text-fg underline underline-offset-2">
              Sign in instead
            </Link>
          </p>
        </>
      ) : (
        <>
          <h1 className="mt-2 text-xl font-semibold tracking-tight text-fg">Join {invite.workspace_name}</h1>
          <p className="mt-1 text-sm text-subtle">
            You&apos;re invited as {ROLE_TEXT[invite.role] ?? invite.role}. Choose a password to finish; the link stops working once it&apos;s used.
          </p>
          <form onSubmit={onSubmit} className="mt-8 space-y-4">
            <div>
              <p className="text-xs font-medium text-muted">Email</p>
              <p className="mt-1 rounded-md border border-line bg-inset px-3 py-2 font-mono text-sm text-fg">{invite.email}</p>
            </div>
            <Field label="Password" hint="At least 12 characters." type="password" value={password} onChange={setPassword} required minLength={12} autoComplete="new-password" autoFocus />
            <Field label="Confirm password" type="password" value={confirm} onChange={setConfirm} required minLength={12} autoComplete="new-password" />
            {error && <ErrorNotice>{error}</ErrorNotice>}
            <Button type="submit" variant="primary" size="lg" loading={submitting} className="w-full">
              {submitting ? "Joining..." : "Join the workspace"}
            </Button>
          </form>
        </>
      )}
    </AuthLayout>
  );
}
