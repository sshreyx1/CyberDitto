package emulation

import (
	"strings"
	"testing"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

var payload = protocol.RunTest{RunID: "exec-1a2b3c4d", TestGUID: "0b5a1c2d-0000-4000-8000-000000000001", TechniqueID: "T1112"}

func TestClassify(t *testing.T) {
	ev := func(id int) []protocol.EventRecord { return []protocol.EventRecord{{EventID: id}} }
	cases := []struct {
		name string
		in   protocol.RunTestResult
		want Outcome
	}{
		{"amsi refusal", protocol.RunTestResult{ExitCode: 1, Stderr: "This script contains malicious content and has been blocked by your antivirus software."}, OutcomeBlocked},
		{"defender action", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: ev(1117)}}, OutcomeBlocked},
		{"asr block", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: ev(1121)}}, OutcomeBlocked},
		{"detected and failed", protocol.RunTestResult{ExitCode: 5, Telemetry: protocol.Telemetry{DefenderEvents: ev(1116)}}, OutcomeBlocked},
		{"detected but completed", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: ev(1116)}}, OutcomeDetected},
		{"asr audit only", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: ev(1122)}}, OutcomeDetected},
		{"asr audit never counts as blocked", protocol.RunTestResult{ExitCode: 5, Telemetry: protocol.Telemetry{DefenderEvents: ev(1122)}}, OutcomeDetected},
		{"asr audit then os denied", protocol.RunTestResult{ExitCode: 1, Stderr: "Access is denied.", Telemetry: protocol.Telemetry{DefenderEvents: ev(1122)}}, OutcomeBlocked},
		{"asr block though the command exited 0", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: ev(1121), ProcessEvents: ev(4688)}}, OutcomeBlocked},
		{"os denied", protocol.RunTestResult{ExitCode: 1, Stderr: "ERROR: Access is denied."}, OutcomeBlocked},
		{"logged by 4104", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{ScriptBlockEvents: ev(4104)}}, OutcomeLogged},
		{"logged by 4688", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{ProcessEvents: ev(4688)}}, OutcomeLogged},
		{"missed", protocol.RunTestResult{ExitCode: 0}, OutcomeMissed},
		{"unreadable logs never become missed", protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{Errors: []string{"Security: access denied"}}}, OutcomeError},
		{"plain failure", protocol.RunTestResult{ExitCode: 2, Stderr: "The term 'Foo' is not recognized"}, OutcomeError},
		{"timeout", protocol.RunTestResult{ExitCode: -1, TimedOut: true}, OutcomeError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, evidence := Classify(payload, tc.in)
			if got.Outcome != tc.want {
				t.Fatalf("outcome = %s (%s), want %s", got.Outcome, got.Reason, tc.want)
			}
			if evidence.Rule == "" || got.Reason == "" {
				t.Fatal("every classification must name its rule and reason")
			}
		})
	}
}

// An earlier test's alert that Defender logs late lands in the next
// test's window. It names the earlier test's script, so it must not count
// (the T1112-after-T1003 case found on the real lab).
func TestClassifyIgnoresAnotherTestsDefenderEvent(t *testing.T) {
	late := protocol.EventRecord{EventID: 1117, Summary: `Name: HackTool:PowerShell/Lsassdump.A Path: file:_C:\CyberDitto\work\cdrun-exec-99999999-c0ffee00.ps1`}
	got, ev := Classify(payload, protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: []protocol.EventRecord{late}, ProcessEvents: []protocol.EventRecord{{EventID: 4688}}}})
	if got.Outcome != OutcomeLogged {
		t.Fatalf("outcome = %s (%s), want logged", got.Outcome, got.Reason)
	}
	if len(ev.DefenderEvents) != 0 || len(ev.ForeignDefenderEvents) != 1 {
		t.Fatalf("own = %d, foreign = %d; want 0 and 1", len(ev.DefenderEvents), len(ev.ForeignDefenderEvents))
	}
	if !strings.Contains(got.Reason, "another test's script") {
		t.Fatalf("reason should say an event was set aside: %s", got.Reason)
	}

	// The same alert naming this test's own script does count.
	mine := late
	mine.Summary = strings.Replace(late.Summary, "cdrun-exec-99999999-c0ffee00", payload.Marker(), 1)
	if got, _ := Classify(payload, protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: []protocol.EventRecord{mine}}}); got.Outcome != OutcomeBlocked {
		t.Fatalf("own alert: outcome = %s, want blocked", got.Outcome)
	}
	// One that names no script at all is kept, rather than risk a false "missed".
	bare := protocol.EventRecord{EventID: 1116, Summary: "Name: Trojan:Win32/Example"}
	if got, _ := Classify(payload, protocol.RunTestResult{ExitCode: 0, Telemetry: protocol.Telemetry{DefenderEvents: []protocol.EventRecord{bare}}}); got.Outcome != OutcomeDetected {
		t.Fatalf("unattributed alert: outcome = %s, want detected", got.Outcome)
	}
}
