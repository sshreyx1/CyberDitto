"use client";

import { useEffect, useState, useSyncExternalStore, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Fingerprint } from "lucide-react";
import { Button, ErrorNotice } from "@cyberditto/ui";
import { api, ApiError } from "@/lib/api";
import { Field } from "@/components/form-field";
import { AuthLayout } from "@/components/auth-layout";
import { passkeyCancelled, passkeysSupported, signInWithPasskey } from "@/lib/passkeys";

// Whether this browser can use passkeys does not change while the page is
// open. The server render assumes it can't, so the button only appears
// where it works.
const noSubscribe = () => () => {};

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [passkeyBusy, setPasskeyBusy] = useState(false);
  const canUsePasskey = useSyncExternalStore(noSubscribe, passkeysSupported, () => false);

  // "/" is the public site now, so first-run setup is reached from here: an
  // instance with no owner yet sends the visitor to /setup.
  useEffect(() => {
    let cancelled = false;
    api
      .setupStatus()
      .then(({ initialized }) => {
        if (!cancelled && !initialized) router.replace("/setup");
      })
      .catch(() => {
        // API unreachable: the sign-in form still renders and reports errors on submit.
      });
    return () => {
      cancelled = true;
    };
  }, [router]);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await api.login(email, password);
      router.push("/overview");
    } catch (err) {
      // Deliberately generic, matching the API's own no-enumeration
      // behaviour (docs/MASTER_PLAN.md §6.2): this page never says which
      // of email/password was wrong.
      setError(err instanceof ApiError && err.status === 429 ? "Too many attempts. Try again in a minute." : "Invalid email or password.");
    } finally {
      setSubmitting(false);
    }
  }

  // Usernameless: the browser offers the passkeys it has for this site.
  async function onPasskey() {
    setError(null);
    setPasskeyBusy(true);
    try {
      await signInWithPasskey();
      router.push("/overview");
    } catch (err) {
      if (!passkeyCancelled(err)) {
        setError(err instanceof ApiError && err.status === 429 ? "Too many attempts. Try again in a minute." : "That passkey was not accepted.");
      }
    } finally {
      setPasskeyBusy(false);
    }
  }

  return (
    <AuthLayout>
      <h1 className="text-xl font-semibold tracking-tight text-fg">Sign in</h1>
      <p className="mt-1 text-sm text-subtle">Use the account for this CyberDitto instance.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Email" type="email" value={email} onChange={setEmail} required autoComplete="email" autoFocus />
        <Field label="Password" type="password" value={password} onChange={setPassword} required autoComplete="current-password" />
        {error && <ErrorNotice>{error}</ErrorNotice>}
        <Button type="submit" variant="primary" size="lg" loading={submitting} disabled={passkeyBusy} className="w-full">
          {submitting ? "Signing in..." : "Sign in"}
        </Button>
      </form>
      {canUsePasskey && (
        <>
          <div className="my-5 flex items-center gap-3 text-xs text-faint" aria-hidden>
            <span className="h-px flex-1 bg-line" />
            or
            <span className="h-px flex-1 bg-line" />
          </div>
          <Button
            type="button"
            variant="secondary"
            size="lg"
            loading={passkeyBusy}
            disabled={submitting}
            leadingIcon={<Fingerprint />}
            className="w-full"
            onClick={onPasskey}
          >
            Sign in with a passkey
          </Button>
        </>
      )}
    </AuthLayout>
  );
}
