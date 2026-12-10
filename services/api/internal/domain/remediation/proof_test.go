package remediation

import (
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

func TestEvidenceAndOnlyProven(t *testing.T) {
	// CD-AUD-001 (process auditing) fixed and the registry dump it should
	// expose went from missed to logged; CD-LOG-001 fixed but no attack
	// in the run is a PowerShell technique; CD-ASR-001 applied but still
	// failing; CD-UAC-003 has a template but wasn't part of the run.
	v := emulation.Verification{
		Status: emulation.VerifyCompleted,
		Controls: []emulation.ControlChange{
			{ControlID: "CD-AUD-001", Automated: true, Before: "fail", After: "pass"},
			{ControlID: "CD-LOG-001", Automated: true, Before: "fail", After: "pass"},
			{ControlID: "CD-ASR-001", Automated: true, Before: "fail", After: "fail"},
			{ControlID: "CD-UPD-001", Automated: false, Before: "fail", After: "fail"},
		},
		Tests: []emulation.TestChange{
			{TechniqueID: "T1003.002", TestName: "reg save SAM", Before: emulation.OutcomeMissed, After: emulation.OutcomeLogged,
				NowLogged: true, LoggedBy: []string{emulation.LogProcessCreation}},
			{TechniqueID: "T1003.001", TestName: "comsvcs dump", Before: emulation.OutcomeBlocked, After: emulation.OutcomeBlocked},
		},
	}
	techniques := map[string][]string{
		"CD-AUD-001": {"T1059", "T1204"}, // the real mapping: credited through its log
		"CD-LOG-001": {"T1059.001"},
		"CD-ASR-001": {"T1003.001"},
	}
	ev := EvidenceFrom(v, techniques)
	if ev["CD-AUD-001"].Proof != ProofAttack || len(ev["CD-AUD-001"].Attacks) != 1 {
		t.Fatalf("AUD-001 = %+v, want proven by the registry dump", ev["CD-AUD-001"])
	}
	if ev["CD-LOG-001"].Proof != ProofTwin {
		t.Fatalf("LOG-001 = %+v, want confirmed in the twin", ev["CD-LOG-001"])
	}
	if ev["CD-ASR-001"].Proof != ProofNotEffective {
		t.Fatalf("ASR-001 = %+v, want not effective (an unchanged blocked attack proves nothing)", ev["CD-ASR-001"])
	}
	if _, ok := ev["CD-UPD-001"]; ok {
		t.Fatal("manual controls have no fix evidence")
	}

	fail := func(id string) compliance.Finding {
		return compliance.Finding{ControlID: id, Title: id, Status: compliance.StatusFail}
	}
	findings := []compliance.Finding{fail("CD-UAC-003"), fail("CD-LOG-001"), fail("CD-ASR-001"), fail("CD-AUD-001"), fail("CD-UPD-001")}
	verified := &Verified{RunID: "run", TwinID: "twin", At: time.Now(), Controls: ev}

	all := RenderWith(Meta{AssessmentID: "a"}, findings, Options{Verified: verified})
	var order []string
	for _, a := range all.Automated {
		order = append(order, a.ControlID)
	}
	if got := strings.Join(order, ","); got != "CD-AUD-001,CD-LOG-001,CD-UAC-003,CD-ASR-001" {
		t.Fatalf("order = %s, want proven, confirmed, untested, not effective", got)
	}
	if !strings.Contains(all.Script, "proven against an attack in the twin; T1003.002 reg save SAM: missed before, logged after") {
		t.Fatal("script does not carry the proof")
	}

	proven := RenderWith(Meta{AssessmentID: "a"}, findings, Options{Verified: verified, OnlyProven: true})
	if len(proven.Automated) != 2 || len(proven.Skipped) != 2 || len(proven.Manual) != 1 {
		t.Fatalf("only proven: %d automated, %d skipped, %d manual", len(proven.Automated), len(proven.Skipped), len(proven.Manual))
	}
	if !strings.Contains(proven.Script, "Left out because the twin did not confirm them: CD-ASR-001 CD-UAC-003.") {
		t.Fatal("script does not name the skipped fixes")
	}

	none := RenderWith(Meta{AssessmentID: "a"}, findings, Options{})
	if none.Evidence["CD-AUD-001"].Proof != ProofUntested || !strings.Contains(none.Script, "has been tried in a twin yet") {
		t.Fatal("without a run every fix is untested")
	}
}
