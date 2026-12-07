"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Button, ErrorNotice } from "@cyberditto/ui";
import { api, ApiError } from "@/lib/api";
import { Field } from "@/components/form-field";
import { AuthLayout } from "@/components/auth-layout";

export default function LoginPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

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

  return (
    <AuthLayout>
      <h1 className="text-xl font-semibold tracking-tight text-fg">Sign in</h1>
      <p className="mt-1 text-sm text-subtle">Use the account for this CyberDitto instance.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        <Field label="Email" type="email" value={email} onChange={setEmail} required autoComplete="email" autoFocus />
        <Field label="Password" type="password" value={password} onChange={setPassword} required autoComplete="current-password" />
        {error && <ErrorNotice>{error}</ErrorNotice>}
        <Button type="submit" variant="primary" size="lg" loading={submitting} className="w-full">
          {submitting ? "Signing in..." : "Sign in"}
        </Button>
      </form>
    </AuthLayout>
  );
}
