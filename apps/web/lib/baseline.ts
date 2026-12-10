// Wording and small helpers for "Test a baseline"
// (docs/adr/0024-baseline-validation.md).
import type { BadgeTone } from "@cyberditto/ui";
import type { BaselineAttackDelta, BaselineControlDelta, BaselineFormat, BaselineStatus, BaselineVerdict } from "@/lib/api";

export const VERDICT: Record<BaselineVerdict, { label: string; tone: BadgeTone; explain: string }> = {
  go: {
    label: "Go",
    tone: "blocked",
    explain: "Nothing the twin measured got worse with the baseline applied: no passing check failed, no attack did better and no proven fix was undone.",
  },
  no_go: {
    label: "No-go",
    tone: "missed",
    explain: "The baseline broke or weakened something on the twin. Each blocker below says what, and the evidence behind it.",
  },
  inconclusive: {
    label: "Inconclusive",
    tone: "logged",
    explain: "The twin could not measure enough to answer: the run was refused or stopped, the lab provider has no real machine, or no attack gave a clear result.",
  },
  pending: {
    label: "Testing",
    tone: "detected",
    explain: "The baseline is being applied to the twin and the attacks are running. This page updates by itself.",
  },
};

export const BASELINE_STATUS: Record<BaselineStatus, { label: string; tone: BadgeTone; explain: string }> = {
  ready: { label: "Ready to test", tone: "blocked", explain: "Built from CyberDitto's reviewed fixes, so it can be tested straight away." },
  pending_approval: {
    label: "Needs approval",
    tone: "logged",
    explain: "An uploaded file. An approver must review its settings and approve it before it is applied to any twin.",
  },
  approved: { label: "Approved", tone: "blocked", explain: "An approver reviewed this exact file and approved applying it to twins." },
};

export const FORMAT_LABEL: Record<BaselineFormat, string> = {
  templates: "CyberDitto fixes",
  cyberditto: "CyberDitto baseline file",
  registry_pol: "Group Policy registry.pol",
  audit_csv: "Audit policy backup (audit.csv)",
};

export const CONTROL_EFFECT: Record<BaselineControlDelta["effect"], { label: string; tone: BadgeTone }> = {
  improved: { label: "Now passes", tone: "blocked" },
  weakened: { label: "Now fails", tone: "missed" },
  changed: { label: "Changed", tone: "neutral" },
  unchanged: { label: "No change", tone: "outline" },
};

export const ATTACK_EFFECT: Record<BaselineAttackDelta["effect"], { label: string; tone: BadgeTone }> = {
  improved: { label: "Better defended", tone: "blocked" },
  worse: { label: "Worse", tone: "missed" },
  same: { label: "Same", tone: "outline" },
  unclear: { label: "No clear result", tone: "neutral" },
};

/** Accepted upload extensions, matching the server's parser. */
export const UPLOAD_ACCEPT = ".json,.yaml,.yml,.pol,.csv";

/** Reads a File as base64 (without the data: prefix). */
export async function fileToBase64(file: File): Promise<string> {
  const bytes = new Uint8Array(await file.arrayBuffer());
  let binary = "";
  const chunk = 0x8000;
  for (let i = 0; i < bytes.length; i += chunk) {
    binary += String.fromCharCode(...bytes.subarray(i, i + chunk));
  }
  return btoa(binary);
}

/** A sample CyberDitto baseline, offered as a starting point. */
export const SAMPLE_BASELINE = `cyberditto_baseline: 1
name: Workstation hardening
description: Settings proposed for every workstation.
settings:
  - registry: {path: 'HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa', name: RunAsPPL, value: 1}
  - registry: {path: 'HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\PowerShell\\ScriptBlockLogging', name: EnableScriptBlockLogging, value: 1}
  - audit: {subcategory: Process Creation, setting: success}
  - asr: {rule: 9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2, action: block}
  - defender: {name: PUAProtection, value: 1}
  - service: {name: RemoteRegistry, start: disabled}
  - firewall: {profile: Public, default_inbound: Block}
  - password_policy: {name: MinimumPasswordLength, value: 14}
`;
