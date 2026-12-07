"use client";

import { useState } from "react";
import { ChevronDown, Download, FileCode, FileJson, Grid3x3 } from "lucide-react";
import { Button, DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger, toast } from "@cyberditto/ui";
import { api, ApiError, type ReportFormat } from "@/lib/api";
import { saveBlob } from "@/lib/format";

const FORMATS: { format: ReportFormat; label: string; hint: string; icon: React.ReactNode }[] = [
  { format: "json", label: "JSON report", hint: "Findings, gaps and the score, machine-readable", icon: <FileJson /> },
  { format: "sarif", label: "SARIF 2.1.0", hint: "Failed and unknown controls as results, for SARIF viewers", icon: <FileCode /> },
  { format: "navigator", label: "ATT&CK layer", hint: "Open in MITRE ATT&CK Navigator; techniques scored by gap priority", icon: <Grid3x3 /> },
];

export async function downloadReport(assessmentId: string, format: ReportFormat): Promise<void> {
  const { blob, filename } = await api.downloadReport(assessmentId, format);
  saveBlob(blob, filename);
}

export function ReportExport({ assessmentId }: { assessmentId: string }) {
  const [busy, setBusy] = useState<ReportFormat | null>(null);

  async function download(format: ReportFormat) {
    setBusy(format);
    try {
      await downloadReport(assessmentId, format);
    } catch (err) {
      toast.error("Export failed", { description: err instanceof ApiError ? err.message : undefined });
    } finally {
      setBusy(null);
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button loading={busy !== null} leadingIcon={<Download />}>
          {busy ? "Preparing..." : "Export"}
          <ChevronDown className="text-subtle" aria-hidden />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-80">
        <DropdownMenuLabel>Download report</DropdownMenuLabel>
        {FORMATS.map((f) => (
          <DropdownMenuItem key={f.format} icon={f.icon} onSelect={() => download(f.format)} disabled={busy !== null} className="h-auto items-start py-2">
            <span className="block text-fg">{f.label}</span>
            <span className="block whitespace-normal text-xs text-subtle">{f.hint}</span>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
