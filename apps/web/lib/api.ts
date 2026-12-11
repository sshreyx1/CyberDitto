// Hand-written typed client for the control-plane API, kept in sync with
// api/openapi.yaml by hand for now — codegen (openapi-typescript) is not
// wired up yet (docs/PROGRESS.md, Taskfile.yml's `gen` task).
import { DEMO_API_BASE, demoFetch, isDemoMode } from "./demo/mode";

// Production builds default to the same origin (the API behind the same
// reverse proxy); only development falls back to a local API, so a
// production build that forgot NEXT_PUBLIC_API_URL can never send
// credentials to whatever listens on the visitor's own machine.
const API_BASE =
  process.env.NEXT_PUBLIC_API_URL ?? (process.env.NODE_ENV === "production" ? "" : "http://localhost:8080");

// Offline demo (docs/adr/0018-website-and-demo.md): in a tab that entered
// /demo, every call is answered in the page by the demo handlers and never
// reaches the network or API_BASE.
function apiFetch(path: string, init?: RequestInit): Promise<Response> {
  if (isDemoMode()) return demoFetch(`${DEMO_API_BASE}${path}`, init);
  return fetch(`${API_BASE}${path}`, init);
}

export class ApiError extends Error {
  status: number;
  detail?: string;
  // The parsed error body, for endpoints whose error response carries data
  // (e.g. a refused emulation run returns the run with its preflight).
  body?: unknown;

  constructor(status: number, title: string, detail?: string, body?: unknown) {
    super(title);
    this.status = status;
    this.detail = detail;
    this.body = body;
  }
}

interface Problem {
  title?: string;
  detail?: string;
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await apiFetch(path, {
    ...init,
    // The session lives in an httpOnly cookie, never in localStorage
    // (docs/MASTER_PLAN.md §6.2) — this is what makes it come along.
    credentials: "include",
    headers: {
      ...(init?.body ? { "Content-Type": "application/json" } : {}),
      ...init?.headers,
    },
  });

  if (!res.ok) {
    let title = res.statusText || `request failed (${res.status})`;
    let detail: string | undefined;
    let body: unknown;
    try {
      body = await res.json();
      const problem = body as Problem;
      title = problem.title ?? title;
      detail = problem.detail;
    } catch {
      // Not a JSON body (e.g. a plain 401/403 with no body).
    }
    throw new ApiError(res.status, title, detail, body);
  }

  if (res.status === 204 || res.headers.get("Content-Length") === "0") {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export type Role = "owner" | "admin" | "analyst" | "viewer";

export interface Me {
  user_id: string;
  email: string;
  workspace_id: string;
  role: Role;
  approver: boolean;
}

export interface LoginResult {
  user_id: string;
  email: string;
  role: Role;
}

export type TwinState =
  | "requested"
  | "imaging"
  | "provisioning"
  | "applying"
  | "verifying"
  | "ready"
  | "running"
  | "stopped"
  | "failed"
  | "destroyed";

export interface Twin {
  id: string;
  workspace_id: string;
  snapshot_id: string;
  /** "<asset> · twin N" by default; renameable. */
  name: string;
  provider: string;
  state: TwinState;
  fidelity_score: number | null;
  fidelity_report: FidelityReport | null;
  created_at: string;
  updated_at: string;
}

export type FidelityItemStatus = "match" | "mismatch" | "unknown" | "not_replicated";

/** Measured inside the twin after configuration (docs/lab.md). */
export interface FidelityReport {
  score: number | null;
  matched: number;
  compared: number;
  plan_size: number;
  plan_failures: number;
  items: { category: string; setting: string; source: string; twin: string; status: FidelityItemStatus }[] | null;
  known_gaps: { category: string; reason: string }[] | null;
  /** Settings Windows refused while configuring the twin (a sample). */
  plan_errors?: string[];
  /** How well each area of the machine was copied. */
  categories?: { category: string; matched: number; compared: number; unknown?: number }[];
}

export interface Asset {
  id: string;
  workspace_id: string;
  name: string;
  created_at: string;
  updated_at: string;
}

export interface SnapshotSummary {
  id: string;
  asset_id: string;
  version: number;
  sha256: string;
  created_at: string;
  /** Collector signature (docs/adr/0023): signed by the machine key pinned
   * for this asset, signed by a different key than before, or not signed. */
  signature?: SnapshotSignature;
}

export type SnapshotSignature = "verified" | "key_changed" | "unsigned";

export type FindingStatus = "pass" | "fail" | "unknown" | "not_applicable";
export type Severity = "high" | "medium" | "low";

export interface Finding {
  control_id: string;
  title: string;
  category: string;
  severity: Severity;
  status: FindingStatus;
  observed: unknown;
  expected: string;
  reason: string;
  remediation: string;
  techniques: string[];
  /** The failure in everyday words, and what it could lead to. */
  problem?: string;
  risk?: string;
}

export interface Assessment {
  id: string;
  snapshot_id: string;
  twin_id: string | null;
  engine: string;
  engine_version: string;
  score: number | null;
  counts: { passed: number; failed: number; unknown: number; not_applicable: number };
  findings?: Finding[];
  created_at: string;
}

export interface AssessmentChange {
  control_id: string;
  title: string;
  severity: Severity;
  before: FindingStatus | "";
  after: FindingStatus | "";
  direction: "regressed" | "improved" | "changed";
}

export interface AssessmentDiff {
  before: Assessment;
  after: Assessment;
  changes: AssessmentChange[];
}

export type ReportFormat = "json" | "sarif" | "navigator";

export type RiskTier = "benign" | "intrusive";

export interface CatalogTest {
  guid: string;
  technique_id: string;
  technique_name: string;
  name: string;
  description: string;
  executor: string;
  elevation_required: boolean;
  command: string;
  cleanup?: string;
  risk_tier: RiskTier;
  curation_note?: string;
}

export interface Scenario {
  id: string;
  name: string;
  description: string;
  test_guids: string[];
}

export interface AttackCatalog {
  source: string;
  repository: string;
  commit: string;
  commit_date: string;
  license: string;
  verified: boolean;
  verification_detail: string;
  authorisation_statement: string;
  limits: { max_tests_per_run: number; max_run_seconds: number; max_test_seconds: number };
  tests: CatalogTest[];
  scenarios: Scenario[];
  /** Ordered kill-chains (docs/adr/0027). Absent on older API builds. */
  campaigns?: Campaign[];
  /** The control catalog's ATT&CK mapping, for ranking chain breakers. */
  controls?: ControlSummary[];
}

export interface PreflightCheck {
  id: string;
  name: string;
  passed: boolean;
  detail: string;
  /** Settled once the run starts: lab isolation is proven after the twin boots, before any test. */
  pending?: boolean;
}

export type RunStatus = "preflight_failed" | "running" | "completed" | "aborted" | "failed";
export type Outcome = "blocked" | "detected" | "logged" | "missed" | "not_executed" | "error" | "skipped";

export interface Execution {
  test_guid: string;
  technique_id: string;
  test_name: string;
  risk_tier: RiskTier;
  outcome: Outcome;
  detail: string;
  evidence: ExecutionEvidence | null;
  /** "before" the fixes (the twin as copied) or "after" them. */
  phase?: "before" | "after";
  started_at: string;
  finished_at: string;
}

export interface LabEvent {
  log: string;
  event_id: number;
  time: string;
  summary: string;
}

/** What the twin recorded for one test (docs/outcome-classification.md). */
export interface ExecutionEvidence {
  rule: string;
  exit_code: number;
  timed_out: boolean;
  stdout?: string;
  stderr?: string;
  cleanup_exit?: number;
  defender_events?: LabEvent[];
  /** In the window, but naming another test's script: not counted. */
  foreign_defender_events?: LabEvent[];
  process_events?: LabEvent[];
  script_block_events?: LabEvent[];
  telemetry_errors?: string[];
}

export interface EmulationRun {
  id: string;
  twin_id: string;
  scenario_id: string;
  test_guids: string[];
  status: RunStatus;
  detail: string;
  preflight: PreflightCheck[];
  catalog_source: string;
  catalog_commit: string;
  provider: string;
  authorised_by: string;
  authorisation_statement: string;
  executions: Execution[];
  verify_fixes?: boolean;
  verification?: Verification | null;
  /** The computed attack-path for a campaign run (docs/adr/0027); null otherwise. */
  chain?: ChainReport | null;
  created_at: string;
  finished_at: string | null;
}

/** The fix-and-retest result of a run (docs/lab.md, "Proving the fixes"). */
export interface Verification {
  status: "running" | "completed" | "failed" | "not_supported";
  detail?: string;
  score_before: number | null;
  score_after: number | null;
  fixes_applied: number;
  fixes_failed: number;
  fix_errors?: string[];
  controls: VerifiedControl[];
  tests: VerifiedTest[];
}

export interface VerifiedControl {
  control_id: string;
  title: string;
  severity: Severity;
  automated: boolean;
  before: FindingStatus | "";
  after: FindingStatus | "";
}

export interface VerifiedTest {
  test_guid: string;
  technique_id: string;
  test_name: string;
  before: Outcome;
  after: Outcome;
  /** Got through before (missed or logged), blocked or detected after. */
  improved: boolean;
  regressed: boolean;
  /** Missed before; the twin's own logs recorded it after. */
  now_logged?: boolean;
  logged_by?: ("process_creation" | "script_block")[] | null;
  /** Automated fixes applied in the run that target this attack (null or absent on older runs). */
  fixes?: string[] | null;
}

export interface ScanStatus {
  /** Whether this server can scan the machine it runs on. */
  local_scan: boolean;
  local_scan_reason: string;
  collector_available: boolean;
  /** Where a collector on the console user's own PC uploads; "" means this page's origin. */
  this_pc_url?: string;
}

/** A stored snapshot, assessed straight away when possible. */
export interface ScanResult extends SnapshotSummary {
  assessment_id?: string;
  score?: number | null;
}

/** A "Scan this PC" request: it runs in the background until it finishes. */
export interface ScanRequest {
  id: string;
  asset_id: string;
  status: "queued" | "running" | "succeeded" | "failed";
  detail: string;
  snapshot_id: string | null;
  assessment_id: string | null;
  score: number | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

export interface GapFactor {
  name: string;
  value: number;
  explanation: string;
}

export interface Gap {
  control_id: string;
  title: string;
  category: string;
  severity: Severity;
  reason: string;
  remediation: string;
  problem?: string;
  risk?: string;
  priority: number;
  factors: GapFactor[];
  techniques: {
    technique_id: string;
    evidence: "untested" | "succeeded" | "blocked";
    observations: { run_id: string; test_name: string; outcome: Outcome }[];
  }[];
}

/** What a twin showed about a fix: proven against an attack, confirmed by its check, not effective, or not tried. */
export type FixProof = "attack" | "twin" | "not_effective" | "untested";

export interface RemediationFix {
  control_id: string;
  summary: string;
  reboot_required: boolean;
  risk: string;
  proof: FixProof;
  attacks: { technique_id: string; test_name: string; before: Outcome; after: Outcome }[];
}

export interface RemediationPlan {
  filename: string;
  automated: RemediationFix[];
  manual: { control_id: string; title: string; remediation: string }[];
  /** Fixes left out because the twin didn't confirm them (only=proven). */
  skipped: RemediationFix[];
  /** The fix-verifying run the proof comes from, if any. */
  verified: { run_id: string; twin_id: string; at: string; score_before: number | null; score_after: number | null } | null;
}

export interface GapsResult {
  assessment_id: string;
  snapshot_id: string;
  evidence_base: { twins: string[] | null; runs: number; observations: number };
  formula: string;
  gaps: Gap[];
}

// --- Ditto (docs/copilot.md) ---

export interface CopilotStatus {
  enabled: boolean;
  provider?: "local" | "off";
  model?: string;
  llm_reachable?: boolean;
  llm_detail?: string;
  narrator?: "llm" | "template";
  intent_model_verified?: boolean;
  intent_model_detail?: string;
  daily_token_budget?: number;
  tokens_used_today?: number;
  intents?: string[];
}

export interface CopilotThread {
  id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

// Where the user is in the console, so "this assessment" resolves.
export interface CopilotPageContext {
  page?: string;
  entity_type?: "assessment" | "finding" | "run" | "twin" | "asset" | "technique";
  entity_id?: string;
  control_id?: string;
}

export interface CopilotEvidence {
  id: string;
  kind: string;
  ref_id: string;
  title: string;
  detail: string;
  link?: string;
}

export interface CopilotToolCall {
  name: string;
  args?: Record<string, string>;
  ok: boolean;
  error?: string;
  evidence?: string[];
  duration_ms: number;
}

export interface CopilotMessage {
  id: string;
  thread_id: string;
  role: "user" | "assistant";
  content: string;
  intent: string;
  confidence: number;
  evidence: CopilotEvidence[];
  tool_trace: CopilotToolCall[];
  model: string;
  prompt_tokens: number;
  completion_tokens: number;
  meta: {
    narrator: string;
    fallback_reason?: string;
    invalid_citations?: string[];
    appended_evidence?: boolean;
    clarify?: boolean;
    safety_rule?: string;
    predicted_intent?: string;
    tool_calls_truncated?: boolean;
  };
  created_at: string;
}

export interface CopilotProposedTest {
  guid: string;
  name: string;
  technique_id: string;
  risk_tier: RiskTier;
  executor: string;
  command: string;
}

export interface CopilotApproval {
  id: string;
  thread_id: string;
  message_id: string;
  requested_by: string;
  status: "pending" | "approved" | "denied";
  proposal: {
    twin_id: string;
    twin_state: string;
    scenario_id?: string;
    scenario_name?: string;
    tests: CopilotProposedTest[];
    rationale: string;
  };
  decided_by: string | null;
  decided_at: string | null;
  run_id: string | null;
  note: string;
  created_at: string;
  authorisation_statement: string;
}

export interface CopilotIntentEvent {
  intent: string;
  confidence: number;
  clarify: boolean;
  rule: string;
  predicted: string;
  alternatives: { intent: string; probability: number }[] | null;
}

// One server-sent event of a Copilot turn.
export type CopilotEvent =
  | { type: "intent"; data: CopilotIntentEvent }
  | { type: "tool"; data: CopilotToolCall }
  | { type: "evidence"; data: CopilotEvidence[] }
  | { type: "token"; data: { text: string } }
  // The answer built from evidence, sent before the model starts.
  | { type: "draft"; data: { text: string } }
  // The local model has started rewriting the draft.
  | { type: "status"; data: { stage: "rewriting"; model?: string } }
  | { type: "reset"; data: Record<string, never> }
  | {
      type: "done";
      data: { user_message: CopilotMessage; message: CopilotMessage; approval: CopilotApproval | null };
    }
  | { type: "error"; data: { message: string } };

export interface Member {
  user_id: string;
  email: string;
  role: Role;
  approver: boolean;
  joined_at: string;
  /** The signed-in user. */
  you: boolean;
}

export interface Invite {
  id: string;
  email: string;
  role: Role;
  approver: boolean;
  created_at: string;
  expires_at: string;
}

export interface InviteLookup {
  email: string;
  role: Role;
  workspace_name: string;
  expires_at: string;
}

export interface ApiToken {
  id: string;
  name: string;
  scope: "read" | "upload";
  created_at: string;
  expires_at: string;
  last_used_at: string | null;
  revoked_at: string | null;
}

export interface Passkey {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
}

// WebAuthn options and credentials as JSON: binary fields are base64url
// strings (lib/passkeys.ts converts them for navigator.credentials).
export interface PasskeyOptionsJSON {
  publicKey: Record<string, unknown>;
  mediation?: string;
}

export interface PasskeyCredentialJSON {
  id: string;
  rawId: string;
  type: string;
  authenticatorAttachment?: string | null;
  clientExtensionResults: Record<string, unknown>;
  response: Record<string, unknown>;
}

// Parses a text/event-stream body into events. Every data line the API
// sends is a single JSON value.
async function readSSE(body: ReadableStream<Uint8Array>, onEvent: (e: CopilotEvent) => void): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (value) buffer += decoder.decode(value, { stream: true });
    let sep: number;
    while ((sep = buffer.indexOf("\n\n")) >= 0) {
      const frame = buffer.slice(0, sep);
      buffer = buffer.slice(sep + 2);
      let type = "";
      let data = "";
      for (const line of frame.split("\n")) {
        if (line.startsWith("event: ")) type = line.slice(7);
        else if (line.startsWith("data: ")) data += line.slice(6);
      }
      if (type && data) onEvent({ type, data: JSON.parse(data) } as CopilotEvent);
    }
    if (done) return;
  }
}

export const api = {
  setupStatus: () => request<{ initialized: boolean; setup_code_required?: boolean }>("/api/v1/auth/setup-status"),

  setup: (email: string, password: string, setupCode?: string) =>
    request<void>("/api/v1/auth/setup", {
      method: "POST",
      body: JSON.stringify(setupCode ? { setup_code: setupCode, email, password } : { email, password }),
    }),

  login: (email: string, password: string) =>
    request<LoginResult>("/api/v1/auth/login", {
      method: "POST",
      body: JSON.stringify({ email, password }),
    }),

  logout: () => request<void>("/api/v1/auth/logout", { method: "POST" }),

  me: () => request<Me>("/api/v1/me"),

  listAssets: () => request<{ assets: Asset[] }>("/api/v1/assets"),

  createAsset: (name: string) =>
    request<Asset>("/api/v1/assets", { method: "POST", body: JSON.stringify({ name }) }),

  getAsset: (id: string) => request<Asset>(`/api/v1/assets/${id}`),

  listSnapshots: (assetId: string) =>
    request<{ snapshots: SnapshotSummary[] }>(`/api/v1/assets/${assetId}/snapshots`),

  // The collector's output file is sent as-is (a Blob keeps the exact
  // bytes), so the server's SHA-256 matches the one the collector printed.
  uploadSnapshot: (assetId: string, file: Blob) =>
    request<ScanResult>(`/api/v1/assets/${assetId}/snapshots`, { method: "POST", body: file }),

  scanStatus: () => request<ScanStatus>("/api/v1/scan/status"),

  // Runs the collector on the server's own machine. It waits for the
  // person there to approve Windows' elevation prompt, then for the scan.
  /** Queues a scan of this PC; it carries on in the background. */
  scanLocal: (assetId: string) => request<ScanRequest>(`/api/v1/assets/${assetId}/scan-local`, { method: "POST" }),
  listScans: (opts: { assetId?: string; since?: string } = {}) => {
    const q = new URLSearchParams();
    if (opts.assetId) q.set("asset_id", opts.assetId);
    if (opts.since) q.set("since", opts.since);
    const qs = q.toString();
    return request<{ scans: ScanRequest[] }>(`/api/v1/scans${qs ? `?${qs}` : ""}`);
  },
  renameAsset: (id: string, name: string) =>
    request<Asset>(`/api/v1/assets/${id}`, { method: "PATCH", body: JSON.stringify({ name }) }),
  deleteAsset: (id: string) => request<void>(`/api/v1/assets/${id}`, { method: "DELETE" }),
  /** Make the key that signed this snapshot the machine's trusted key, after a reinstall (owners and admins; docs/adr/0023). */
  trustSnapshotKey: (assetId: string, snapshotId: string) =>
    request<void>(`/api/v1/assets/${assetId}/snapshots/${snapshotId}/trust-key`, { method: "POST" }),

  /** The API's address as another machine on the network would use it. */
  apiBase: () => API_BASE,

  // A short-lived token that can only upload snapshots, for the
  // one-line enrolment command on another machine.
  createUploadToken: (name: string, expiresInDays = 1) =>
    request<ApiToken & { token: string }>("/api/v1/tokens", {
      method: "POST",
      body: JSON.stringify({ name, scope: "upload", expires_in_days: expiresInDays }),
    }),

  runAssessment: (target: { snapshot_id: string } | { twin_id: string }) =>
    request<Assessment>("/api/v1/assessments", { method: "POST", body: JSON.stringify(target) }),

  listAssessments: () => request<{ assessments: Assessment[] }>("/api/v1/assessments"),

  getAssessment: (id: string) => request<Assessment>(`/api/v1/assessments/${id}`),

  getGaps: (assessmentId: string) => request<GapsResult>(`/api/v1/assessments/${assessmentId}/gaps`),

  getRemediationPlan: (assessmentId: string, onlyProven = false) =>
    request<RemediationPlan>(`/api/v1/assessments/${assessmentId}/remediation${onlyProven ? "?only=proven" : ""}`),

  // Fetched (not a plain link) so the session cookie comes along on any
  // deployment layout; returns the script text for the caller to save.
  downloadRemediationScript: async (assessmentId: string, onlyProven = false): Promise<Blob> => {
    const res = await apiFetch(`/api/v1/assessments/${assessmentId}/remediation.ps1${onlyProven ? "?only=proven" : ""}`, { credentials: "include" });
    if (!res.ok) throw new ApiError(res.status, res.statusText || "download failed");
    return res.blob();
  },

  // Returns the report body plus the server's suggested filename.
  downloadReport: async (assessmentId: string, format: ReportFormat): Promise<{ blob: Blob; filename: string }> => {
    const res = await apiFetch(`/api/v1/assessments/${assessmentId}/report?format=${format}`, {
      credentials: "include",
    });
    if (!res.ok) throw new ApiError(res.status, res.statusText || "download failed");
    const match = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "");
    return { blob: await res.blob(), filename: match?.[1] ?? `cyberditto-report.${format === "sarif" ? "sarif" : "json"}` };
  },

  listAssetAssessments: (assetId: string) =>
    request<{ assessments: Assessment[] }>(`/api/v1/assets/${assetId}/assessments`),

  diffAssessments: (afterId: string, beforeId: string) =>
    request<AssessmentDiff>(`/api/v1/assessments/${afterId}/diff?against=${encodeURIComponent(beforeId)}`),

  getAttackCatalog: () => request<AttackCatalog>("/api/v1/attack/catalog"),

  // A refused run comes back as 422 with the run body (its preflight
  // results), so this resolves either way instead of throwing on 422.
  startRun: async (body: {
    twin_id: string;
    scenario_id?: string;
    /** Several scenarios as one run; their tests are joined, up to the per-run limit. */
    scenario_ids?: string[];
    /** A kill-chain campaign; runs its ordered steps instead of a scenario. */
    campaign_id?: string;
    test_guids?: string[];
    authorisation_acknowledged: boolean;
    /** Apply the reviewed fixes inside the twin and rerun the same tests. */
    verify_fixes?: boolean;
  }): Promise<EmulationRun> => {
    try {
      return await request<EmulationRun>("/api/v1/runs", { method: "POST", body: JSON.stringify(body) });
    } catch (err) {
      if (err instanceof ApiError && err.status === 422 && err.body && typeof err.body === "object" && "preflight" in err.body) {
        return err.body as EmulationRun;
      }
      throw err;
    }
  },

  listRuns: () => request<{ runs: EmulationRun[] }>("/api/v1/runs"),

  getRun: (id: string) => request<EmulationRun>(`/api/v1/runs/${id}`),

  abortRun: (id: string) => request<EmulationRun>(`/api/v1/runs/${id}/abort`, { method: "POST" }),

  listTwins: () => request<{ twins: Twin[] }>("/api/v1/twins"),

  createTwin: (snapshotId: string) =>
    request<Twin>("/api/v1/twins", { method: "POST", body: JSON.stringify({ snapshot_id: snapshotId }) }),

  getTwin: (id: string) => request<Twin>(`/api/v1/twins/${id}`),

  renameTwin: (id: string, name: string) =>
    request<Twin>(`/api/v1/twins/${id}`, { method: "PATCH", body: JSON.stringify({ name }) }),

  startTwin: (id: string) => request<Twin>(`/api/v1/twins/${id}/start`, { method: "POST" }),

  stopTwin: (id: string) => request<Twin>(`/api/v1/twins/${id}/stop`, { method: "POST" }),

  destroyTwin: (id: string) => request<Twin>(`/api/v1/twins/${id}/destroy`, { method: "POST" }),

  // Not a plain request(): this is a stream URL for the caller to hand to
  // an EventSource, not a JSON response to decode.
  /**
   * Follows a twin's build log. Calls onEvent for each line and returns a
   * function that stops following. Uses server-sent events normally; the
   * demo polls the in-page handlers instead.
   */
  followTwinEvents: (id: string, onEvent: (data: string) => void): (() => void) => {
    const path = `/api/v1/twins/${id}/events`;
    if (!isDemoMode()) {
      const source = new EventSource(`${API_BASE}${path}`, { withCredentials: true });
      source.onmessage = (event) => onEvent(event.data);
      return () => source.close();
    }
    let stopped = false;
    const poll = async () => {
      if (stopped) return;
      try {
        const text = await (await demoFetch(`${DEMO_API_BASE}${path}`)).text();
        for (const line of text.split(/\r?\n/)) if (line.startsWith("data: ") && !stopped) onEvent(line.slice(6));
      } catch {
        // The next poll tries again.
      }
    };
    void poll();
    const timer = window.setInterval(poll, 1500);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  },

  copilotStatus: () => request<CopilotStatus>("/api/v1/copilot/status"),

  createCopilotThread: (title?: string) =>
    request<CopilotThread>("/api/v1/copilot/threads", { method: "POST", body: JSON.stringify({ title: title ?? "" }) }),

  listCopilotThreads: () => request<{ threads: CopilotThread[] }>("/api/v1/copilot/threads"),

  getCopilotThread: (id: string) =>
    request<{ thread: CopilotThread; messages: CopilotMessage[]; approvals: CopilotApproval[] }>(
      `/api/v1/copilot/threads/${id}`,
    ),

  // Streams one turn. Errors before the stream opens (validation, rate
  // limit, disabled) throw ApiError like any other request.
  sendCopilotMessage: async (
    threadId: string,
    content: string,
    context: CopilotPageContext,
    onEvent: (e: CopilotEvent) => void,
    signal?: AbortSignal,
  ): Promise<void> => {
    const res = await apiFetch(`/api/v1/copilot/threads/${threadId}/messages`, {
      method: "POST",
      credentials: "include",
      headers: { "Content-Type": "application/json", Accept: "text/event-stream" },
      body: JSON.stringify({ content, context }),
      signal,
    });
    if (!res.ok || !res.body) {
      let problem: Problem = {};
      try {
        problem = (await res.json()) as Problem;
      } catch {
        // no body
      }
      throw new ApiError(res.status, problem.title ?? `request failed (${res.status})`, problem.detail);
    }
    await readSSE(res.body, onEvent);
  },

  approveCopilotRun: (approvalId: string) =>
    request<{ approval: CopilotApproval; run: EmulationRun | null }>(`/api/v1/copilot/approvals/${approvalId}/approve`, {
      method: "POST",
      body: JSON.stringify({ authorisation_acknowledged: true }),
    }),

  denyCopilotRun: (approvalId: string, note: string) =>
    request<{ approval: CopilotApproval }>(`/api/v1/copilot/approvals/${approvalId}/deny`, {
      method: "POST",
      body: JSON.stringify({ note }),
    }),

  // Read-only API tokens for the MCP server. The plaintext token is only
  // in createApiToken's response.
  createApiToken: (name: string, expiresInDays?: number) =>
    request<ApiToken & { token: string }>("/api/v1/tokens", {
      method: "POST",
      body: JSON.stringify({ name, expires_in_days: expiresInDays ?? 0 }),
    }),

  listApiTokens: () => request<{ tokens: ApiToken[] }>("/api/v1/tokens"),

  revokeApiToken: (id: string) => request<void>(`/api/v1/tokens/${id}`, { method: "DELETE" }),

  // Account and members. There is no email: an invite is a link the
  // inviter copies (/invite#<token>, so the token never reaches a log).
  changePassword: (currentPassword: string, newPassword: string) =>
    request<void>("/api/v1/me/password", {
      method: "POST",
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    }),

  listMembers: () => request<{ members: Member[]; invites: Invite[] }>("/api/v1/members"),

  updateMember: (userId: string, patch: { role?: Role; approver?: boolean }) =>
    request<Member>(`/api/v1/members/${userId}`, { method: "PATCH", body: JSON.stringify(patch) }),

  removeMember: (userId: string) => request<void>(`/api/v1/members/${userId}`, { method: "DELETE" }),

  createInvite: (email: string, role: Role, approver: boolean) =>
    request<{ invite: Invite; token: string }>("/api/v1/invites", {
      method: "POST",
      body: JSON.stringify({ email, role, approver }),
    }),

  revokeInvite: (id: string) => request<void>(`/api/v1/invites/${id}`, { method: "DELETE" }),

  lookupInvite: (token: string) =>
    request<InviteLookup>("/api/v1/invites/lookup", { method: "POST", body: JSON.stringify({ token }) }),

  acceptInvite: (token: string, password: string) =>
    request<unknown>("/api/v1/invites/accept", { method: "POST", body: JSON.stringify({ token, password }) }),

  // Passkeys (WebAuthn, docs/adr/0022-passkeys.md). lib/passkeys.ts runs
  // the browser side; these are the raw calls.
  listPasskeys: () => request<{ passkeys: Passkey[] }>("/api/v1/me/passkeys"),

  passkeyRegisterBegin: (currentPassword: string) =>
    request<PasskeyOptionsJSON>("/api/v1/me/passkeys/register/begin", { method: "POST", body: JSON.stringify({ current_password: currentPassword }) }),

  passkeyRegisterFinish: (name: string, credential: PasskeyCredentialJSON) =>
    request<Passkey>("/api/v1/me/passkeys/register/finish", { method: "POST", body: JSON.stringify({ name, credential }) }),

  deletePasskey: (id: string) => request<void>(`/api/v1/me/passkeys/${id}`, { method: "DELETE" }),

  passkeyLoginBegin: () => request<PasskeyOptionsJSON>("/api/v1/auth/passkey/begin", { method: "POST" }),

  passkeyLoginFinish: (credential: PasskeyCredentialJSON) =>
    request<LoginResult>("/api/v1/auth/passkey/finish", { method: "POST", body: JSON.stringify({ credential }) }),
};

// ---- Detection rules replayed on a run's evidence (docs/adr/0025) ----------

export type DetectionLogSource = "process_creation" | "ps_script" | "windefend";

/** The pinned SigmaHQ rule set, with what could and could not be checked. */
export interface DetectionRuleSet {
  source: string;
  repository: string;
  release: string;
  commit: string;
  license: string;
  license_url: string;
  loaded: number;
  by_source: Partial<Record<DetectionLogSource, number>>;
  skipped: number;
  skipped_reasons: Record<string, number>;
  /** Process-creation rules that need fields only Sysmon records. */
  need_sysmon: number;
  /** Set when the pinned file failed verification: nothing was checked. */
  error?: string;
}

/** A public rule that fires on a test's recorded events. Author and link travel with it (Detection Rule License). */
export interface DetectionMatch {
  id: string;
  title: string;
  level: string;
  status: string;
  author: string;
  description: string;
  link: string;
  log_source: DetectionLogSource;
  techniques: string[];
  /** The rule as its author published it. */
  rule: string;
  events: number;
  example: string;
}

/** Evidence the rules needed that the twin didn't record. */
export interface DetectionGap {
  log_source: DetectionLogSource;
  control: string;
  detail: string;
  rules: number;
}

/** The first alert for a blocked or detected test. */
export interface DetectionAlert {
  source: string;
  label: string;
  event_id?: number;
  at?: string;
  /** Seconds from the test's start to the alert; absent when it can't be measured. */
  seconds?: number;
  note?: string;
}

export interface ExecutionDetections {
  index: number;
  test_guid: string;
  technique_id: string;
  test_name: string;
  outcome: Outcome;
  phase: "before" | "after";
  ran: boolean;
  process_events: number;
  script_block_events: number;
  defender_events: number;
  command_lines: boolean;
  truncated: boolean;
  matches: DetectionMatch[];
  gaps: DetectionGap[];
  alert?: DetectionAlert;
}

export interface DetectionSummary {
  phase: "before" | "after";
  ran: number;
  with_matches: number;
  unalerted: number;
  unalerted_with_matches: number;
  distinct_rules: number;
  alerted: number;
  timed: number;
  median_seconds?: number;
  caught_by: { source: string; label: string; tests: number }[];
}

export interface RunDetections {
  run_id: string;
  rule_set: DetectionRuleSet;
  executions: ExecutionDetections[];
  summaries: DetectionSummary[];
}

export const getRunDetections = (runId: string) => request<RunDetections>(`/api/v1/runs/${runId}/detections`);
// ---- Continuous validation (docs/adr/0026) ---------------------------------
// Scan schedules, the fixes a machine's twins proved, and approver-signed
// standing authorisations for the server to re-run those fixes' proving
// tests. Kept in one block, apart from `api`, so it merges cleanly.

export type ScanCadence = "daily" | "weekly";

export interface ScanSchedule {
  id: string;
  cadence: ScanCadence;
  /** 0 = Sunday … 6 = Saturday; weekly only. */
  weekday: number | null;
  /** "HH:MM", local to `timezone`. */
  time: string;
  timezone: string;
  enabled: boolean;
  next_run_at: string;
  last_run_at: string | null;
  /** "queued", or why no scan was queued the last time it was due. */
  last_result: string;
  updated_at: string;
}

export type ScheduledScanOutcome =
  | ""
  | "scan_failed"
  | "no_change"
  | "regressed"
  | "undone_alert"
  | "retest_started"
  | "retest_refused"
  | "not_comparable";

export interface ScheduledScan {
  scan_id: string;
  created_at: string;
  checked_at: string | null;
  outcome: ScheduledScanOutcome;
  detail: string;
  undone_controls: string[];
  run_id: string | null;
}

export interface ScanScheduleView {
  schedulable: boolean;
  /** Why the machine can't be scanned on a schedule. */
  reason: string;
  schedule: ScanSchedule | null;
  recent: ScheduledScan[];
}

export interface ProvingTest {
  guid: string;
  name: string;
  technique_id: string;
  after: Outcome;
}

export interface ProvenFixCheck {
  run_id: string;
  at: string;
  /** Whether the fix still stopped, caught or recorded the attacks. */
  held: boolean;
}

export interface ProvenFix {
  control_id: string;
  title: string;
  /** "attack": an attack was stopped, caught or recorded after the fix; "twin": only the twin's check passed. */
  proof: "attack" | "twin";
  tests: ProvingTest[];
  first_proved_at: string;
  last_validated_at: string;
  last_validated_run: string;
  last_check: ProvenFixCheck | null;
}

export interface ProvenFixes {
  fixes: ProvenFix[];
  twins: { id: string; name: string; state: TwinState; snapshot_id: string }[];
}

export type StandingPeriod = "day" | "week";

export interface StandingRun {
  id: string;
  reason: "regression" | "keep_validating";
  control_ids: string[];
  run_id: string | null;
  detail: string;
  created_at: string;
}

export interface StandingAuthorisation {
  id: string;
  asset_id: string;
  twin_id: string;
  control_ids: string[];
  test_guids: string[];
  max_runs: number;
  period: StandingPeriod;
  validate_every: StandingPeriod | null;
  next_validation_at: string | null;
  statement: string;
  note: string;
  created_by: string;
  created_at: string;
  expires_at: string;
  revoked_at: string | null;
  revoked_by: string | null;
  active: boolean;
  runs: StandingRun[];
}

export interface StandingAuthorisations {
  authorisations: StandingAuthorisation[];
  /** What the approver confirms when signing. */
  statement: string;
  limits: { max_days: number; max_runs_per_period: number };
}

export interface NewStandingAuthorisation {
  asset_id: string;
  twin_id: string;
  control_ids: string[];
  max_runs: number;
  period: StandingPeriod;
  /** "" for off. */
  validate_every: StandingPeriod | "";
  expires_in_days: number;
  note: string;
  authorisation_acknowledged: boolean;
  password: string;
}

export const continuousApi = {
  getScanSchedule: (assetId: string) => request<ScanScheduleView>(`/api/v1/assets/${assetId}/scan-schedule`),

  putScanSchedule: (assetId: string, body: { cadence: ScanCadence; weekday: number | null; time: string; timezone: string; enabled: boolean }) =>
    request<ScanSchedule>(`/api/v1/assets/${assetId}/scan-schedule`, { method: "PUT", body: JSON.stringify(body) }),

  deleteScanSchedule: (assetId: string) => request<void>(`/api/v1/assets/${assetId}/scan-schedule`, { method: "DELETE" }),

  getProvenFixes: (assetId: string) => request<ProvenFixes>(`/api/v1/assets/${assetId}/proven-fixes`),

  listStandingAuthorisations: (assetId?: string) =>
    request<StandingAuthorisations>(`/api/v1/standing-authorisations${assetId ? `?asset_id=${encodeURIComponent(assetId)}` : ""}`),

  createStandingAuthorisation: (body: NewStandingAuthorisation) =>
    request<StandingAuthorisation>("/api/v1/standing-authorisations", { method: "POST", body: JSON.stringify(body) }),

  revokeStandingAuthorisation: (id: string) => request<StandingAuthorisation>(`/api/v1/standing-authorisations/${id}/revoke`, { method: "POST" }),
};
// ---- Kill-chain campaigns and the attack-path view (docs/adr/0027) --------
// Appended as one block to ease merging.

/** The kind of value a fact carries; each has a strict validation pattern. */
export type FactType = "path" | "account" | "task" | "service" | "hostname";

/** A fact a step produces: a name, a type, and the regexp that lifts it out. */
export interface FactSpec {
  name: string;
  type: FactType;
  pattern: string;
}

/** Wires a fact produced earlier into a named input argument of a step's test. */
export interface FactBinding {
  fact: string;
  input: string;
}

export interface CampaignStep {
  test_guid: string;
  tactic: string;
  needs?: FactBinding[];
  produces?: FactSpec[];
}

/** An ordered kill-chain of curated tests, pinned in the catalog. */
export interface Campaign {
  id: string;
  name: string;
  description: string;
  steps: CampaignStep[];
}

/** A compliance control with the techniques it covers (for chain breakers). */
export interface ControlSummary {
  id: string;
  title: string;
  category: string;
  severity: Severity;
  techniques: string[];
  automated: boolean;
}

/** A fact as shown on the attack-path view. */
export interface FactValue {
  name: string;
  type: FactType;
  value: string;
  /** Set when the fact was consumed into this input of the step. */
  input?: string;
}

export interface ChainStepReport {
  index: number;
  test_guid: string;
  test_name: string;
  technique_id: string;
  tactic: string;
  outcome: Outcome;
  after_outcome?: Outcome;
  /** False for a step the chain never reached (an earlier step broke it). */
  reached: boolean;
  consumed: FactValue[];
  produced: FactValue[];
  broke_here: boolean;
  /** Controls whose technique this step uses: the ones that could break it here. */
  credited_controls?: string[];
}

/** The computed attack-path for a campaign run. */
export interface ChainReport {
  campaign_id: string;
  name: string;
  description: string;
  steps: ChainStepReport[];
  /** 1-based step where the chain stopped, or 0 if it ran to the end. */
  broke_at_step: number;
  broke_reason?: string;
  completed: boolean;
}
// ---- Test a baseline (docs/adr/0028-baseline-validation.md) ----------------
// Kept as its own object so the additions stay in one block.

export type BaselineSource = "templates" | "upload";
export type BaselineFormat = "templates" | "cyberditto" | "registry_pol" | "audit_csv";
export type BaselineStatus = "ready" | "pending_approval" | "approved";

/** One typed twin setting (services/lab/protocol Setting). */
export interface BaselineSetting {
  op: string;
  path?: string;
  name?: string;
  type?: string;
  value?: string;
  profile?: string;
  enabled?: boolean;
  default_inbound?: string;
  default_outbound?: string;
  section?: string;
  builtin?: string;
}

export interface BaselineItem {
  setting: BaselineSetting;
  label: string;
  origin: string;
  controls: string[];
}

export interface BaselineSkipped {
  origin: string;
  description: string;
  reason: string;
}

export interface BaselineNote {
  level: "warning" | "info";
  origin: string;
  message: string;
}

export interface Baseline {
  id: string;
  name: string;
  source: BaselineSource;
  format: BaselineFormat;
  filename: string;
  sha256: string;
  status: BaselineStatus;
  description: string;
  items: BaselineItem[];
  not_applied: BaselineSkipped[];
  notes: BaselineNote[];
  created_by: string;
  created_at: string;
  approved_by: string | null;
  approved_at: string | null;
}

export interface BaselineTemplateFix {
  control_id: string;
  title: string;
  category: string;
  severity: Severity;
  summary: string;
  risk?: string;
  settings: number;
  reboot_required: boolean;
}

export interface BaselinePreset {
  id: string;
  name: string;
  description: string;
  control_ids: string[];
}

export interface BaselineTemplates {
  fixes: BaselineTemplateFix[];
  presets: BaselinePreset[];
  limits: { max_upload_bytes: number; max_settings: number };
}

export type BaselineVerdict = "pending" | "go" | "no_go" | "inconclusive";

export interface BaselineProblem {
  kind: "proven_fix_undone" | "check_now_fails" | "attack_worse" | "protection_missing" | "settings_refused";
  severity: "blocker" | "warning";
  title: string;
  detail: string;
  control_id?: string;
  test_guid?: string;
}

export interface BaselineControlDelta {
  control_id: string;
  title: string;
  severity: Severity;
  before: FindingStatus | "";
  after: FindingStatus | "";
  observed_before: string;
  observed_after: string;
  expected: string;
  targeted: boolean;
  effect: "improved" | "weakened" | "changed" | "unchanged";
  proven: boolean;
}

export interface BaselineAttackDelta {
  test_guid: string;
  technique_id: string;
  test_name: string;
  before: Outcome;
  after: Outcome;
  effect: "improved" | "worse" | "same" | "unclear";
  regression: boolean;
  proven_by?: string[] | null;
  proven_outcome?: Outcome | "";
}

export interface BaselineProvenFix {
  control_id: string;
  test_guid: string;
  test_name: string;
  technique_id: string;
  outcome: Outcome;
  run_id: string;
}

export interface BaselineReport {
  verdict: BaselineVerdict;
  summary: string;
  reasons: string[];
  status: Verification["status"];
  detail: string;
  score_before: number | null;
  score_after: number | null;
  settings_planned: number;
  settings_applied: number;
  settings_refused: number;
  refused_errors: string[];
  not_applied: number;
  controls: BaselineControlDelta[];
  attacks: BaselineAttackDelta[];
  problems: BaselineProblem[];
  proven: BaselineProvenFix[];
  regression_tests: string[];
  scenario_ids: string[];
}

export interface BaselineValidation {
  run_id: string;
  baseline_id: string;
  report: BaselineReport;
  created_at: string;
  baseline?: Baseline;
  baseline_name?: string;
  run?: EmulationRun;
}

export const baselinesApi = {
  templates: () => request<BaselineTemplates>("/api/v1/baselines/templates"),

  list: () => request<{ baselines: Baseline[] }>("/api/v1/baselines"),

  get: (id: string) => request<Baseline>(`/api/v1/baselines/${id}`),

  fromTemplates: (name: string, controlIds: string[]) =>
    request<Baseline>("/api/v1/baselines", { method: "POST", body: JSON.stringify({ source: "templates", name, control_ids: controlIds }) }),

  /** The file is sent as base64 in JSON; the server parses it and never runs it. */
  upload: (name: string, filename: string, contentBase64: string) =>
    request<Baseline>("/api/v1/baselines", {
      method: "POST",
      body: JSON.stringify({ source: "upload", name, filename, content_base64: contentBase64 }),
    }),

  approve: (id: string, sha256: string) =>
    request<Baseline>(`/api/v1/baselines/${id}/approve`, { method: "POST", body: JSON.stringify({ sha256 }) }),

  validate: (id: string, body: { twin_id: string; scenario_ids: string[]; authorisation_acknowledged: boolean }) =>
    request<EmulationRun>(`/api/v1/baselines/${id}/validations`, { method: "POST", body: JSON.stringify(body) }),

  listValidations: () => request<{ validations: BaselineValidation[] }>("/api/v1/baselines/validations"),
  /** The attacks a baseline test on this twin always re-runs: those that proved earlier fixes on its machine. */
  regressionPack: (twinId: string) =>
    request<{ twin_id: string; test_guids: string[]; proven: BaselineProvenFix[] }>(`/api/v1/baselines/regression-pack?twin_id=${encodeURIComponent(twinId)}`),

  getValidation: (runId: string) => request<BaselineValidation>(`/api/v1/baselines/validations/${runId}`),
};
