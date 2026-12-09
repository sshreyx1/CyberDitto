"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { Button, ErrorNotice } from "@cyberditto/ui";
import { api, ApiError } from "@/lib/api";
import { Field } from "@/components/form-field";
import { AuthLayout } from "@/components/auth-layout";

export default function SetupPage() {
  const router = useRouter();
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [setupCode, setSetupCode] = useState("");
  const [codeRequired, setCodeRequired] = useState(false);

  useEffect(() => {
    api
      .setupStatus()
      .then((s) => setCodeRequired(Boolean(s.setup_code_required)))
      .catch(() => {});
  }, []);
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  async function onSubmit(e: FormEvent) {
    e.preventDefault();
    setError(null);
    setSubmitting(true);
    try {
      await api.setup(email, password, codeRequired ? setupCode.trim() : undefined);
      router.push("/login");
    } catch (err) {
      setError(err instanceof ApiError ? err.detail || err.message : "Setup failed.");
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <AuthLayout>
      <p className="font-mono text-2xs uppercase tracking-[0.12em] text-faint">First-run setup</p>
      <h1 className="mt-2 text-xl font-semibold tracking-tight text-fg">Create the owner account</h1>
      <p className="mt-1 text-sm text-subtle">This only happens once, for the first person to set up this CyberDitto instance.</p>
      <form onSubmit={onSubmit} className="mt-8 space-y-4">
        {codeRequired && (
          <Field
            label="Setup code"
            hint="The CD_SETUP_TOKEN set for this install (on minikube, task k8s:status shows it), or the code the API printed to its log at start. It works once, and stops anyone else claiming this instance first."
            value={setupCode}
            onChange={setSetupCode}
            required
            autoComplete="off"
          />
        )}
        <Field label="Email" type="email" value={email} onChange={setEmail} required autoComplete="email" autoFocus />
        <Field
          label="Password"
          hint="At least 12 characters."
          type="password"
          value={password}
          onChange={setPassword}
          required
          minLength={12}
          autoComplete="new-password"
        />
        {error && <ErrorNotice>{error}</ErrorNotice>}
        <Button type="submit" variant="primary" size="lg" loading={submitting} className="w-full">
          {submitting ? "Creating..." : "Create owner account"}
        </Button>
      </form>
    </AuthLayout>
  );
}
