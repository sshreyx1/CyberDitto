"use client";

import { useMemo, useState, type FormEvent } from "react";
import { FileUp, ListChecks } from "lucide-react";
import { Badge, Button, Checkbox, CodeBlock, ErrorNotice, Field, Input, Segmented, cn } from "@cyberditto/ui";
import { ApiError, baselinesApi, type Baseline, type BaselineTemplates } from "@/lib/api";
import { fileToBase64, SAMPLE_BASELINE, UPLOAD_ACCEPT } from "@/lib/baseline";
import { plural } from "@/lib/format";
import { SeverityLabel } from "@/lib/status";
import { ExplainedPanel } from "./explained-panel";

type Mode = "templates" | "upload";

function errorText(err: unknown, fallback: string): string {
  if (!(err instanceof ApiError)) return fallback;
  const body = err.body as { not_applied?: { description: string; reason: string }[] } | undefined;
  const first = body?.not_applied?.[0];
  const detail = err.detail || "";
  return first ? `${err.message}: ${first.description} (${first.reason})` : detail ? `${err.message}: ${detail}` : err.message;
}

/**
 * Step 1: propose a baseline, either by picking CyberDitto's reviewed
 * fixes or by uploading a declarative file. The server parses and checks
 * it; nothing is applied anywhere at this step.
 */
export function BaselineSource({ templates, onCreated }: { templates: BaselineTemplates; onCreated: (b: Baseline) => void }) {
  const [mode, setMode] = useState<Mode>("templates");
  const [picked, setPicked] = useState<string[]>(() => templates.presets[0]?.control_ids ?? []);
  const [name, setName] = useState(templates.presets[0]?.name ?? "");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const tooBig = !!file && file.size > templates.limits.max_upload_bytes;

  const settings = useMemo(
    () => templates.fixes.filter((f) => picked.includes(f.control_id)).reduce((n, f) => n + f.settings, 0),
    [picked, templates.fixes],
  );

  const toggle = (id: string) => setPicked((ids) => (ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id]));

  async function submit(e: FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      if (mode === "templates") {
        onCreated(await baselinesApi.fromTemplates(name.trim(), picked));
      } else if (file) {
        onCreated(await baselinesApi.upload(name.trim(), file.name, await fileToBase64(file)));
      }
    } catch (err) {
      setError(errorText(err, "Could not check the baseline."));
    } finally {
      setBusy(false);
    }
  }

  const ready = name.trim() !== "" && (mode === "templates" ? picked.length > 0 : !!file && !tooBig);

  return (
    <ExplainedPanel
      title="1 · Propose a baseline"
      description="Pick CyberDitto's reviewed fixes, or upload a baseline file. Nothing is applied yet."
      explain={
        <>
          <p>
            <span className="font-medium text-fg">CyberDitto fixes</span> are the reviewed fixes behind each check. They are the safest
            source: every change is already known and typed, so they can be tested straight away.
          </p>
          <p>
            <span className="font-medium text-fg">An uploaded file</span> must be declarative: a CyberDitto baseline (JSON or YAML), a Group
            Policy <span className="font-mono">registry.pol</span>, or an audit policy backup (
            <span className="font-mono">audit.csv</span>). Scripts, programs and archives are refused. Each entry becomes one typed change;
            anything that can&apos;t be mapped is listed as not applied. An approver must approve the file before it touches a twin.
          </p>
          <p>
            Files are limited to {Math.round(templates.limits.max_upload_bytes / 1024)} KB and {templates.limits.max_settings} settings. The
            file itself is not kept: only the parsed settings and its SHA-256 fingerprint.
          </p>
        </>
      }
    >
      <form onSubmit={submit} className="space-y-4 p-4">
        <Segmented<Mode>
          label="Baseline source"
          value={mode}
          onValueChange={(m) => {
            setMode(m);
            setError(null);
            if (m === "upload") setName("");
          }}
          options={[
            { value: "templates", label: "CyberDitto fixes" },
            { value: "upload", label: "Upload a file" },
          ]}
        />

        <Field label="Name" hint="Shown in the results, e.g. the change ticket or baseline version.">
          {({ id, describedBy }) => (
            <Input id={id} aria-describedby={describedBy} value={name} maxLength={120} onChange={(e) => setName(e.target.value)} className="max-w-md" />
          )}
        </Field>

        {mode === "templates" ? (
          <div className="space-y-3">
            <div role="group" aria-label="Presets" className="flex flex-wrap gap-2">
              {templates.presets.map((p) => (
                <Button
                  key={p.id}
                  type="button"
                  size="sm"
                  variant={p.control_ids.length === picked.length && p.control_ids.every((c) => picked.includes(c)) ? "primary" : "secondary"}
                  title={p.description}
                  onClick={() => {
                    setPicked(p.control_ids);
                    setName(p.name);
                  }}
                >
                  {p.name}
                </Button>
              ))}
            </div>
            <ul aria-label="Reviewed fixes" className="max-h-80 divide-y divide-line overflow-y-auto rounded-md border border-line">
              {templates.fixes.map((f) => {
                const on = picked.includes(f.control_id);
                return (
                  <li key={f.control_id}>
                    <label className={cn("flex cursor-pointer items-start gap-2.5 px-3 py-2 text-sm", on && "bg-active")}>
                      <Checkbox checked={on} onCheckedChange={() => toggle(f.control_id)} className="mt-0.5" aria-label={`${f.control_id} ${f.title}`} />
                      <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-2">
                          <span className="font-mono text-xs text-subtle">{f.control_id}</span>
                          <span className="text-fg">{f.title}</span>
                          <SeverityLabel severity={f.severity} />
                          {f.reboot_required && <Badge tone="outline">restart</Badge>}
                        </span>
                        <span className="mt-0.5 block text-xs text-subtle">{f.summary}</span>
                        {f.risk && <span className="mt-0.5 block text-xs text-logged">{f.risk}</span>}
                      </span>
                    </label>
                  </li>
                );
              })}
            </ul>
            <p className="text-xs text-subtle">
              {plural(picked.length, "fix", "fixes")} selected · {plural(settings, "setting")}
            </p>
          </div>
        ) : (
          <div className="space-y-3">
            <Field
              label="Baseline file"
              hint={`.json, .yaml, .pol or .csv, up to ${Math.round(templates.limits.max_upload_bytes / 1024)} KB. It is read, never run.`}
              error={tooBig ? "This file is larger than the limit." : undefined}
            >
              {({ id, describedBy, invalid }) => (
                <Input
                  id={id}
                  type="file"
                  accept={UPLOAD_ACCEPT}
                  aria-describedby={describedBy}
                  aria-invalid={invalid}
                  onChange={(e) => {
                    const f = e.target.files?.[0] ?? null;
                    setFile(f);
                    if (f && !name) setName(f.name.replace(/\.[^.]+$/, "").slice(0, 120));
                  }}
                  className="max-w-md"
                />
              )}
            </Field>
            <details className="rounded-md border border-line">
              <summary className="cursor-pointer px-3 py-2 text-sm text-fg">The CyberDitto baseline format</summary>
              <div className="space-y-2 border-t border-line p-3 text-xs text-muted">
                <p>
                  One entry per setting. Each entry names exactly one of: <span className="font-mono">registry</span>,{" "}
                  <span className="font-mono">registry_delete</span>, <span className="font-mono">audit</span>,{" "}
                  <span className="font-mono">defender</span>, <span className="font-mono">asr</span>, <span className="font-mono">service</span>,{" "}
                  <span className="font-mono">firewall</span> or <span className="font-mono">password_policy</span>. Registry values must be under
                  HKLM. Unknown fields are refused.
                </p>
                <CodeBlock caption="baseline.yaml">{SAMPLE_BASELINE}</CodeBlock>
              </div>
            </details>
          </div>
        )}

        {error && <ErrorNotice>{error}</ErrorNotice>}
        <Button type="submit" variant="primary" loading={busy} disabled={!ready} leadingIcon={mode === "templates" ? <ListChecks /> : <FileUp />}>
          {mode === "templates" ? "Build the baseline" : "Check the file"}
        </Button>
      </form>
    </ExplainedPanel>
  );
}
