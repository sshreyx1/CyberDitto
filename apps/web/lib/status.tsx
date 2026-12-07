// One place that maps every status-like enum from the API to a label, a
// colour tone and an icon. Colour is never the only signal: each value has
// a distinct icon shape and a text label (MASTER_PLAN §8.1, WCAG 1.4.1).
import type { ReactNode } from "react";
import {
  CircleCheck,
  CircleDashed,
  CircleMinus,
  CircleQuestionMark,
  CircleSlash,
  CircleX,
  LoaderCircle,
  OctagonAlert,
  Radar,
  ScrollText,
  ShieldCheck,
  ShieldX,
  SignalHigh,
  SignalLow,
  SignalMedium,
} from "lucide-react";
import { StatusPill, type BadgeTone } from "@cyberditto/ui";
import type { FindingStatus, Outcome, RunStatus, Severity, TwinState } from "@/lib/api";

export interface StatusMeta {
  label: string;
  tone: BadgeTone;
  icon: ReactNode;
  description?: string;
}

export const OUTCOME: Record<Outcome, StatusMeta> = {
  blocked: { label: "Blocked", tone: "blocked", icon: <ShieldCheck />, description: "Prevented by a control on the twin." },
  detected: { label: "Detected", tone: "detected", icon: <Radar />, description: "Ran, and raised an alert." },
  logged: { label: "Logged", tone: "logged", icon: <ScrollText />, description: "Ran, left telemetry, but no alert." },
  missed: { label: "Missed", tone: "missed", icon: <ShieldX />, description: "Ran with no prevention and no telemetry." },
  not_executed: {
    label: "Not executed",
    tone: "neutral",
    icon: <CircleDashed />,
    description: "Recorded but not run (e.g. the fake lab provider has no VM).",
  },
  error: { label: "Error", tone: "danger", icon: <OctagonAlert />, description: "The test failed to run." },
  skipped: { label: "Skipped", tone: "outline", icon: <CircleSlash />, description: "Skipped by the runner." },
};

/** Best-to-worst defensive outcome, for "best known outcome" roll-ups. */
export const OUTCOME_RANK: Outcome[] = ["blocked", "detected", "logged", "missed", "error", "skipped", "not_executed"];

export const FINDING_STATUS: Record<FindingStatus, StatusMeta> = {
  fail: { label: "Failed", tone: "missed", icon: <CircleX /> },
  unknown: { label: "Unknown", tone: "logged", icon: <CircleQuestionMark /> },
  pass: { label: "Passed", tone: "blocked", icon: <CircleCheck /> },
  not_applicable: { label: "Not applicable", tone: "outline", icon: <CircleMinus /> },
};

export const SEVERITY: Record<Severity, StatusMeta> = {
  high: { label: "High", tone: "missed", icon: <SignalHigh /> },
  medium: { label: "Medium", tone: "logged", icon: <SignalMedium /> },
  low: { label: "Low", tone: "neutral", icon: <SignalLow /> },
};

export const RUN_STATUS: Record<RunStatus, StatusMeta> = {
  running: { label: "Running", tone: "detected", icon: <LoaderCircle className="animate-spin" /> },
  completed: { label: "Completed", tone: "blocked", icon: <CircleCheck /> },
  aborted: { label: "Aborted", tone: "logged", icon: <CircleSlash /> },
  failed: { label: "Failed", tone: "danger", icon: <CircleX /> },
  preflight_failed: { label: "Preflight refused", tone: "danger", icon: <OctagonAlert /> },
};

const BUILDING: StatusMeta = { label: "", tone: "accent", icon: <LoaderCircle className="animate-spin" /> };

export const TWIN_STATE: Record<TwinState, StatusMeta> = {
  requested: { ...BUILDING, label: "Requested" },
  imaging: { ...BUILDING, label: "Imaging" },
  provisioning: { ...BUILDING, label: "Provisioning" },
  applying: { ...BUILDING, label: "Applying config" },
  verifying: { ...BUILDING, label: "Verifying" },
  ready: { label: "Ready", tone: "blocked", icon: <CircleCheck /> },
  running: { label: "Running", tone: "detected", icon: <CircleDashed /> },
  stopped: { label: "Stopped", tone: "neutral", icon: <CircleMinus /> },
  failed: { label: "Failed", tone: "danger", icon: <CircleX /> },
  destroyed: { label: "Destroyed", tone: "outline", icon: <CircleSlash /> },
};

export const TWIN_BUILD_STATES: readonly TwinState[] = ["requested", "imaging", "provisioning", "applying", "verifying"];

function Pill({ meta, bare, size }: { meta: StatusMeta; bare?: boolean; size?: "sm" | "md" }) {
  return <StatusPill tone={meta.tone} icon={meta.icon} label={meta.label} bare={bare} title={meta.description} className={size === "sm" ? "h-[18px] text-2xs" : undefined} />;
}

export function OutcomePill({ outcome, bare }: { outcome: Outcome; bare?: boolean }) {
  return <Pill meta={OUTCOME[outcome]} bare={bare} />;
}

export function FindingStatusPill({ status, bare }: { status: FindingStatus; bare?: boolean }) {
  return <Pill meta={FINDING_STATUS[status]} bare={bare} />;
}

export function SeverityLabel({ severity }: { severity: Severity }) {
  return <Pill meta={SEVERITY[severity]} bare />;
}

export function RunStatusPill({ status }: { status: RunStatus }) {
  return <Pill meta={RUN_STATUS[status]} />;
}

export function TwinStatePill({ state }: { state: TwinState }) {
  return <Pill meta={TWIN_STATE[state]} />;
}
