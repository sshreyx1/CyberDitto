import type { Outcome, Verification, VerifiedTest } from "@/lib/api";
import { formatScore, plural } from "@/lib/format";

/** How one attack's result changed between the two passes. */
export type TestChangeKind = "stopped" | "caught" | "now_logged" | "still_through" | "already_stopped" | "worse" | "no_result";

const GOT_THROUGH: Outcome[] = ["missed", "logged"];
const STOPPED: Outcome[] = ["blocked", "detected"];

export function changeKind(t: VerifiedTest): TestChangeKind {
  if (t.regressed) return "worse";
  if (t.improved) return t.after === "blocked" ? "stopped" : "caught";
  if (t.now_logged || (t.before === "missed" && t.after === "logged")) return "now_logged";
  if (GOT_THROUGH.includes(t.before) && GOT_THROUGH.includes(t.after)) return "still_through";
  if (STOPPED.includes(t.before) && STOPPED.includes(t.after)) return "already_stopped";
  return "no_result";
}

export const CHANGE_LABEL: Record<TestChangeKind, string> = {
  stopped: "Now blocked",
  caught: "Now detected",
  now_logged: "Now logged",
  still_through: "Still gets through",
  already_stopped: "Already stopped",
  worse: "Worse after the fixes",
  no_result: "No comparable result",
};

export interface VerificationSummary {
  fixedSettings: number;
  failingSettings: number;
  automatedSettings: number;
  scoreBefore: number | null;
  scoreAfter: number | null;
  counts: Record<TestChangeKind, number>;
  /** Attacks that got through on the first pass. */
  gotThrough: number;
  /** Attacks that got through before, with no applied fix targeting them. */
  untargeted: VerifiedTest[];
  /** One plain sentence on the attacks, never mixing in the score. */
  attackSentence: string;
  settingsSentence: string;
}

export function summarize(v: Verification): VerificationSummary {
  const counts: Record<TestChangeKind, number> = {
    stopped: 0,
    caught: 0,
    now_logged: 0,
    still_through: 0,
    already_stopped: 0,
    worse: 0,
    no_result: 0,
  };
  v.tests.forEach((t) => counts[changeKind(t)]++);
  const gotThrough = v.tests.filter((t) => GOT_THROUGH.includes(t.before)).length;
  // fixes is null or absent on runs recorded before fixes were linked.
  const untargeted = v.tests.filter((t) => GOT_THROUGH.includes(t.before) && Array.isArray(t.fixes) && t.fixes.length === 0);
  const fixedSettings = v.controls.filter((c) => c.before === "fail" && c.after === "pass").length;

  const better = counts.stopped + counts.caught;
  let attackSentence: string;
  if (v.tests.length === 0) attackSentence = "No attacks were compared.";
  else if (gotThrough === 0) attackSentence = `Every attack was already stopped before the fixes (${plural(v.tests.length, "attack")}).`;
  else {
    const parts = [
      counts.stopped > 0 && `${counts.stopped} now blocked`,
      counts.caught > 0 && `${counts.caught} now detected`,
      counts.now_logged > 0 && `${counts.now_logged} now logged`,
      counts.still_through > 0 && `${counts.still_through} still get through`,
    ].filter(Boolean);
    attackSentence = `Of ${plural(gotThrough, "attack")} that got through before: ${parts.join(", ")}.`;
    if (better === 0 && counts.now_logged === 0) attackSentence += " The fixes didn't change how these attacks end.";
  }
  const settingsSentence = `${fixedSettings} of ${plural(v.controls.length, "failing setting")} fixed in the twin (score ${formatScore(v.score_before)} → ${formatScore(v.score_after)}).`;

  return {
    fixedSettings,
    failingSettings: v.controls.length,
    automatedSettings: v.controls.filter((c) => c.automated).length,
    scoreBefore: v.score_before,
    scoreAfter: v.score_after,
    counts,
    gotThrough,
    untargeted,
    attackSentence,
    settingsSentence,
  };
}
