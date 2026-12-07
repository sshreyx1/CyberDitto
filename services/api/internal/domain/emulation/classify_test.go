package emulation

import (
	"testing"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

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
			got, evidence := Classify(tc.in)
			if got.Outcome != tc.want {
				t.Fatalf("outcome = %s (%s), want %s", got.Outcome, got.Reason, tc.want)
			}
			if evidence.Rule == "" || got.Reason == "" {
				t.Fatal("every classification must name its rule and reason")
			}
		})
	}
}
