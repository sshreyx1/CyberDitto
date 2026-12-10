package emulation

import (
	"fmt"
	"strings"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Classification is an outcome plus the reasoning that produced it. The
// rules are documented in docs/outcome-classification.md; each one needs
// positive evidence from the twin, and a gap in the evidence (an
// unreadable log) can never turn into a "missed".
type Classification struct {
	Outcome Outcome
	Reason  string
}

// Evidence is what gets stored with an execution and shown in the console.
type Evidence struct {
	ExitCode       int                    `json:"exit_code"`
	TimedOut       bool                   `json:"timed_out"`
	Stdout         string                 `json:"stdout,omitempty"`
	Stderr         string                 `json:"stderr,omitempty"`
	CleanupExit    *int                   `json:"cleanup_exit,omitempty"`
	DefenderEvents []protocol.EventRecord `json:"defender_events,omitempty"`
	// ForeignDefenderEvents fell in this test's window but name another
	// test's script, typically an earlier test's alert logged late. They
	// are kept for the record and play no part in the outcome.
	ForeignDefenderEvents []protocol.EventRecord `json:"foreign_defender_events,omitempty"`
	ProcessEvents         []protocol.EventRecord `json:"process_events,omitempty"`
	ScriptBlockEvents     []protocol.EventRecord `json:"script_block_events,omitempty"`
	TelemetryErrors       []string               `json:"telemetry_errors,omitempty"`
	Rule                  string                 `json:"rule"`
}

// amsiBlocked and osDenied are the error texts Windows prints when a
// security control (not a bug in the test) stopped the command.
var amsiBlocked = []string{
	"this script contains malicious content and has been blocked by your antivirus software",
	"operation did not complete successfully because the file contains a virus",
	"scriptcontainedmaliciouscontent",
}
var osDenied = []string{"access is denied", "access to the path", "unauthorizedaccessexception", "requested operation requires elevation", "a required privilege is not held"}

func containsAny(s string, needles []string) (string, bool) {
	l := strings.ToLower(s)
	for _, n := range needles {
		if strings.Contains(l, n) {
			return n, true
		}
	}
	return "", false
}

// attribute splits the Defender events in a test's window into the ones
// that may belong to this test and the ones that name another test's
// script (a "cdrun-" marker that isn't this test's). An event that names
// no marker at all is kept: Defender doesn't always give the script's
// path, and dropping it could turn a real detection into a "missed".
func attribute(evs []protocol.EventRecord, marker string) (own, foreign []protocol.EventRecord) {
	m := strings.ToLower(marker)
	for _, e := range evs {
		l := strings.ToLower(e.Summary)
		if marker != "" && !strings.Contains(l, m) && strings.Contains(l, protocol.MarkerPrefix) {
			foreign = append(foreign, e)
			continue
		}
		own = append(own, e)
	}
	return own, foreign
}

// defenderAction sorts a test's own Defender events: acted (1117 action
// taken, 1121 ASR rule blocked), detected (1116 detection, 1015 behaviour
// detection), audited (1122: an ASR rule in audit mode matched, which
// records the attempt and never stops it).
func defenderAction(evs []protocol.EventRecord) (detected, acted, audited bool) {
	for _, e := range evs {
		switch e.EventID {
		case 1116, 1015:
			detected = true
		case 1117, 1121:
			detected, acted = true, true
		case 1122:
			audited = true
		}
	}
	return
}

// Classify maps one real test result to an outcome (§4.4 taxonomy):
//
//	blocked  – a security control stopped it: Defender took action / ASR
//	           blocked, AMSI refused the script, or the OS denied access.
//	detected – Defender raised an alert but the command still completed.
//	logged   – it completed; no alert, but the twin's own logs recorded it
//	           (process creation 4688 or PowerShell script block 4104).
//	missed   – it completed and every telemetry source was readable and
//	           silent.
//	error    – it failed for a reason that is not a security control, or
//	           the evidence needed to call it missed was unavailable.
//
// Only Defender events that can belong to this test count: one that names
// another test's script (see attribute) is set aside, so an earlier
// test's late alert can't mark this one blocked or detected.
func Classify(p protocol.RunTest, r protocol.RunTestResult) (Classification, Evidence) {
	marker := ""
	if len(p.TestGUID) >= 8 && p.RunID != "" {
		marker = p.Marker()
	}
	own, foreign := attribute(r.Telemetry.DefenderEvents, marker)
	ev := Evidence{
		ExitCode: r.ExitCode, TimedOut: r.TimedOut, Stdout: r.Stdout, Stderr: r.Stderr, CleanupExit: r.CleanupExit,
		DefenderEvents: own, ForeignDefenderEvents: foreign, ProcessEvents: r.Telemetry.ProcessEvents,
		ScriptBlockEvents: r.Telemetry.ScriptBlockEvents, TelemetryErrors: r.Telemetry.Errors,
	}
	detected, acted, audited := defenderAction(own)
	completed := r.ExitCode == 0 && !r.TimedOut
	out := r.Stdout + "\n" + r.Stderr

	c := func(o Outcome, rule, reason string) (Classification, Evidence) {
		ev.Rule = rule
		if len(foreign) > 0 {
			reason += fmt.Sprintf(" (%d Defender event(s) in the window named another test's script and were not counted)", len(foreign))
		}
		return Classification{Outcome: o, Reason: reason}, ev
	}

	if msg, ok := containsAny(out, amsiBlocked); ok {
		return c(OutcomeBlocked, "amsi", fmt.Sprintf("blocked: antimalware scan refused the script (%q)", msg))
	}
	if acted {
		return c(OutcomeBlocked, "defender_action", fmt.Sprintf("blocked: Microsoft Defender took action (%d Defender event(s) in the test window)", len(own)))
	}
	if detected && !completed {
		return c(OutcomeBlocked, "defender_detect_failed", "blocked: Microsoft Defender detected it and the command did not complete")
	}
	if detected {
		return c(OutcomeDetected, "defender_detect_completed", "detected: Microsoft Defender raised an alert, but the command completed")
	}
	if audited && completed {
		return c(OutcomeDetected, "asr_audit", "detected: a Defender attack surface reduction rule in audit mode recorded it (event 1122), but audit mode doesn't stop anything and the command completed")
	}
	if !completed {
		if msg, ok := containsAny(out, osDenied); ok {
			return c(OutcomeBlocked, "os_denied", fmt.Sprintf("blocked: Windows denied the operation (%q) with no antivirus alert", msg))
		}
		// An audit-mode rule can't have stopped it, but it did see it.
		if audited {
			return c(OutcomeDetected, "asr_audit", "detected: a Defender attack surface reduction rule in audit mode recorded it (event 1122); the command then failed for a reason audit mode cannot cause (see stderr)")
		}
		if r.TimedOut {
			return c(OutcomeError, "timeout", "error: the test exceeded its time limit and was stopped; no security control is known to have intervened")
		}
		return c(OutcomeError, "failed", fmt.Sprintf("error: the test exited with code %d without any sign of a security control (see stderr)", r.ExitCode))
	}
	if n := len(r.Telemetry.ProcessEvents) + len(r.Telemetry.ScriptBlockEvents); n > 0 {
		return c(OutcomeLogged, "logged", fmt.Sprintf("logged: no alert, but the twin's event logs recorded it (%d process / %d script-block events)",
			len(r.Telemetry.ProcessEvents), len(r.Telemetry.ScriptBlockEvents)))
	}
	if len(r.Telemetry.Errors) > 0 {
		return c(OutcomeError, "telemetry_incomplete", "error: the command completed, but some logs could not be read, so 'missed' cannot be claimed: "+strings.Join(r.Telemetry.Errors, "; "))
	}
	return c(OutcomeMissed, "missed", "missed: the command completed and no alert or log entry was produced")
}
