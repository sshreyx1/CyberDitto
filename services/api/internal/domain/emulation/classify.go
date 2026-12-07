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
	ExitCode          int                    `json:"exit_code"`
	TimedOut          bool                   `json:"timed_out"`
	Stdout            string                 `json:"stdout,omitempty"`
	Stderr            string                 `json:"stderr,omitempty"`
	CleanupExit       *int                   `json:"cleanup_exit,omitempty"`
	DefenderEvents    []protocol.EventRecord `json:"defender_events,omitempty"`
	ProcessEvents     []protocol.EventRecord `json:"process_events,omitempty"`
	ScriptBlockEvents []protocol.EventRecord `json:"script_block_events,omitempty"`
	TelemetryErrors   []string               `json:"telemetry_errors,omitempty"`
	Rule              string                 `json:"rule"`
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

func defenderAction(evs []protocol.EventRecord) (detected, acted bool) {
	for _, e := range evs {
		switch e.EventID {
		case 1116, 1015:
			detected = true
		case 1117, 1121:
			detected, acted = true, true
		case 1122: // ASR audit mode: seen, not stopped
			detected = true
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
func Classify(r protocol.RunTestResult) (Classification, Evidence) {
	ev := Evidence{
		ExitCode: r.ExitCode, TimedOut: r.TimedOut, Stdout: r.Stdout, Stderr: r.Stderr, CleanupExit: r.CleanupExit,
		DefenderEvents: r.Telemetry.DefenderEvents, ProcessEvents: r.Telemetry.ProcessEvents,
		ScriptBlockEvents: r.Telemetry.ScriptBlockEvents, TelemetryErrors: r.Telemetry.Errors,
	}
	detected, acted := defenderAction(r.Telemetry.DefenderEvents)
	completed := r.ExitCode == 0 && !r.TimedOut
	out := r.Stdout + "\n" + r.Stderr

	c := func(o Outcome, rule, reason string) (Classification, Evidence) {
		ev.Rule = rule
		return Classification{Outcome: o, Reason: reason}, ev
	}

	if msg, ok := containsAny(out, amsiBlocked); ok {
		return c(OutcomeBlocked, "amsi", fmt.Sprintf("blocked: antimalware scan refused the script (%q)", msg))
	}
	if acted {
		return c(OutcomeBlocked, "defender_action", fmt.Sprintf("blocked: Microsoft Defender took action (%d Defender event(s) in the test window)", len(r.Telemetry.DefenderEvents)))
	}
	if detected && !completed {
		return c(OutcomeBlocked, "defender_detect_failed", "blocked: Microsoft Defender detected it and the command did not complete")
	}
	if detected {
		return c(OutcomeDetected, "defender_detect_completed", "detected: Microsoft Defender raised an alert, but the command completed")
	}
	if !completed {
		if msg, ok := containsAny(out, osDenied); ok {
			return c(OutcomeBlocked, "os_denied", fmt.Sprintf("blocked: Windows denied the operation (%q) with no antivirus alert", msg))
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
