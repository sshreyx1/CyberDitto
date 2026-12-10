package emulation

import (
	"encoding/json"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

// A verification stored before attacks were linked to fixes must still be
// served with fixes as a list (the console crashed on null), linked from
// the control catalog.
func TestBackfillFixesOnOlderRuns(t *testing.T) {
	run := emulation.Run{Verification: &emulation.Verification{
		Status: emulation.VerifyCompleted,
		Controls: []emulation.ControlChange{
			{ControlID: "CD-ASR-001", Automated: true, Before: "fail", After: "pass"},
			{ControlID: "CD-SMB-002", Automated: true, Before: "fail", After: "pass"},
		},
		Tests: []emulation.TestChange{
			{TechniqueID: "T1003.001", TestName: "lsass", Before: emulation.OutcomeMissed, After: emulation.OutcomeBlocked},
			{TechniqueID: "T1112", TestName: "reg", Before: emulation.OutcomeMissed, After: emulation.OutcomeMissed},
		},
	}}
	backfillFixes(&run)
	tests := run.Verification.Tests
	if len(tests[0].Fixes) != 1 || tests[0].Fixes[0] != "CD-ASR-001" {
		t.Fatalf("lsass fixes = %v, want [CD-ASR-001]", tests[0].Fixes)
	}
	b, _ := json.Marshal(tests[1])
	if tests[1].Fixes == nil || !json.Valid(b) || string(b) == "" {
		t.Fatalf("reg fixes = %v", tests[1].Fixes)
	}
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	if _, isList := out["fixes"].([]any); !isList {
		t.Fatalf("fixes serialised as %v, want a list", out["fixes"])
	}
}
