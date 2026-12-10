// Synthetic API fixtures for the offline demo (/demo), the Playwright smoke
// tests and the screenshots.
// Every value here is invented: no real machine, scan, user or catalog
// command. Types come from the real client so the fixtures cannot drift
// from what the API returns.
import type {
  Asset,
  Assessment,
  AssessmentDiff,
  AttackCatalog,
  Baseline,
  BaselineTemplates,
  BaselineValidation,
  CopilotApproval,
  CopilotMessage,
  CopilotStatus,
  CopilotThread,
  EmulationRun,
  Finding,
  GapsResult,
  Me,
  RemediationPlan,
  SnapshotSummary,
  Twin,
} from "../lib/api";
import type { ExecutionDetections, RunDetections } from "../lib/api";

export const NOW = "2026-12-07T10:00:00Z";

// Deterministic, UUID-shaped ids (FNV-1a of a label), so screenshots and
// assertions are stable across runs.
function hex(label: string, length: number): string {
  let h = 0x811c9dc5;
  let out = "";
  for (let round = 0; out.length < length; round++) {
    for (const ch of `${label}#${round}`) h = Math.imul(h ^ ch.charCodeAt(0), 0x01000193) >>> 0;
    out += h.toString(16).padStart(8, "0");
  }
  return out.slice(0, length);
}
const id = (prefix: string, n: number) => {
  const x = hex(`${prefix}${n}`, 32);
  return `${x.slice(0, 8)}-${x.slice(8, 12)}-4${x.slice(13, 16)}-a${x.slice(17, 20)}-${x.slice(20, 32)}`;
};
const WS = id("w", 1);

export const me: Me = { user_id: id("u", 1), email: "owner@example.test", workspace_id: WS, role: "owner", approver: true };

export const assets: Asset[] = [
  { id: id("a", 1), workspace_id: WS, name: "lab-ws-01", created_at: "2026-11-12T09:00:00Z", updated_at: "2026-12-06T16:20:00Z" },
  { id: id("a", 2), workspace_id: WS, name: "lab-ws-02", created_at: "2026-11-14T11:30:00Z", updated_at: "2026-11-30T08:10:00Z" },
  { id: id("a", 3), workspace_id: WS, name: "kiosk-03", created_at: "2026-11-20T15:45:00Z", updated_at: "2026-11-20T15:45:00Z" },
];

// v1 predates signing; v2 pinned the machine's key; v3 came after a
// reinstall, so it is flagged until someone trusts the new key.
export const snapshots: SnapshotSummary[] = [
  { id: id("s", 3), asset_id: assets[0]!.id, version: 3, sha256: "9f2c6a1be0d34c7a8b5e6f7081a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4", created_at: "2026-12-06T16:20:00Z", signature: "key_changed" },
  { id: id("s", 2), asset_id: assets[0]!.id, version: 2, sha256: "1a2b3c4d5e6f708192a3b4c5d6e7f8091a2b3c4d5e6f708192a3b4c5d6e7f809", created_at: "2026-11-28T10:05:00Z", signature: "verified" },
  { id: id("s", 1), asset_id: assets[0]!.id, version: 1, sha256: "ab01cd23ef45ab67cd89ef01ab23cd45ef67ab89cd01ef23ab45cd67ef89ab01", created_at: "2026-11-12T09:30:00Z", signature: "unsigned" },
];

const f = (
  control_id: string,
  title: string,
  category: string,
  severity: Finding["severity"],
  status: Finding["status"],
  techniques: string[],
  observed: unknown = null,
): Finding => ({
  control_id,
  title,
  category,
  severity,
  status,
  observed,
  expected: status === "not_applicable" ? "" : "Setting matches the hardened baseline.",
  reason:
    status === "pass"
      ? "The snapshot value matches the expected value."
      : status === "fail"
        ? "The snapshot value differs from the expected value."
        : status === "unknown"
          ? "The collector did not capture this setting."
          : "Does not apply to this edition.",
  remediation: "Apply the baseline value, then re-collect and re-assess.",
  techniques,
});

export const findings: Finding[] = [
  f("CD-FW-001", "Windows Firewall is on for every profile", "Network", "high", "fail", ["T1562.004"], { domain: true, private: true, public: false }),
  f("CD-FW-002", "Inbound connections are blocked by default", "Network", "medium", "pass", ["T1021.001"], { default_inbound: "block" }),
  f("CD-AV-001", "Defender real-time protection is on", "Endpoint protection", "high", "pass", ["T1562.001"], { realtime: true }),
  f("CD-AV-002", "Antivirus signatures are no more than 7 days old", "Endpoint protection", "medium", "unknown", []),
  f("CD-UAC-001", "User Account Control is enabled", "Privilege", "high", "fail", ["T1548.002"], { EnableLUA: 0 }),
  f("CD-UAC-002", "Admin approval prompts on the secure desktop", "Privilege", "medium", "fail", ["T1548.002"], { PromptOnSecureDesktop: 0 }),
  f("CD-LSA-001", "LSA protection (RunAsPPL) is enabled", "Credential protection", "high", "fail", ["T1003.001"], { RunAsPPL: 0 }),
  f("CD-LSA-002", "WDigest plaintext credential caching is off", "Credential protection", "high", "pass", ["T1003.001"], { UseLogonCredential: 0 }),
  f("CD-ACC-001", "Built-in Administrator account is disabled", "Accounts", "medium", "pass", ["T1078.003"], { enabled: false }),
  f("CD-ACC-002", "Guest account is disabled", "Accounts", "low", "pass", ["T1078.001"], { enabled: false }),
  f("CD-ACC-003", "Minimum password length is at least 14", "Accounts", "medium", "fail", ["T1110"], { min_length: 8 }),
  f("CD-LOG-001", "PowerShell script block logging is on", "Logging", "medium", "fail", ["T1059.001"], { EnableScriptBlockLogging: 0 }),
  f("CD-BOOT-001", "Secure Boot is enabled", "Boot integrity", "high", "pass", ["T1542.003"], { secure_boot: true }),
  f("CD-DISK-001", "System drive is encrypted", "Data protection", "high", "not_applicable", ["T1005"]),
  f("CD-RDP-001", "RDP requires Network Level Authentication", "Remote access", "medium", "pass", ["T1021.001"], { UserAuthentication: 1 }),
  f("CD-SMB-001", "SMBv1 is disabled", "Network", "high", "pass", ["T1210"], { smb1: false }),
];

function counts(list: Finding[]) {
  return {
    passed: list.filter((x) => x.status === "pass").length,
    failed: list.filter((x) => x.status === "fail").length,
    unknown: list.filter((x) => x.status === "unknown").length,
    not_applicable: list.filter((x) => x.status === "not_applicable").length,
  };
}

const baseAssessment = (n: number, score: number, created_at: string, twin = false): Assessment => ({
  id: id("e", n),
  snapshot_id: snapshots[n % 2 === 0 ? 0 : 1]!.id,
  twin_id: twin ? id("t", 1) : null,
  engine: "native",
  engine_version: "1.4.0",
  score,
  counts: counts(findings),
  created_at,
});

// The newest scan of lab-ws-01 (v3), taken after the fix-verifying run r5
// below: an update put LSA protection and script block logging back, two
// fixes the twin had proved, so the console shows drift.
const driftScan: Assessment = { ...baseAssessment(7, 52.4, "2026-12-07T09:30:00Z"), snapshot_id: snapshots[0]!.id };

// Newest first, as the API lists them.
export const assessments: Assessment[] = [
  driftScan,
  baseAssessment(6, 61.4, "2026-12-06T16:25:00Z", true),
  baseAssessment(5, 57.1, "2026-12-02T09:40:00Z"),
  baseAssessment(4, 57.1, "2026-11-28T10:10:00Z"),
  baseAssessment(3, 52.3, "2026-11-22T14:00:00Z"),
  baseAssessment(2, 47.6, "2026-11-16T11:00:00Z"),
  baseAssessment(1, 42.9, "2026-11-12T09:35:00Z"),
];

export const latestAssessment: Assessment = { ...assessments[0]!, findings };

export const gaps: GapsResult = {
  assessment_id: latestAssessment.id,
  snapshot_id: latestAssessment.snapshot_id,
  evidence_base: { twins: [id("t", 1)], runs: 2, observations: 9 },
  formula: "severity × exploitability × exposure",
  gaps: [
    {
      control_id: "CD-LSA-001",
      title: "LSA protection (RunAsPPL) is enabled",
      category: "Credential protection",
      severity: "high",
      reason: "RunAsPPL is 0 in the snapshot.",
      remediation: "Set HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa\\RunAsPPL to 1 and reboot.",
      priority: 15,
      factors: [
        { name: "severity", value: 5, explanation: "High-severity control." },
        { name: "exploitability", value: 3, explanation: "A linked technique succeeded on a twin of this snapshot." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1003.001", evidence: "succeeded", observations: [{ run_id: id("r", 1), test_name: "Dump LSASS with a signed helper", outcome: "missed" }] }],
    },
    {
      control_id: "CD-UAC-001",
      title: "User Account Control is enabled",
      category: "Privilege",
      severity: "high",
      reason: "EnableLUA is 0 in the snapshot.",
      remediation: "Set EnableLUA to 1 and reboot.",
      priority: 10,
      factors: [
        { name: "severity", value: 5, explanation: "High-severity control." },
        { name: "exploitability", value: 2, explanation: "No linked technique has been executed yet." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1548.002", evidence: "untested", observations: [] }],
    },
    {
      control_id: "CD-FW-001",
      title: "Windows Firewall is on for every profile",
      category: "Network",
      severity: "high",
      reason: "The public profile is off.",
      remediation: "Turn the firewall on for the public profile.",
      priority: 5,
      factors: [
        { name: "severity", value: 5, explanation: "High-severity control." },
        { name: "exploitability", value: 1, explanation: "Linked techniques were blocked on a twin." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1562.004", evidence: "blocked", observations: [{ run_id: id("r", 1), test_name: "Disable firewall via netsh", outcome: "blocked" }] }],
    },
    {
      control_id: "CD-LOG-001",
      title: "PowerShell script block logging is on",
      category: "Logging",
      severity: "medium",
      reason: "EnableScriptBlockLogging is 0 in the snapshot.",
      remediation: "Enable script block logging by policy.",
      priority: 4.5,
      factors: [
        { name: "severity", value: 3, explanation: "Medium-severity control." },
        { name: "exploitability", value: 1.5, explanation: "A linked technique ran and was only logged." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1059.001", evidence: "succeeded", observations: [{ run_id: id("r", 1), test_name: "Encoded PowerShell command", outcome: "logged" }] }],
    },
    {
      control_id: "CD-UAC-002",
      title: "Admin approval prompts on the secure desktop",
      category: "Privilege",
      severity: "medium",
      reason: "PromptOnSecureDesktop is 0 in the snapshot.",
      remediation: "Set PromptOnSecureDesktop to 1.",
      priority: 3,
      factors: [
        { name: "severity", value: 3, explanation: "Medium-severity control." },
        { name: "exploitability", value: 1, explanation: "No evidence either way." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1548.002", evidence: "untested", observations: [] }],
    },
    {
      control_id: "CD-ACC-003",
      title: "Minimum password length is at least 14",
      category: "Accounts",
      severity: "medium",
      reason: "Minimum length is 8.",
      remediation: "Raise the minimum password length to 14.",
      priority: 3,
      factors: [
        { name: "severity", value: 3, explanation: "Medium-severity control." },
        { name: "exploitability", value: 1, explanation: "No evidence either way." },
        { name: "exposure", value: 1, explanation: "No asset criticality recorded yet." },
      ],
      techniques: [{ technique_id: "T1110", evidence: "untested", observations: [] }],
    },
  ],
};

// Proof comes from the fix-verifying run r5 below (twin 1, as the API
// finds it: the latest completed verification on a twin of this snapshot).
export const remediation: RemediationPlan = {
  filename: "cyberditto-remediation-lab-ws-01.ps1",
  automated: [
    {
      control_id: "CD-LSA-001",
      summary: "Set RunAsPPL to 1",
      reboot_required: true,
      risk: "Unsigned LSA plug-ins stop loading.",
      proof: "attack",
      attacks: [{ technique_id: "T1003.001", test_name: "Dump LSASS with a signed helper", before: "missed", after: "blocked" }],
    },
    {
      control_id: "CD-UAC-001",
      summary: "Set EnableLUA to 1",
      reboot_required: true,
      risk: "",
      proof: "attack",
      attacks: [{ technique_id: "T1548.002", test_name: "Registry hijack auto-elevation", before: "missed", after: "detected" }],
    },
    {
      control_id: "CD-LOG-001",
      summary: "Enable PowerShell script block logging",
      reboot_required: false,
      risk: "Larger event log volume.",
      proof: "attack",
      attacks: [{ technique_id: "T1087.001", test_name: "Enumerate local users", before: "missed", after: "logged" }],
    },
    {
      control_id: "CD-UAC-002",
      summary: "Set PromptOnSecureDesktop to 1",
      reboot_required: false,
      risk: "",
      proof: "attack",
      attacks: [{ technique_id: "T1548.002", test_name: "Registry hijack auto-elevation", before: "missed", after: "detected" }],
    },
    { control_id: "CD-SMB-002", summary: "Require SMB signing on the server", reboot_required: false, risk: "Very old SMB clients can't connect.", proof: "twin", attacks: [] },
    { control_id: "CD-FW-001", summary: "Turn the firewall on for the public profile", reboot_required: false, risk: "", proof: "untested", attacks: [] },
  ],
  manual: [{ control_id: "CD-ACC-003", title: "Minimum password length is at least 14", remediation: "Change the domain or local password policy." }],
  skipped: [],
  verified: { run_id: "", twin_id: "", at: "2026-12-07T08:12:00Z", score_before: 48.3, score_after: 76.7 },
};

// The re-test story: the scan before the twin's assessment, against it.
export const diff: AssessmentDiff = {
  before: assessments[2]!,
  after: assessments[1]!,
  changes: [
    { control_id: "CD-LOG-001", title: "PowerShell script block logging is on", severity: "medium", before: "pass", after: "fail", direction: "regressed" },
    { control_id: "CD-AV-001", title: "Defender real-time protection is on", severity: "high", before: "fail", after: "pass", direction: "improved" },
    { control_id: "CD-SMB-001", title: "SMBv1 is disabled", severity: "high", before: "fail", after: "pass", direction: "improved" },
    { control_id: "CD-AV-002", title: "Antivirus signatures are no more than 7 days old", severity: "medium", before: "pass", after: "unknown", direction: "changed" },
  ],
};

// Drift: lab-ws-01's newest scan against its previous one (v2). Two of the
// settings that got worse had fixes the twin proved (run r5); the firewall
// one was never tested.
export const driftDiff: AssessmentDiff = {
  before: assessments[2]!,
  after: driftScan,
  changes: [
    { control_id: "CD-LSA-001", title: "LSA protection (RunAsPPL) is enabled", severity: "high", before: "pass", after: "fail", direction: "regressed" },
    { control_id: "CD-LOG-001", title: "PowerShell script block logging is on", severity: "medium", before: "pass", after: "fail", direction: "regressed" },
    { control_id: "CD-FW-001", title: "Windows Firewall is on for every profile", severity: "high", before: "pass", after: "fail", direction: "regressed" },
    { control_id: "CD-AV-001", title: "Defender real-time protection is on", severity: "high", before: "fail", after: "pass", direction: "improved" },
    { control_id: "CD-AV-002", title: "Antivirus signatures are no more than 7 days old", severity: "medium", before: "pass", after: "unknown", direction: "changed" },
  ],
};

const test = (n: number, technique_id: string, technique_name: string, name: string, risk_tier: "benign" | "intrusive", elevation_required = false) => ({
  guid: `00000000-0000-4000-9000-${String(n).padStart(12, "0")}`,
  technique_id,
  technique_name,
  name,
  description: "Synthetic fixture test used by the console's UI tests.",
  executor: "powershell",
  elevation_required,
  command: `Write-Output "synthetic fixture ${n}"`,
  cleanup: n % 2 === 0 ? `Write-Output "cleanup ${n}"` : undefined,
  risk_tier,
  curation_note: "Fixture: no real command.",
});

const tests = [
  test(1, "T1003.001", "OS Credential Dumping: LSASS Memory", "Dump LSASS with a signed helper", "intrusive", true),
  test(2, "T1003.002", "OS Credential Dumping: Security Account Manager", "Copy registry hives", "intrusive", true),
  test(3, "T1548.002", "Abuse Elevation Control Mechanism: Bypass User Account Control", "Registry hijack auto-elevation", "intrusive"),
  test(4, "T1059.001", "Command and Scripting Interpreter: PowerShell", "Encoded PowerShell command", "benign"),
  test(5, "T1562.004", "Impair Defenses: Disable or Modify System Firewall", "Disable firewall via netsh", "intrusive", true),
  test(6, "T1087.001", "Account Discovery: Local Account", "Enumerate local users", "benign"),
  test(7, "T1082", "System Information Discovery", "Collect system information", "benign"),
  test(8, "T1053.005", "Scheduled Task/Job: Scheduled Task", "Create a scheduled task", "intrusive", true),
];

export const catalog: AttackCatalog = {
  source: "atomic-red-team",
  repository: "example/atomic-fixtures",
  commit: "0123456789abcdef0123456789abcdef01234567",
  commit_date: "2026-10-01",
  license: "MIT",
  verified: true,
  verification_detail: "",
  authorisation_statement: "I am authorised to run attack techniques against this lab twin, and it is isolated from production.",
  limits: { max_tests_per_run: 20, max_run_seconds: 900, max_test_seconds: 120 },
  tests,
  scenarios: [
    { id: "credential-access", name: "Credential access", description: "LSASS and registry hive credential theft.", test_guids: [tests[0]!.guid, tests[1]!.guid] },
    { id: "uac-bypass", name: "UAC bypass", description: "Auto-elevation abuse and UAC changes.", test_guids: [tests[2]!.guid] },
    { id: "discovery", name: "Discovery", description: "Local reconnaissance after initial access.", test_guids: [tests[5]!.guid, tests[6]!.guid, tests[3]!.guid] },
    { id: "defense-evasion", name: "Defense evasion", description: "Turning off host defences.", test_guids: [tests[4]!.guid, tests[7]!.guid] },
    { id: "discovery-broad", name: "Discovery (broad)", description: "Every eligible discovery test, not just the core few.", test_guids: [tests[5]!.guid, tests[6]!.guid, tests[3]!.guid, tests[0]!.guid, tests[2]!.guid] },
  ],
  campaigns: [
    {
      id: "chain-foothold",
      name: "Foothold to persistence",
      description: "Discovery -> credential access -> persistence. The intruder reads the box, copies the SAM hive off disk, then pins a scheduled task to the stolen copy so the foothold survives a reboot.",
      steps: [
        { test_guid: tests[6]!.guid, tactic: "Discovery", produces: [{ name: "host_name", type: "hostname", pattern: "Host Name:\\s+(\\S+)" }] },
        { test_guid: tests[1]!.guid, tactic: "Credential Access", produces: [{ name: "hive_path", type: "path", pattern: "(%temp%\\\\sam)" }] },
        { test_guid: tests[7]!.guid, tactic: "Persistence", needs: [{ fact: "hive_path", input: "task_command" }] },
      ],
    },
    {
      id: "chain-blindspot",
      name: "Carve a blind spot, then run",
      description: "Discovery -> defense evasion -> execution. The intruder enumerates the file system, excludes a staging directory from Defender, then runs an encoded payload from that now-unscanned location.",
      steps: [
        { test_guid: tests[6]!.guid, tactic: "Discovery", produces: [{ name: "staging_dir", type: "path", pattern: "(%temp%)" }] },
        { test_guid: tests[4]!.guid, tactic: "Defense Evasion", needs: [{ fact: "staging_dir", input: "excluded_folder" }] },
        { test_guid: tests[3]!.guid, tactic: "Execution" },
      ],
    },
  ],
  controls: [
    { id: "CD-LSA-002", title: "LAN Manager password hashes are not stored", category: "Credential protection", severity: "high", techniques: ["T1003.002"], automated: true },
    { id: "CD-LSA-001", title: "LSA runs as a protected process", category: "Credential protection", severity: "high", techniques: ["T1003.001"], automated: true },
    { id: "CD-FW-001", title: "Windows Firewall is on for every profile", category: "Network", severity: "high", techniques: ["T1562.004"], automated: true },
    { id: "CD-UAC-001", title: "User Account Control is enabled", category: "Privilege", severity: "high", techniques: ["T1548.002"], automated: true },
    { id: "CD-LOG-001", title: "PowerShell script block logging is on", category: "Logging", severity: "medium", techniques: ["T1059.001"], automated: true },
    { id: "CD-AUD-001", title: "Process creation is audited", category: "Logging", severity: "medium", techniques: ["T1053.005", "T1082"], automated: true },
    { id: "CD-LSA-004", title: "Anonymous enumeration of accounts is blocked", category: "Credential protection", severity: "medium", techniques: ["T1087.001"], automated: false },
  ],
};

// A measured twin: 13 of 14 comparable settings matched (synthetic).
const twinReport: NonNullable<Twin["fidelity_report"]> = {
  score: 92.9,
  matched: 13,
  compared: 14,
  plan_size: 9,
  plan_failures: 0,
  items: [
    { category: "firewall", setting: "Domain.Enabled", source: "true", twin: "true", status: "match" },
    { category: "firewall", setting: "Private.Enabled", source: "true", twin: "true", status: "match" },
    { category: "firewall", setting: "Public.Enabled", source: "false", twin: "false", status: "match" },
    { category: "defender", setting: "RealTimeProtectionEnabled", source: "true", twin: "true", status: "match" },
    { category: "defender", setting: "AntivirusSignatureAge", source: "2", twin: "", status: "unknown" },
    { category: "lsa", setting: "RunAsPPL", source: "0", twin: "0", status: "match" },
    { category: "uac", setting: "EnableLUA", source: "1", twin: "1", status: "match" },
    { category: "uac", setting: "ConsentPromptBehaviorAdmin", source: "0", twin: "5", status: "mismatch" },
    { category: "logging", setting: "EnableScriptBlockLogging", source: "0", twin: "0", status: "match" },
    { category: "software", setting: "installed", source: "47 packages", twin: "", status: "not_replicated" },
  ],
  known_gaps: [
    { category: "software", reason: "installed applications are not copied into the twin" },
    { category: "vbs", reason: "virtualisation-based security needs nested virtualisation the lab does not expose" },
  ],
};

export const twins: Twin[] = [
  { id: id("t", 1), workspace_id: WS, snapshot_id: snapshots[0]!.id, name: "lab-ws-01 · twin 1", provider: "qemu", state: "ready", fidelity_score: 92.9, fidelity_report: twinReport, created_at: "2026-12-06T16:30:00Z", updated_at: "2026-12-06T16:31:00Z" },
  { id: id("t", 2), workspace_id: WS, snapshot_id: snapshots[1]!.id, name: "lab-ws-01 · twin 2", provider: "fake", state: "running", fidelity_score: null, fidelity_report: null, created_at: "2026-12-01T12:00:00Z", updated_at: "2026-12-05T09:00:00Z" },
  { id: id("t", 3), workspace_id: WS, snapshot_id: snapshots[0]!.id, name: "lab-ws-01 · twin 3", provider: "fake", state: "provisioning", fidelity_score: null, fidelity_report: null, created_at: "2026-12-07T09:58:00Z", updated_at: "2026-12-07T09:59:00Z" },
  { id: id("t", 4), workspace_id: WS, snapshot_id: snapshots[2]!.id, name: "lab-ws-02 · twin 1", provider: "fake", state: "destroyed", fidelity_score: null, fidelity_report: null, created_at: "2026-11-13T10:00:00Z", updated_at: "2026-11-20T10:00:00Z" },
];

const preflight = (allPass: boolean) => [
  { id: "twin", name: "Target is a built twin", passed: true, detail: "twin is ready" },
  { id: "isolation", name: "Lab is isolated", passed: true, detail: "internal switch only; egress probe failed as expected" },
  { id: "catalog", name: "Catalog verified", passed: true, detail: "hash manifest matches" },
  { id: "tiers", name: "No destructive tests", passed: true, detail: "" },
  { id: "limits", name: "Within run limits", passed: true, detail: "" },
  { id: "approver", name: "Approver acknowledged authorisation", passed: allPass, detail: allPass ? "" : "authorisation was not acknowledged" },
];

type Ex = EmulationRun["executions"][number];
const exec = (t: (typeof tests)[number], outcome: Ex["outcome"], at: string, detail = "", evidence: Ex["evidence"] = null) => ({
  test_guid: t.guid,
  technique_id: t.technique_id,
  test_name: t.name,
  risk_tier: t.risk_tier,
  outcome,
  detail,
  evidence,
  started_at: at,
  finished_at: new Date(new Date(at).getTime() + 7000).toISOString(),
});

const runBase = {
  catalog_source: "atomic-red-team",
  catalog_commit: catalog.commit,
  authorisation_statement: catalog.authorisation_statement,
  authorised_by: me.email,
};

export const runs: EmulationRun[] = [
  {
    ...runBase,
    id: id("r", 4),
    twin_id: twins[1]!.id,
    scenario_id: "defense-evasion",
    test_guids: [tests[4]!.guid, tests[7]!.guid],
    status: "running",
    detail: "Executing tests on the twin.",
    preflight: preflight(true),
    provider: "qemu",
    executions: [exec(tests[4]!, "blocked", "2026-12-07T09:59:10Z", "Blocked by policy.")],
    created_at: "2026-12-07T09:59:00Z",
    finished_at: null,
  },
  {
    ...runBase,
    id: id("r", 1),
    twin_id: twins[0]!.id,
    scenario_id: "credential-access",
    test_guids: [tests[0]!.guid, tests[1]!.guid, tests[3]!.guid, tests[2]!.guid, tests[5]!.guid],
    status: "completed",
    detail: "All tests reported.",
    preflight: preflight(true),
    provider: "qemu",
    executions: [
      exec(tests[0]!, "missed", "2026-12-06T17:00:05Z", "No prevention, no telemetry."),
      exec(tests[1]!, "detected", "2026-12-06T17:00:15Z", "Alert raised.", {
        rule: "defender_detect_completed",
        exit_code: 0,
        timed_out: false,
        stdout: "Operation completed.",
        defender_events: [
          { log: "Microsoft-Windows-Windows Defender/Operational", event_id: 1116, time: "2026-12-06T17:00:17Z", summary: "Microsoft Defender Antivirus has detected suspicious behaviour." },
        ],
      }),
      exec(tests[3]!, "logged", "2026-12-06T17:00:25Z", "Script block logged, no alert."),
      exec(tests[2]!, "missed", "2026-12-06T17:00:35Z"),
      exec(tests[5]!, "detected", "2026-12-06T17:00:45Z"),
    ],
    created_at: "2026-12-06T17:00:00Z",
    finished_at: "2026-12-06T17:00:55Z",
  },
  {
    ...runBase,
    id: id("r", 2),
    twin_id: twins[0]!.id,
    scenario_id: "discovery",
    test_guids: [tests[5]!.guid, tests[6]!.guid, tests[3]!.guid],
    status: "completed",
    detail: "All tests recorded.",
    preflight: preflight(true),
    provider: "fake",
    executions: [
      exec(tests[5]!, "not_executed", "2026-12-05T11:00:05Z", "fake provider: nothing executed"),
      exec(tests[6]!, "not_executed", "2026-12-05T11:00:06Z", "fake provider: nothing executed"),
      exec(tests[3]!, "not_executed", "2026-12-05T11:00:07Z", "fake provider: nothing executed"),
    ],
    created_at: "2026-12-05T11:00:00Z",
    finished_at: "2026-12-05T11:00:08Z",
  },
  {
    ...runBase,
    id: id("r", 3),
    twin_id: twins[0]!.id,
    scenario_id: "uac-bypass",
    test_guids: [tests[2]!.guid],
    status: "preflight_failed",
    detail: "Preflight refused the run: authorisation was not acknowledged.",
    preflight: preflight(false),
    provider: "qemu",
    authorisation_statement: "",
    executions: [],
    created_at: "2026-12-04T15:00:00Z",
    finished_at: "2026-12-04T15:00:00Z",
  },
  {
    ...runBase,
    id: id("r", 5),
    twin_id: twins[0]!.id,
    scenario_id: "credential-access",
    test_guids: [tests[0]!.guid, tests[1]!.guid, tests[2]!.guid, tests[5]!.guid, tests[7]!.guid],
    status: "completed",
    detail: "all tests attempted; twin reverted",
    preflight: preflight(true),
    provider: "qemu",
    verify_fixes: true,
    executions: [
      { ...exec(tests[0]!, "missed", "2026-12-07T08:00:05Z", "missed: the command completed and no alert or log entry was produced"), phase: "before" },
      { ...exec(tests[1]!, "detected", "2026-12-07T08:00:15Z", "detected: Microsoft Defender raised an alert, but the command completed"), phase: "before" },
      { ...exec(tests[2]!, "missed", "2026-12-07T08:00:25Z", "missed: the command completed and no alert or log entry was produced"), phase: "before" },
      { ...exec(tests[5]!, "missed", "2026-12-07T08:00:35Z", "missed: the command completed and no alert or log entry was produced"), phase: "before" },
      { ...exec(tests[7]!, "missed", "2026-12-07T08:00:45Z", "missed: the command completed and no alert or log entry was produced"), phase: "before" },
      { ...exec(tests[0]!, "blocked", "2026-12-07T08:10:05Z", "blocked: Windows denied the operation (\"Access is denied\") with no antivirus alert"), phase: "after" },
      { ...exec(tests[1]!, "detected", "2026-12-07T08:10:15Z", "detected: Microsoft Defender raised an alert, but the command completed"), phase: "after" },
      { ...exec(tests[2]!, "detected", "2026-12-07T08:10:25Z", "detected: Microsoft Defender raised an alert, but the command completed"), phase: "after" },
      { ...exec(tests[5]!, "logged", "2026-12-07T08:10:35Z", "logged: no alert, but the twin's event logs recorded it (0 process / 3 script-block events)"), phase: "after" },
      { ...exec(tests[7]!, "missed", "2026-12-07T08:10:45Z", "missed: the command completed and no alert or log entry was produced"), phase: "after" },
    ],
    verification: {
      status: "completed",
      detail: "5 of 7 failed controls pass after the fixes",
      score_before: 48.3,
      score_after: 76.7,
      fixes_applied: 6,
      fixes_failed: 0,
      controls: [
        { control_id: "CD-LSA-001", title: "LSA runs as a protected process", severity: "high", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-UAC-001", title: "User Account Control is on", severity: "high", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-LOG-001", title: "PowerShell script block logging is on", severity: "medium", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-UAC-002", title: "Elevation prompts use the secure desktop", severity: "medium", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-SMB-002", title: "The SMB server requires signing", severity: "medium", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-ACC-003", title: "Minimum password length is at least 14", severity: "medium", automated: false, before: "fail", after: "fail" },
        { control_id: "CD-VBS-001", title: "Credential Guard is running", severity: "medium", automated: false, before: "fail", after: "fail" },
      ],
      tests: [
        { test_guid: tests[0]!.guid, technique_id: "T1003.001", test_name: tests[0]!.name, before: "missed", after: "blocked", improved: true, regressed: false, fixes: ["CD-LSA-001"] },
        { test_guid: tests[1]!.guid, technique_id: "T1003.002", test_name: tests[1]!.name, before: "detected", after: "detected", improved: false, regressed: false, fixes: [] },
        { test_guid: tests[2]!.guid, technique_id: "T1548.002", test_name: tests[2]!.name, before: "missed", after: "detected", improved: true, regressed: false, fixes: ["CD-UAC-001", "CD-UAC-002"] },
        {
          test_guid: tests[5]!.guid,
          technique_id: "T1087.001",
          test_name: tests[5]!.name,
          before: "missed",
          after: "logged",
          improved: false,
          regressed: false,
          now_logged: true,
          logged_by: ["script_block"],
          fixes: ["CD-LOG-001"],
        },
        { test_guid: tests[7]!.guid, technique_id: "T1053.005", test_name: tests[7]!.name, before: "missed", after: "missed", improved: false, regressed: false, fixes: [] },
      ],
    },
    created_at: "2026-12-07T08:00:00Z",
    finished_at: "2026-12-07T08:12:00Z",
  },
  // A kill-chain campaign that ran end to end, with its fixes proven: the
  // attack-path view shows the facts passed and the chain breakers.
  {
    ...runBase,
    id: id("r", 6),
    twin_id: twins[0]!.id,
    scenario_id: "chain-foothold",
    test_guids: [tests[6]!.guid, tests[1]!.guid, tests[7]!.guid],
    status: "completed",
    detail: "all tests attempted; twin reverted",
    preflight: preflight(true),
    provider: "qemu",
    verify_fixes: true,
    executions: [
      { ...exec(tests[6]!, "logged", "2026-12-07T13:00:05Z", "logged: 4688 recorded it"), phase: "before" },
      { ...exec(tests[1]!, "missed", "2026-12-07T13:00:15Z", "missed: the hive copy completed, no alert"), phase: "before" },
      { ...exec(tests[7]!, "logged", "2026-12-07T13:00:25Z", "logged: the scheduled task was recorded"), phase: "before" },
      { ...exec(tests[6]!, "logged", "2026-12-07T13:10:05Z"), phase: "after" },
      { ...exec(tests[1]!, "blocked", "2026-12-07T13:10:15Z", "blocked: LAN Manager hashes are not stored"), phase: "after" },
      { ...exec(tests[7]!, "detected", "2026-12-07T13:10:25Z"), phase: "after" },
    ],
    verification: {
      status: "completed",
      detail: "2 of 3 failed controls pass after the fixes",
      score_before: 51.2,
      score_after: 78.4,
      fixes_applied: 3,
      fixes_failed: 0,
      controls: [
        { control_id: "CD-LSA-002", title: "LAN Manager password hashes are not stored", severity: "high", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-AUD-001", title: "Process creation is audited", severity: "medium", automated: true, before: "fail", after: "pass" },
        { control_id: "CD-LSA-004", title: "Anonymous enumeration of accounts is blocked", severity: "medium", automated: false, before: "fail", after: "fail" },
      ],
      tests: [
        { test_guid: tests[6]!.guid, technique_id: "T1082", test_name: tests[6]!.name, before: "logged", after: "logged", improved: false, regressed: false, fixes: [] },
        { test_guid: tests[1]!.guid, technique_id: "T1003.002", test_name: tests[1]!.name, before: "missed", after: "blocked", improved: true, regressed: false, fixes: ["CD-LSA-002"] },
        { test_guid: tests[7]!.guid, technique_id: "T1053.005", test_name: tests[7]!.name, before: "logged", after: "detected", improved: true, regressed: false, fixes: ["CD-AUD-001"] },
      ],
    },
    chain: {
      campaign_id: "chain-foothold",
      name: "Foothold to persistence",
      description: "Discovery -> credential access -> persistence.",
      broke_at_step: 0,
      completed: true,
      steps: [
        { index: 1, test_guid: tests[6]!.guid, test_name: tests[6]!.name, technique_id: "T1082", tactic: "Discovery", outcome: "logged", after_outcome: "logged", reached: true, consumed: [], produced: [{ name: "host_name", type: "hostname", value: "WIN-7KQ3" }], broke_here: false },
        { index: 2, test_guid: tests[1]!.guid, test_name: tests[1]!.name, technique_id: "T1003.002", tactic: "Credential Access", outcome: "missed", after_outcome: "blocked", reached: true, consumed: [], produced: [{ name: "hive_path", type: "path", value: "%temp%\\sam" }], broke_here: false },
        { index: 3, test_guid: tests[7]!.guid, test_name: tests[7]!.name, technique_id: "T1053.005", tactic: "Persistence", outcome: "logged", after_outcome: "detected", reached: true, consumed: [{ name: "hive_path", type: "path", value: "%temp%\\sam", input: "task_command" }], produced: [], broke_here: false },
      ],
    },
    created_at: "2026-12-07T13:00:00Z",
    finished_at: "2026-12-07T13:12:00Z",
  },
  // A kill-chain the twin broke in the middle: the attack-path marks where
  // and credits the control that stopped it.
  {
    ...runBase,
    id: id("r", 7),
    twin_id: twins[0]!.id,
    scenario_id: "chain-blindspot",
    test_guids: [tests[6]!.guid, tests[4]!.guid, tests[3]!.guid],
    status: "completed",
    detail: "all tests attempted; twin reverted",
    preflight: preflight(true),
    provider: "qemu",
    executions: [
      exec(tests[6]!, "logged", "2026-12-06T18:00:05Z", "logged: 4688 recorded it"),
      exec(tests[4]!, "blocked", "2026-12-06T18:00:15Z", "blocked: the firewall is on for every profile"),
      exec(tests[3]!, "skipped", "2026-12-06T18:00:25Z", "the chain stopped at an earlier step"),
    ],
    chain: {
      campaign_id: "chain-blindspot",
      name: "Carve a blind spot, then run",
      description: "Discovery -> defense evasion -> execution.",
      broke_at_step: 2,
      broke_reason: "a control on the twin blocked this step",
      completed: false,
      steps: [
        { index: 1, test_guid: tests[6]!.guid, test_name: tests[6]!.name, technique_id: "T1082", tactic: "Discovery", outcome: "logged", reached: true, consumed: [], produced: [{ name: "staging_dir", type: "path", value: "%temp%" }], broke_here: false },
        { index: 2, test_guid: tests[4]!.guid, test_name: tests[4]!.name, technique_id: "T1562.004", tactic: "Defense Evasion", outcome: "blocked", reached: true, consumed: [{ name: "staging_dir", type: "path", value: "%temp%", input: "excluded_folder" }], produced: [], broke_here: true, credited_controls: ["CD-FW-001"] },
        { index: 3, test_guid: tests[3]!.guid, test_name: tests[3]!.name, technique_id: "T1059.001", tactic: "Execution", outcome: "skipped", reached: false, consumed: [], produced: [], broke_here: false },
      ],
    },
    created_at: "2026-12-06T18:00:00Z",
    finished_at: "2026-12-06T18:01:00Z",
  },
];

const credAccessVerifyRun = runs.find((r) => r.verify_fixes && r.scenario_id === "credential-access")!;
remediation.verified = { ...remediation.verified!, run_id: credAccessVerifyRun.id, twin_id: credAccessVerifyRun.twin_id };

export const twinEvents = [
  { sequence: 1, state: "requested", message: "build requested" },
  { sequence: 2, state: "imaging", message: "base image ready" },
  { sequence: 3, state: "provisioning", message: "creating VM on the internal switch" },
];

// ---- Copilot (synthetic) -------------------------------------------------

export const copilotStatus: CopilotStatus = {
  enabled: true,
  provider: "local",
  model: "qwen3:4b-instruct-2507-q4_K_M",
  llm_reachable: true,
  narrator: "llm",
  intent_model_verified: true,
  daily_token_budget: 200000,
  tokens_used_today: 18420,
};

export const copilotThreads: CopilotThread[] = [
  { id: id("ct", 1), title: "What are my top gaps right now?", created_at: "2026-12-07T09:40:00Z", updated_at: "2026-12-07T09:42:00Z" },
  { id: id("ct", 2), title: "Run the credential access scenario", created_at: "2026-12-06T15:00:00Z", updated_at: "2026-12-06T15:01:00Z" },
];

const msg = (n: number, role: CopilotMessage["role"], content: string, extra: Partial<CopilotMessage> = {}): CopilotMessage => ({
  id: id("cm", n),
  thread_id: copilotThreads[0]!.id,
  role,
  content,
  intent: "",
  confidence: 0,
  evidence: [],
  tool_trace: [],
  model: "",
  prompt_tokens: 0,
  completion_tokens: 0,
  meta: { narrator: "" },
  created_at: "2026-12-07T09:41:00Z",
  ...extra,
});

export const copilotMessages: CopilotMessage[] = [
  msg(1, "user", "What are my top gaps right now?"),
  msg(2, "assistant", "Your highest-priority gap is LSA protection being off [E1]: the last credential-access run dumped LSASS without being blocked [E2]. Next is UAC [E3].", {
    intent: "top_gaps",
    confidence: 0.97,
    model: "qwen3:4b-instruct-2507-q4_K_M",
    meta: { narrator: "llm" },
    evidence: [
      { id: "E1", kind: "finding", ref_id: "CD-LSA-001", title: "LSA protection (RunAsPPL) is enabled", detail: "failed, priority 15", link: `/assessments/${assessments[0]!.id}` },
      { id: "E2", kind: "run", ref_id: id("r", 1), title: "credential-access run", detail: "T1003.001 missed", link: `/emulation/runs/${id("r", 1)}` },
      { id: "E3", kind: "finding", ref_id: "CD-UAC-001", title: "User Account Control is enabled", detail: "failed, priority 10" },
    ],
    tool_trace: [{ name: "get_gaps", args: { assessment: "latest" }, ok: true, evidence: ["E1", "E3"], duration_ms: 12 }, { name: "list_runs", args: { limit: "5" }, ok: true, evidence: ["E2"], duration_ms: 8 }],
  }),
  msg(3, "user", "Run the credential access scenario on the lab twin"),
  msg(4, "assistant", "I can propose that run; an approver has to start it.", { intent: "propose_run", confidence: 0.93, meta: { narrator: "template" } }),
];

export const copilotApprovals: CopilotApproval[] = [
  {
    id: id("ca", 1),
    thread_id: copilotThreads[0]!.id,
    message_id: id("cm", 4),
    requested_by: id("u", 1),
    status: "pending",
    proposal: {
      twin_id: id("t", 1),
      twin_state: "ready",
      scenario_id: "credential-access",
      scenario_name: "Credential access",
      rationale: "The twin is ready and isolated; every test is benign or intrusive, none destructive.",
      tests: [
        { guid: "a1b2c3d4-0000-4000-8000-000000000001", name: "Dump LSASS with a built-in tool", technique_id: "T1003.001", risk_tier: "intrusive", executor: "powershell", command: "" },
        { guid: "a1b2c3d4-0000-4000-8000-000000000002", name: "Enumerate saved credentials", technique_id: "T1555", risk_tier: "benign", executor: "command_prompt", command: "" },
      ],
    },
    decided_by: null,
    decided_at: null,
    run_id: null,
    note: "",
    created_at: "2026-12-07T09:42:00Z",
    authorisation_statement: catalog.authorisation_statement,
  },
];

// --- Threat groups, tests to run next, D3FEND and exports (synthetic) ---
// More catalog tests, none of them run yet, so the console's "Tests to run
// next" has a variant of a blocked technique, an untested gap technique and
// follow-on tactics to suggest, and threat groups show partial coverage.
catalog.tests.push(
  test(9, "T1003.001", "OS Credential Dumping: LSASS Memory", "Dump LSASS with comsvcs MiniDump", "intrusive", true),
  test(10, "T1110.001", "Brute Force: Password Guessing", "Guess a local account password", "intrusive"),
  test(11, "T1547.001", "Boot or Logon Autostart Execution: Registry Run Keys / Startup Folder", "Add a Run key", "benign"),
  test(12, "T1021.001", "Remote Services: Remote Desktop Protocol", "Change the RDP port", "intrusive", true),
  test(13, "T1113", "Screen Capture", "Capture the screen", "benign"),
);
// ---- Detection rules replayed on runs' evidence (docs/adr/0025) -------------
// Produced by the API's real evaluator (internal/domain/detection) from
// synthetic events for runs r1 and r5; the rule texts are SigmaHQ's, under
// the Detection Rule License, with each author and link kept.
type DemoDetections = RunDetections;
type DemoReplay = Omit<ExecutionDetections, "index" | "test_guid" | "technique_id" | "test_name" | "outcome" | "phase">;

export const detectionRuleSet: DemoDetections["rule_set"] = {
  "source": "SigmaHQ",
  "repository": "https://github.com/SigmaHQ/sigma",
  "release": "r2026-07-01",
  "commit": "552f3fee420ef232a8e5790c4fae591847e32347",
  "license": "DRL-1.1",
  "license_url": "https://github.com/SigmaHQ/Detection-Rule-License",
  "loaded": 1191,
  "by_source": {
    "process_creation": 1038,
    "ps_script": 139,
    "windefend": 14
  },
  "skipped": 4,
  "skipped_reasons": {
    "modifier \"base64offset\"": 4
  },
  "need_sysmon": 77
};

const replayed: Record<string, { executions: DemoReplay[]; summaries: DemoDetections["summaries"] }> = {
  [id("r", 1)]: {
    "executions": [
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": true,
        "process_events": 2,
        "script_block_events": 0,
        "defender_events": 1,
        "command_lines": true,
        "truncated": false,
        "matches": [
          {
            "id": "fd877b94-9bb5-4191-bb25-d79cbd93c167",
            "title": "Dumping of Sensitive Hives Via Reg.EXE",
            "level": "high",
            "status": "test",
            "author": "Teymur Kheirkhabarov, Endgame, JHasenbusch, Daniil Yugoslavskiy, oscd.community, frack113",
            "description": "Detects the usage of \"reg.exe\" in order to dump sensitive registry hives. This includes SAM, SYSTEM and SECURITY hives.",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/process_creation/proc_creation_win_reg_dumping_sensitive_hives.yml",
            "log_source": "process_creation",
            "techniques": [
              "T1003.002",
              "T1003.004",
              "T1003.005"
            ],
            "rule": "title: Dumping of Sensitive Hives Via Reg.EXE\nid: fd877b94-9bb5-4191-bb25-d79cbd93c167\nrelated:\n    - id: 038cd51c-3ad8-41c5-ba8f-5d1c92f3cc1e\n      type: obsolete\n    - id: 4d6c9da1-318b-4edf-bcea-b6c93fa98fd0\n      type: obsolete\nstatus: test\ndescription: Detects the usage of \"reg.exe\" in order to dump sensitive registry hives. This includes SAM, SYSTEM and SECURITY hives.\nreferences:\n    - https://www.slideshare.net/heirhabarov/hunting-for-credentials-dumping-in-windows-environment\n    - https://eqllib.readthedocs.io/en/latest/analytics/aed95fc6-5e3f-49dc-8b35-06508613f979.html\n    - https://github.com/redcanaryco/atomic-red-team/blob/f339e7da7d05f6057fdfcdd3742bfcf365fee2a9/atomics/T1003/T1003.md\n    - https://www.wietzebeukema.nl/blog/windows-command-line-obfuscation\n    - https://github.com/redcanaryco/atomic-red-team/blob/f339e7da7d05f6057fdfcdd3742bfcf365fee2a9/atomics/T1003.002/T1003.002.md#atomic-test-1---registry-dump-of-sam-creds-and-secrets\nauthor: Teymur Kheirkhabarov, Endgame, JHasenbusch, Daniil Yugoslavskiy, oscd.community, frack113\ndate: 2019-10-22\nmodified: 2023-12-13\ntags:\n    - attack.credential-access\n    - attack.t1003.002\n    - attack.t1003.004\n    - attack.t1003.005\n    - car.2013-07-001\nlogsource:\n    category: process_creation\n    product: windows\ndetection:\n    selection_img:\n        - Image|endswith: '\\reg.exe'\n        - OriginalFileName: 'reg.exe'\n    selection_cli_flag:\n        CommandLine|contains:\n            - ' save '\n            - ' export '\n            - ' ˢave '\n            - ' eˣport '\n    selection_cli_hklm:\n        CommandLine|contains:\n            - 'hklm'\n            - 'hk˪m'\n            - 'hkey_local_machine'\n            - 'hkey_˪ocal_machine'\n            - 'hkey_loca˪_machine'\n            - 'hkey_˪oca˪_machine'\n    selection_cli_hive:\n        CommandLine|contains:\n            - '\\system'\n            - '\\sam'\n            - '\\security'\n            - '\\ˢystem'\n            - '\\syˢtem'\n            - '\\ˢyˢtem'\n            - '\\ˢam'\n            - '\\ˢecurity'\n    condition: all of selection_*\nfalsepositives:\n    - Dumping hives for legitimate purpouse i.e. backup or forensic investigation\nlevel: high\n",
            "events": 1,
            "example": "Process created: C:\\Windows\\System32\\reg.exe (started by C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe); command line: \"C:\\Windows\\system32\\reg.exe\" save HKLM\\SAM C:\\Windows\\Temp\\sam.save"
          },
          {
            "id": "57b649ef-ff42-4fb0-8bf6-62da243a1708",
            "title": "Windows Defender Threat Detected",
            "level": "high",
            "status": "stable",
            "author": "Ján Trenčanský",
            "description": "Detects actions taken by Windows Defender malware detection engines",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/builtin/windefend/win_defender_threat.yml",
            "log_source": "windefend",
            "techniques": [
              "T1059"
            ],
            "rule": "title: Windows Defender Threat Detected\nid: 57b649ef-ff42-4fb0-8bf6-62da243a1708\nstatus: stable\ndescription: Detects actions taken by Windows Defender malware detection engines\nreferences:\n    - https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-microsoft-defender-antivirus\nauthor: Ján Trenčanský\ndate: 2020-07-28\ntags:\n    - attack.execution\n    - attack.t1059\nlogsource:\n    product: windows\n    service: windefend\ndetection:\n    selection:\n        EventID:\n            - 1006 # The antimalware engine found malware or other potentially unwanted software.\n            - 1015 # The antimalware platform detected suspicious behavior.\n            - 1116 # The antimalware platform detected malware or other potentially unwanted software.\n            - 1117 # he antimalware platform performed an action to protect your system from malware or other potentially unwanted software.\n    condition: selection\nfalsepositives:\n    - Unlikely\nlevel: high\n",
            "events": 1,
            "example": "Microsoft Defender Antivirus has detected malware or other potentially unwanted software."
          }
        ],
        "gaps": [
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ],
        "alert": {
          "source": "defender_av",
          "label": "Microsoft Defender Antivirus",
          "event_id": 1116,
          "at": "2026-12-06T17:00:17Z",
          "seconds": 2
        }
      },
      {
        "ran": true,
        "process_events": 2,
        "script_block_events": 1,
        "defender_events": 0,
        "command_lines": true,
        "truncated": false,
        "matches": [
          {
            "id": "ca2092a1-c273-4878-9b4b-0d60115bf5ea",
            "title": "Suspicious Encoded PowerShell Command Line",
            "level": "high",
            "status": "test",
            "author": "Florian Roth (Nextron Systems), Markus Neis, Jonhnathan Ribeiro, Daniil Yugoslavskiy, Anton Kutepov, oscd.community",
            "description": "Detects suspicious powershell process starts with base64 encoded commands (e.g. Emotet)",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/process_creation/proc_creation_win_powershell_base64_encoded_cmd.yml",
            "log_source": "process_creation",
            "techniques": [
              "T1059.001"
            ],
            "rule": "title: Suspicious Encoded PowerShell Command Line\nid: ca2092a1-c273-4878-9b4b-0d60115bf5ea\nstatus: test\ndescription: Detects suspicious powershell process starts with base64 encoded commands (e.g. Emotet)\nreferences:\n    - https://app.any.run/tasks/6217d77d-3189-4db2-a957-8ab239f3e01e\nauthor: Florian Roth (Nextron Systems), Markus Neis, Jonhnathan Ribeiro, Daniil Yugoslavskiy, Anton Kutepov, oscd.community\ndate: 2018-09-03\nmodified: 2023-04-06\ntags:\n    - attack.execution\n    - attack.t1059.001\nlogsource:\n    category: process_creation\n    product: windows\ndetection:\n    selection_img:\n        - Image|endswith:\n              - '\\powershell.exe'\n              - '\\pwsh.exe'\n        - OriginalFileName:\n              - 'PowerShell.EXE'\n              - 'pwsh.dll'\n    selection_cli_enc:\n        CommandLine|contains: ' -e' # covers -en and -enc\n    selection_cli_content:\n        CommandLine|contains:\n            - ' JAB'\n            - ' SUVYI'\n            - ' SQBFAFgA'\n            - ' aQBlAHgA'\n            - ' aWV4I'\n            - ' IAA'\n            - ' IAB'\n            - ' UwB'\n            - ' cwB'\n    selection_standalone:\n        CommandLine|contains:\n            - '.exe -ENCOD '\n            - ' BA^J e-' # Reversed\n    filter_optional_remote_signed:\n        CommandLine|contains: ' -ExecutionPolicy remotesigned '\n    condition: selection_img and (all of selection_cli_* or selection_standalone) and not 1 of filter_optional_*\nlevel: high\n",
            "events": 1,
            "example": "Process created: C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe (started by C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe); command line: powershell.exe -NoProfile -EncodedCommand JABzAD0AJwBoAGUAbABsAG8AJwA7ACAAVwByAGkAdABlAC0ATwB1AHQAcAB1AHQAIAAkAHMA"
          },
          {
            "id": "b9d9cc83-380b-4ba3-8d8f-60c0e7e2930c",
            "title": "Suspicious PowerShell Encoded Command Patterns",
            "level": "high",
            "status": "test",
            "author": "Florian Roth (Nextron Systems)",
            "description": "Detects PowerShell command line patterns in combincation with encoded commands that often appear in malware infection chains",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/process_creation/proc_creation_win_powershell_base64_encoded_cmd_patterns.yml",
            "log_source": "process_creation",
            "techniques": [
              "T1059.001"
            ],
            "rule": "title: Suspicious PowerShell Encoded Command Patterns\nid: b9d9cc83-380b-4ba3-8d8f-60c0e7e2930c\nstatus: test\ndescription: Detects PowerShell command line patterns in combincation with encoded commands that often appear in malware infection chains\nreferences:\n    - https://app.any.run/tasks/b9040c63-c140-479b-ad59-f1bb56ce7a97/\nauthor: Florian Roth (Nextron Systems)\ndate: 2022-05-24\nmodified: 2023-01-05\ntags:\n    - attack.execution\n    - attack.t1059.001\nlogsource:\n    category: process_creation\n    product: windows\ndetection:\n    selection_img:\n        - Image|endswith:\n              - '\\powershell.exe'\n              - '\\pwsh.exe'\n        - OriginalFileName:\n              - 'PowerShell.Exe'\n              - 'pwsh.dll'\n    selection_flags:\n        CommandLine|contains:\n            - ' -e '\n            - ' -en '\n            - ' -enc '\n            - ' -enco'\n    selection_encoded:\n        CommandLine|contains:\n            - ' JAB'\n            - ' SUVYI'\n            - ' SQBFAFgA'\n            - ' aWV4I'\n            - ' IAB'\n            - ' PAA'\n            - ' aQBlAHgA'\n    filter_gcworker:\n        ParentImage|contains:\n            - 'C:\\Packages\\Plugins\\Microsoft.GuestConfiguration.ConfigurationforWindows\\'\n            - '\\gc_worker.exe'\n    condition: all of selection_* and not 1 of filter_*\nfalsepositives:\n    - Other tools that work with encoded scripts in the command line instead of script files\nlevel: high\n",
            "events": 1,
            "example": "Process created: C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe (started by C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe); command line: powershell.exe -NoProfile -EncodedCommand JABzAD0AJwBoAGUAbABsAG8AJwA7ACAAVwByAGkAdABlAC0ATwB1AHQAcAB1AHQAIAAkAHMA"
          },
          {
            "id": "fb843269-508c-4b76-8b8d-88679db22ce7",
            "title": "Suspicious Execution of Powershell with Base64",
            "level": "medium",
            "status": "test",
            "author": "frack113",
            "description": "Commandline to launch powershell with a base64 payload",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/process_creation/proc_creation_win_powershell_encode.yml",
            "log_source": "process_creation",
            "techniques": [
              "T1059.001"
            ],
            "rule": "title: Suspicious Execution of Powershell with Base64\nid: fb843269-508c-4b76-8b8d-88679db22ce7\nstatus: test\ndescription: Commandline to launch powershell with a base64 payload\nreferences:\n    - https://github.com/redcanaryco/atomic-red-team/blob/f339e7da7d05f6057fdfcdd3742bfcf365fee2a9/atomics/T1059.001/T1059.001.md#atomic-test-20---powershell-invoke-known-malicious-cmdlets\n    - https://unit42.paloaltonetworks.com/unit42-pulling-back-the-curtains-on-encodedcommand-powershell-attacks/\n    - https://mikefrobbins.com/2017/06/15/simple-obfuscation-with-powershell-using-base64-encoding/\nauthor: frack113\ndate: 2022-01-02\nmodified: 2023-01-05\ntags:\n    - attack.execution\n    - attack.t1059.001\nlogsource:\n    category: process_creation\n    product: windows\ndetection:\n    selection:\n        Image|endswith:\n            - \\powershell.exe\n            - \\pwsh.exe\n        CommandLine|contains:\n            - ' -e '\n            - ' -en '\n            - ' -enc '\n            - ' -enco'\n            - ' -ec '\n    filter_encoding:\n        CommandLine|contains: ' -Encoding '\n    filter_azure:\n        ParentImage|contains:\n            - 'C:\\Packages\\Plugins\\Microsoft.GuestConfiguration.ConfigurationforWindows\\'\n            - '\\gc_worker.exe'\n    condition: selection and not 1 of filter_*\nfalsepositives:\n    - Unknown\nlevel: medium\n",
            "events": 1,
            "example": "Process created: C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe (started by C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\powershell.exe); command line: powershell.exe -NoProfile -EncodedCommand JABzAD0AJwBoAGUAbABsAG8AJwA7ACAAVwByAGkAdABlAC0ATwB1AHQAcAB1AHQAIAAkAHMA"
          }
        ],
        "gaps": []
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": false,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": []
      }
    ],
    "summaries": [
      {
        "phase": "before",
        "ran": 4,
        "with_matches": 2,
        "unalerted": 3,
        "unalerted_with_matches": 1,
        "distinct_rules": 5,
        "alerted": 1,
        "timed": 1,
        "median_seconds": 2,
        "caught_by": [
          {
            "source": "defender_av",
            "label": "Microsoft Defender Antivirus",
            "tests": 1
          }
        ]
      }
    ]
  },
  [id("r", 5)]: {
    "executions": [
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 1,
        "command_lines": false,
        "truncated": false,
        "matches": [
          {
            "id": "57b649ef-ff42-4fb0-8bf6-62da243a1708",
            "title": "Windows Defender Threat Detected",
            "level": "high",
            "status": "stable",
            "author": "Ján Trenčanský",
            "description": "Detects actions taken by Windows Defender malware detection engines",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/builtin/windefend/win_defender_threat.yml",
            "log_source": "windefend",
            "techniques": [
              "T1059"
            ],
            "rule": "title: Windows Defender Threat Detected\nid: 57b649ef-ff42-4fb0-8bf6-62da243a1708\nstatus: stable\ndescription: Detects actions taken by Windows Defender malware detection engines\nreferences:\n    - https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-microsoft-defender-antivirus\nauthor: Ján Trenčanský\ndate: 2020-07-28\ntags:\n    - attack.execution\n    - attack.t1059\nlogsource:\n    product: windows\n    service: windefend\ndetection:\n    selection:\n        EventID:\n            - 1006 # The antimalware engine found malware or other potentially unwanted software.\n            - 1015 # The antimalware platform detected suspicious behavior.\n            - 1116 # The antimalware platform detected malware or other potentially unwanted software.\n            - 1117 # he antimalware platform performed an action to protect your system from malware or other potentially unwanted software.\n    condition: selection\nfalsepositives:\n    - Unlikely\nlevel: high\n",
            "events": 1,
            "example": "Microsoft Defender Antivirus has detected malware or other potentially unwanted software."
          }
        ],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ],
        "alert": {
          "source": "defender_av",
          "label": "Microsoft Defender Antivirus",
          "event_id": 1116,
          "at": "2026-12-07T08:00:18Z",
          "seconds": 3
        }
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ],
        "alert": {
          "source": "windows",
          "label": "Windows (access denied)",
          "note": "Windows refused the operation. That stops the attack but raises no alert, so there is no time to alert."
        }
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 1,
        "command_lines": false,
        "truncated": false,
        "matches": [
          {
            "id": "57b649ef-ff42-4fb0-8bf6-62da243a1708",
            "title": "Windows Defender Threat Detected",
            "level": "high",
            "status": "stable",
            "author": "Ján Trenčanský",
            "description": "Detects actions taken by Windows Defender malware detection engines",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/builtin/windefend/win_defender_threat.yml",
            "log_source": "windefend",
            "techniques": [
              "T1059"
            ],
            "rule": "title: Windows Defender Threat Detected\nid: 57b649ef-ff42-4fb0-8bf6-62da243a1708\nstatus: stable\ndescription: Detects actions taken by Windows Defender malware detection engines\nreferences:\n    - https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-microsoft-defender-antivirus\nauthor: Ján Trenčanský\ndate: 2020-07-28\ntags:\n    - attack.execution\n    - attack.t1059\nlogsource:\n    product: windows\n    service: windefend\ndetection:\n    selection:\n        EventID:\n            - 1006 # The antimalware engine found malware or other potentially unwanted software.\n            - 1015 # The antimalware platform detected suspicious behavior.\n            - 1116 # The antimalware platform detected malware or other potentially unwanted software.\n            - 1117 # he antimalware platform performed an action to protect your system from malware or other potentially unwanted software.\n    condition: selection\nfalsepositives:\n    - Unlikely\nlevel: high\n",
            "events": 1,
            "example": "Microsoft Defender Antivirus has detected malware or other potentially unwanted software."
          }
        ],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ],
        "alert": {
          "source": "defender_av",
          "label": "Microsoft Defender Antivirus",
          "event_id": 1116,
          "at": "2026-12-07T08:10:17Z",
          "seconds": 2
        }
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 1,
        "command_lines": false,
        "truncated": false,
        "matches": [
          {
            "id": "57b649ef-ff42-4fb0-8bf6-62da243a1708",
            "title": "Windows Defender Threat Detected",
            "level": "high",
            "status": "stable",
            "author": "Ján Trenčanský",
            "description": "Detects actions taken by Windows Defender malware detection engines",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/builtin/windefend/win_defender_threat.yml",
            "log_source": "windefend",
            "techniques": [
              "T1059"
            ],
            "rule": "title: Windows Defender Threat Detected\nid: 57b649ef-ff42-4fb0-8bf6-62da243a1708\nstatus: stable\ndescription: Detects actions taken by Windows Defender malware detection engines\nreferences:\n    - https://learn.microsoft.com/en-us/defender-endpoint/troubleshoot-microsoft-defender-antivirus\nauthor: Ján Trenčanský\ndate: 2020-07-28\ntags:\n    - attack.execution\n    - attack.t1059\nlogsource:\n    product: windows\n    service: windefend\ndetection:\n    selection:\n        EventID:\n            - 1006 # The antimalware engine found malware or other potentially unwanted software.\n            - 1015 # The antimalware platform detected suspicious behavior.\n            - 1116 # The antimalware platform detected malware or other potentially unwanted software.\n            - 1117 # he antimalware platform performed an action to protect your system from malware or other potentially unwanted software.\n    condition: selection\nfalsepositives:\n    - Unlikely\nlevel: high\n",
            "events": 1,
            "example": "Microsoft Defender Antivirus has detected malware or other potentially unwanted software."
          }
        ],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ],
        "alert": {
          "source": "defender_behavior",
          "label": "Defender behaviour monitoring",
          "event_id": 1015,
          "at": "2026-12-07T08:10:29Z",
          "seconds": 4
        }
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 3,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [
          {
            "id": "4fdc44df-bfe9-4fcc-b041-68f5a2d3031c",
            "title": "Powershell LocalAccount Manipulation",
            "level": "medium",
            "status": "test",
            "author": "frack113",
            "description": "Adversaries may manipulate accounts to maintain access to victim systems.\nAccount manipulation may consist of any action that preserves adversary access to a compromised account, such as modifying credentials or permission groups",
            "link": "https://github.com/SigmaHQ/sigma/blob/552f3fee420ef232a8e5790c4fae591847e32347/rules/windows/powershell/powershell_script/posh_ps_localuser.yml",
            "log_source": "ps_script",
            "techniques": [
              "T1098"
            ],
            "rule": "title: Powershell LocalAccount Manipulation\nid: 4fdc44df-bfe9-4fcc-b041-68f5a2d3031c\nstatus: test\ndescription: |\n    Adversaries may manipulate accounts to maintain access to victim systems.\n    Account manipulation may consist of any action that preserves adversary access to a compromised account, such as modifying credentials or permission groups\nreferences:\n    - https://github.com/redcanaryco/atomic-red-team/blob/f339e7da7d05f6057fdfcdd3742bfcf365fee2a9/atomics/T1098/T1098.md#atomic-test-1---admin-account-manipulate\n    - https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.localaccounts/?view=powershell-5.1\nauthor: frack113\ndate: 2021-12-28\ntags:\n    - attack.privilege-escalation\n    - attack.persistence\n    - attack.t1098\nlogsource:\n    product: windows\n    category: ps_script\n    definition: 'Requirements: Script Block Logging must be enabled'\ndetection:\n    selection:\n        ScriptBlockText|contains:\n            - 'Disable-LocalUser'\n            - 'Enable-LocalUser'\n            - 'Get-LocalUser'\n            - 'Set-LocalUser'\n            - 'New-LocalUser'\n            - 'Rename-LocalUser'\n            - 'Remove-LocalUser'\n    condition: selection\nfalsepositives:\n    - Legitimate administrative script\nlevel: medium\n",
            "events": 1,
            "example": "Creating Scriptblock text (1 of 1):\r\nGet-LocalUser | Select-Object Name, Enabled, LastLogon"
          }
        ],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          }
        ]
      },
      {
        "ran": true,
        "process_events": 0,
        "script_block_events": 0,
        "defender_events": 0,
        "command_lines": false,
        "truncated": false,
        "matches": [],
        "gaps": [
          {
            "log_source": "process_creation",
            "control": "CD-AUD-001",
            "detail": "Windows recorded no process-creation events (Security 4688) for this test, so the process-creation rules had nothing to check. Turn on process-creation auditing.",
            "rules": 1038
          },
          {
            "log_source": "ps_script",
            "control": "CD-LOG-001",
            "detail": "No PowerShell script blocks (event 4104) were recorded, so the script-block rules had nothing to check. Without script block logging Windows records only some blocks it thinks are suspicious.",
            "rules": 139
          }
        ]
      }
    ],
    "summaries": [
      {
        "phase": "before",
        "ran": 5,
        "with_matches": 1,
        "unalerted": 4,
        "unalerted_with_matches": 0,
        "distinct_rules": 1,
        "alerted": 1,
        "timed": 1,
        "median_seconds": 3,
        "caught_by": [
          {
            "source": "defender_av",
            "label": "Microsoft Defender Antivirus",
            "tests": 1
          }
        ]
      },
      {
        "phase": "after",
        "ran": 5,
        "with_matches": 3,
        "unalerted": 2,
        "unalerted_with_matches": 1,
        "distinct_rules": 2,
        "alerted": 3,
        "timed": 2,
        "median_seconds": 3,
        "caught_by": [
          {
            "source": "defender_av",
            "label": "Microsoft Defender Antivirus",
            "tests": 1
          },
          {
            "source": "defender_behavior",
            "label": "Defender behaviour monitoring",
            "tests": 1
          },
          {
            "source": "windows",
            "label": "Windows (access denied)",
            "tests": 1
          }
        ]
      }
    ]
  },
};

/** The detections report for a demo run: the replayed fixture, or, for a run with no recorded events, an honest empty one. */
export function demoDetections(run: EmulationRun): DemoDetections {
  const fx = replayed[run.id];
  const executions = run.executions.map((e, index) => {
    const r = fx?.executions[index];
    return {
      index,
      test_guid: e.test_guid,
      technique_id: e.technique_id,
      test_name: e.test_name,
      outcome: e.outcome,
      phase: e.phase ?? ("before" as const),
      ...(r ?? { ran: false, process_events: 0, script_block_events: 0, defender_events: 0, command_lines: false, truncated: false, matches: [], gaps: [] }),
    };
  });
  const empty = (phase: "before" | "after") => ({ phase, ran: 0, with_matches: 0, unalerted: 0, unalerted_with_matches: 0, distinct_rules: 0, alerted: 0, timed: 0, caught_by: [] });
  return { run_id: run.id, rule_set: detectionRuleSet, executions, summaries: fx?.summaries ?? [empty("before")] };
}
// ---- Continuous validation (docs/adr/0026) ---------------------------------
// lab-ws-01's weekly scan schedule, the fixes its twin proved in the verify
// run, and a standing authorisation that covers only the UAC fixes: the
// latest scheduled scan undid two fixes it does not cover, so they are only
// flagged and an approver is offered "Re-test now".
import type { ProvenFixes, ScanScheduleView, StandingAuthorisations } from "../lib/api";

const verifyRun = runs.find((r) => r.verify_fixes)!;
const provingTest = (t: (typeof tests)[number], after: "blocked" | "detected" | "logged") => ({ guid: t.guid, name: t.name, technique_id: t.technique_id, after });
const provenAt = verifyRun.finished_at!;
const proven = (control_id: string, title: string, proof: "attack" | "twin", provingTests: ReturnType<typeof provingTest>[]) => ({
  control_id,
  title,
  proof,
  tests: provingTests,
  first_proved_at: provenAt,
  last_validated_at: provenAt,
  last_validated_run: verifyRun.id,
  last_check: null,
});

export const provenFixes: ProvenFixes = {
  fixes: [
    proven("CD-LSA-001", "LSA runs as a protected process", "attack", [provingTest(tests[0]!, "blocked")]),
    proven("CD-UAC-001", "User Account Control is on", "attack", [provingTest(tests[2]!, "detected")]),
    proven("CD-UAC-002", "Elevation prompts use the secure desktop", "attack", [provingTest(tests[2]!, "detected")]),
    proven("CD-LOG-001", "PowerShell script block logging is on", "attack", [provingTest(tests[5]!, "logged")]),
    proven("CD-SMB-002", "The SMB server requires signing", "twin", []),
  ],
  twins: twins.filter((t) => t.snapshot_id === snapshots[0]!.id || t.snapshot_id === snapshots[1]!.id).map((t) => ({ id: t.id, name: t.name, state: t.state, snapshot_id: t.snapshot_id })),
};

export const scanSchedule: ScanScheduleView = {
  schedulable: true,
  reason: "",
  schedule: {
    id: id("ss", 1),
    cadence: "weekly",
    weekday: 1,
    time: "09:00",
    timezone: "Europe/London",
    enabled: true,
    next_run_at: "2026-12-14T09:00:00Z",
    last_run_at: "2026-12-07T09:00:00Z",
    last_result: "queued",
    updated_at: "2026-11-20T09:00:00Z",
  },
  recent: [
    {
      scan_id: id("sq", 2),
      created_at: "2026-12-07T09:00:00Z",
      checked_at: "2026-12-07T09:31:00Z",
      outcome: "undone_alert",
      detail: "2 fixes the twin proved were undone: CD-LSA-001, CD-LOG-001. No standing authorisation covers them: an approver can re-test now.",
      undone_controls: ["CD-LSA-001", "CD-LOG-001"],
      run_id: null,
    },
    {
      scan_id: id("sq", 1),
      created_at: "2026-11-30T09:00:00Z",
      checked_at: "2026-11-30T09:04:00Z",
      outcome: "no_change",
      detail: "No setting got worse since the previous scan.",
      undone_controls: [],
      run_id: null,
    },
  ],
};

/** A machine whose scans were all uploaded: nothing can scan it on a schedule. */
export const uploadOnlySchedule: ScanScheduleView = {
  schedulable: false,
  reason: "Every scan of this machine was uploaded. Scheduled scans use Scan this PC, so they only work for a machine scanned that way.",
  schedule: null,
  recent: [],
};

const STANDING_STATEMENT =
  "I am an approver for this workspace. I authorise CyberDitto to re-run, without asking me again, only the listed catalog tests that proved these fixes, only on the named twin in its isolated lab, through the normal preflight, at most the stated number of times per period, until this authorisation expires or is revoked.";

export const standingAuthorisations: StandingAuthorisations = {
  statement: STANDING_STATEMENT,
  limits: { max_days: 90, max_runs_per_period: 10 },
  authorisations: [
    {
      id: id("sa", 1),
      asset_id: assets[0]!.id,
      twin_id: twins[0]!.id,
      control_ids: ["CD-UAC-001", "CD-UAC-002"],
      test_guids: [tests[2]!.guid],
      max_runs: 2,
      period: "week",
      validate_every: "week",
      next_validation_at: "2026-12-14T08:15:00Z",
      statement: STANDING_STATEMENT,
      note: "Keep the UAC fixes honest while the Windows update ring changes.",
      created_by: me.user_id,
      created_at: "2026-12-07T08:15:00Z",
      expires_at: "2027-01-06T08:15:00Z",
      revoked_at: null,
      revoked_by: null,
      active: true,
      runs: [
        {
          id: id("sr", 1),
          reason: "keep_validating",
          control_ids: ["CD-UAC-001", "CD-UAC-002"],
          run_id: null,
          detail: "Not started: the twin was busy with another run. It is tried again at the next interval.",
          created_at: "2026-12-07T08:15:30Z",
        },
      ],
    },
  ],
};
// ---- Test a baseline (docs/adr/0028-baseline-validation.md) ----------------
// Synthetic baselines and two finished baseline tests: one no-go (the
// baseline turned LSA protection back off, undoing a proven fix) and one go.

export const baselineTemplates: BaselineTemplates = {
  fixes: [
    { control_id: "CD-LSA-001", title: "LSA runs as a protected process", category: "credential protection", severity: "high", summary: "Turn on LSA protection (RunAsPPL) so other processes can't read LSASS memory.", settings: 1, reboot_required: true },
    { control_id: "CD-UAC-001", title: "User Account Control is on", severity: "high", category: "privilege", summary: "Turn on UAC (EnableLUA).", settings: 1, reboot_required: true },
    { control_id: "CD-LOG-001", title: "PowerShell script block logging is on", severity: "medium", category: "logging", summary: "Record the PowerShell code that runs (event 4104).", settings: 1, reboot_required: false },
    { control_id: "CD-AUD-001", title: "Process creation is audited", severity: "medium", category: "logging", summary: "Audit Process Creation (success), so new processes appear as event 4688.", settings: 1, reboot_required: false },
    { control_id: "CD-SMB-002", title: "The SMB server requires signing", severity: "medium", category: "network", summary: "Require SMB signing on the server side.", settings: 1, reboot_required: false, risk: "Very old SMB clients that can't sign will fail to connect." },
  ],
  presets: [
    { id: "high", name: "High-severity fixes", description: "Every automated fix for a high-severity check.", control_ids: ["CD-LSA-001", "CD-UAC-001"] },
    { id: "logging", name: "Logging fixes", description: "Fixes that make attacks leave evidence.", control_ids: ["CD-LOG-001", "CD-AUD-001"] },
    { id: "all", name: "All automated fixes", description: "Every reviewed automated fix.", control_ids: ["CD-LSA-001", "CD-UAC-001", "CD-LOG-001", "CD-AUD-001", "CD-SMB-002"] },
  ],
  limits: { max_upload_bytes: 262144, max_settings: 500 },
};

const reg = (path: string, name: string, value: string) => ({ op: "registry_set", path, name, type: "DWORD", value });
const LSA = "HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa";
const SBL = "HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\PowerShell\\ScriptBlockLogging";

export const baselines: Baseline[] = [
  {
    id: id("bl", 2),
    name: "Workstation baseline v4",
    source: "upload",
    format: "cyberditto",
    filename: "workstation-v4.yaml",
    sha256: "4be1d0c2a9f37e65b8d4c1a0f9e2d3c4b5a69788f1e2d3c4b5a6978801f2e3d4",
    status: "approved",
    description: "Proposed for every workstation in Q1.",
    items: [
      { setting: reg(LSA, "RunAsPPL", "0"), label: `Set ${LSA}\\RunAsPPL to 0 (DWORD)`, origin: "settings[1]", controls: ["CD-LSA-001"] },
      { setting: reg(SBL, "EnableScriptBlockLogging", "1"), label: `Set ${SBL}\\EnableScriptBlockLogging to 1 (DWORD)`, origin: "settings[2]", controls: ["CD-LOG-001"] },
      { setting: { op: "audit_policy", name: "{0cce922b-69ae-11d9-bed3-505054503030}", value: "success" }, label: "Audit Process Creation: success", origin: "settings[3]", controls: ["CD-AUD-001"] },
      { setting: { op: "defender_set", name: "PUAProtection", value: "1" }, label: "Set Defender PUAProtection to 1", origin: "settings[4]", controls: [] },
    ],
    not_applied: [{ origin: "settings[5]", description: "applocker: Default rules", reason: "AppLocker policies are not accepted in an uploaded baseline." }],
    notes: [{ level: "warning", origin: "settings[1]", message: "Goes against CyberDitto's reviewed fix for CD-LSA-001 (LSA runs as a protected process), which sets RunAsPPL to 1." }],
    created_by: me.user_id,
    created_at: "2026-12-07T09:10:00Z",
    approved_by: me.user_id,
    approved_at: "2026-12-07T09:12:00Z",
  },
  {
    id: id("bl", 1),
    name: "High-severity fixes",
    source: "templates",
    format: "templates",
    filename: "",
    sha256: "0c7d5e3f1a2b4c6d8e0f1a3b5c7d9e1f2a4b6c8d0e2f4a6b8c0d2e4f6a8b0c2d",
    status: "ready",
    description: "CyberDitto's reviewed fixes for 2 checks.",
    items: [
      { setting: reg(LSA, "RunAsPPL", "1"), label: `Set ${LSA}\\RunAsPPL to 1 (DWORD)`, origin: "CD-LSA-001", controls: ["CD-LSA-001"] },
      { setting: reg("HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Policies\\System", "EnableLUA", "1"), label: "Set HKLM\\SOFTWARE\\Microsoft\\Windows\\CurrentVersion\\Policies\\System\\EnableLUA to 1 (DWORD)", origin: "CD-UAC-001", controls: ["CD-UAC-001"] },
    ],
    not_applied: [],
    notes: [],
    created_by: me.user_id,
    created_at: "2026-12-07T08:30:00Z",
    approved_by: null,
    approved_at: null,
  },
  {
    id: id("bl", 3),
    name: "Domain GPO export",
    source: "upload",
    format: "registry_pol",
    filename: "Registry.pol",
    sha256: "e3a1c5b7d9f0e2a4c6b8d0f1e3a5c7b9d1f2e4a6c8b0d2f3e5a7c9b1d3f4e6a8",
    status: "pending_approval",
    description: "",
    items: [
      { setting: reg(SBL, "EnableScriptBlockLogging", "1"), label: `Set ${SBL}\\EnableScriptBlockLogging to 1 (DWORD)`, origin: "entry 1", controls: ["CD-LOG-001"] },
      { setting: reg("HKLM\\SYSTEM\\CurrentControlSet\\Services\\LanmanServer\\Parameters", "RequireSecuritySignature", "1"), label: "Set HKLM\\SYSTEM\\CurrentControlSet\\Services\\LanmanServer\\Parameters\\RequireSecuritySignature to 1 (DWORD)", origin: "entry 2", controls: ["CD-SMB-002"] },
    ],
    not_applied: [
      { origin: "entry 3", description: "HKCU\\Software\\Policies\\Microsoft\\Windows\\Control Panel\\Desktop\\ScreenSaveActive", reason: "Only machine (HKLM) settings are applied; this is a per-user setting." },
      { origin: "entry 4", description: "HKLM\\SOFTWARE\\Policies\\Example\\Paths (REG_MULTI_SZ)", reason: "Multi-string values are not supported." },
    ],
    notes: [],
    created_by: me.user_id,
    created_at: "2026-12-07T09:40:00Z",
    approved_by: null,
    approved_at: null,
  },
];

const blRun = (n: number, scenario_id: string, guids: string[], before: Ex["outcome"][], after: Ex["outcome"][], at: string): EmulationRun => ({
  ...runBase,
  id: id("br", n),
  twin_id: twins[0]!.id,
  scenario_id,
  test_guids: guids,
  status: "completed",
  detail: "all tests attempted; twin reverted",
  preflight: preflight(true),
  provider: "qemu",
  verify_fixes: true,
  executions: [
    ...guids.map((g, i) => ({ ...exec(tests.find((t) => t.guid === g)!, before[i]!, at), phase: "before" as const })),
    ...guids.map((g, i) => ({ ...exec(tests.find((t) => t.guid === g)!, after[i]!, at), phase: "after" as const })),
  ],
  created_at: at,
  finished_at: new Date(new Date(at).getTime() + 11 * 60000).toISOString(),
});

export const baselineRuns: EmulationRun[] = [
  blRun(1, "baseline+credential-access", [tests[0]!.guid, tests[2]!.guid, tests[5]!.guid, tests[1]!.guid], ["missed", "detected", "logged", "detected"], ["missed", "detected", "logged", "detected"], "2026-12-07T09:20:00Z"),
  blRun(2, "baseline", [tests[0]!.guid, tests[2]!.guid, tests[5]!.guid], ["missed", "missed", "missed"], ["blocked", "detected", "missed"], "2026-12-07T08:40:00Z"),
];

export const baselineValidations: BaselineValidation[] = [
  {
    run_id: baselineRuns[0]!.id,
    baseline_id: baselines[0]!.id,
    created_at: baselineRuns[0]!.created_at,
    report: {
      verdict: "no_go",
      summary: "No-go: the baseline broke or weakened 1 thing the twin could measure.",
      reasons: ["Goes against a proven fix: LSA runs as a protected process"],
      status: "completed",
      detail: "4 of 4 settings applied",
      score_before: 48.3,
      score_after: 51.7,
      settings_planned: 4,
      settings_applied: 4,
      settings_refused: 0,
      refused_errors: [],
      not_applied: 1,
      controls: [
        { control_id: "CD-LSA-001", title: "LSA runs as a protected process", severity: "high", before: "fail", after: "fail", observed_before: "RunAsPPL: 0", observed_after: "RunAsPPL: 0", expected: "RunAsPPL: 1", targeted: true, effect: "unchanged", proven: true },
        { control_id: "CD-LOG-001", title: "PowerShell script block logging is on", severity: "medium", before: "fail", after: "pass", observed_before: "EnableScriptBlockLogging: 0", observed_after: "EnableScriptBlockLogging: 1", expected: "EnableScriptBlockLogging: 1", targeted: true, effect: "improved", proven: true },
        { control_id: "CD-AUD-001", title: "Process creation is audited", severity: "medium", before: "fail", after: "pass", observed_before: "Process Creation: No Auditing", observed_after: "Process Creation: Success", expected: "Success", targeted: true, effect: "improved", proven: false },
        { control_id: "CD-UAC-001", title: "User Account Control is on", severity: "high", before: "fail", after: "fail", observed_before: "EnableLUA: 0", observed_after: "EnableLUA: 0", expected: "EnableLUA: 1", targeted: false, effect: "unchanged", proven: true },
      ],
      attacks: [
        { test_guid: tests[0]!.guid, technique_id: "T1003.001", test_name: tests[0]!.name, before: "missed", after: "missed", effect: "same", regression: true, proven_by: ["CD-LSA-001"], proven_outcome: "blocked" },
        { test_guid: tests[2]!.guid, technique_id: "T1548.002", test_name: tests[2]!.name, before: "detected", after: "detected", effect: "same", regression: true, proven_by: ["CD-UAC-001", "CD-UAC-002"], proven_outcome: "detected" },
        { test_guid: tests[5]!.guid, technique_id: "T1087.001", test_name: tests[5]!.name, before: "logged", after: "logged", effect: "same", regression: true, proven_by: ["CD-LOG-001"], proven_outcome: "logged" },
        { test_guid: tests[1]!.guid, technique_id: "T1003.002", test_name: tests[1]!.name, before: "detected", after: "detected", effect: "same", regression: false },
      ],
      problems: [
        {
          kind: "proven_fix_undone",
          severity: "blocker",
          title: "Goes against a proven fix: LSA runs as a protected process",
          detail: "An earlier run proved this fix blocks \"Dump LSASS with a signed helper\". The baseline sets RunAsPPL to 0, and with it applied the attack was missed.",
          control_id: "CD-LSA-001",
          test_guid: tests[0]!.guid,
        },
      ],
      proven: [
        { control_id: "CD-LSA-001", test_guid: tests[0]!.guid, test_name: tests[0]!.name, technique_id: "T1003.001", outcome: "blocked", run_id: runs[runs.length - 1]!.id },
        { control_id: "CD-UAC-001", test_guid: tests[2]!.guid, test_name: tests[2]!.name, technique_id: "T1548.002", outcome: "detected", run_id: runs[runs.length - 1]!.id },
        { control_id: "CD-LOG-001", test_guid: tests[5]!.guid, test_name: tests[5]!.name, technique_id: "T1087.001", outcome: "logged", run_id: runs[runs.length - 1]!.id },
      ],
      regression_tests: [tests[0]!.guid, tests[2]!.guid, tests[5]!.guid],
      scenario_ids: ["credential-access"],
    },
  },
  {
    run_id: baselineRuns[1]!.id,
    baseline_id: baselines[1]!.id,
    created_at: baselineRuns[1]!.created_at,
    report: {
      verdict: "go",
      summary: "Go: nothing the twin measured got worse with the baseline applied.",
      reasons: ["Leaves a proven protection out: T1087.001 Enumerate local users"],
      status: "completed",
      detail: "2 of 2 settings applied",
      score_before: 48.3,
      score_after: 58.6,
      settings_planned: 2,
      settings_applied: 2,
      settings_refused: 0,
      refused_errors: [],
      not_applied: 0,
      controls: [
        { control_id: "CD-LSA-001", title: "LSA runs as a protected process", severity: "high", before: "fail", after: "pass", observed_before: "RunAsPPL: 0", observed_after: "RunAsPPL: 1", expected: "RunAsPPL: 1", targeted: true, effect: "improved", proven: true },
        { control_id: "CD-UAC-001", title: "User Account Control is on", severity: "high", before: "fail", after: "pass", observed_before: "EnableLUA: 0", observed_after: "EnableLUA: 1", expected: "EnableLUA: 1", targeted: true, effect: "improved", proven: true },
      ],
      attacks: [
        { test_guid: tests[0]!.guid, technique_id: "T1003.001", test_name: tests[0]!.name, before: "missed", after: "blocked", effect: "improved", regression: true, proven_by: ["CD-LSA-001"], proven_outcome: "blocked" },
        { test_guid: tests[2]!.guid, technique_id: "T1548.002", test_name: tests[2]!.name, before: "missed", after: "detected", effect: "improved", regression: true, proven_by: ["CD-UAC-001", "CD-UAC-002"], proven_outcome: "detected" },
        { test_guid: tests[5]!.guid, technique_id: "T1087.001", test_name: tests[5]!.name, before: "missed", after: "missed", effect: "same", regression: true, proven_by: ["CD-LOG-001"], proven_outcome: "logged" },
      ],
      problems: [
        {
          kind: "protection_missing",
          severity: "warning",
          title: "Leaves a proven protection out: T1087.001 Enumerate local users",
          detail: "The fix CD-LOG-001 made this attack logged in an earlier run; with this baseline alone it is missed. Roll the fix out alongside the baseline.",
          test_guid: tests[5]!.guid,
        },
      ],
      proven: [],
      regression_tests: [tests[0]!.guid, tests[2]!.guid, tests[5]!.guid],
      scenario_ids: [],
    },
  },
];
