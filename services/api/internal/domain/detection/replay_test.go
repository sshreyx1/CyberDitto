package detection

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma/sigmahq"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

const (
	sec   = "Security"
	ps    = "Microsoft-Windows-PowerShell/Operational"
	dfndr = "Microsoft-Windows-Windows Defender/Operational"
)

func exec(t *testing.T, outcome emulation.Outcome, ev emulation.Evidence) emulation.Execution {
	t.Helper()
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return emulation.Execution{TestGUID: uuid.NewString(), TechniqueID: "T1003.001", TestName: "x", Outcome: outcome, Evidence: raw, StartedAt: t0}
}

func proc(at int, fields map[string]string) protocol.EventRecord {
	return protocol.EventRecord{Log: sec, EventID: 4688, Time: t0.Add(time.Duration(at) * time.Second), Summary: "Process created: " + fields["NewProcessName"], Fields: fields}
}

func hasRule(x Execution, id string) bool {
	for _, m := range x.Matches {
		if m.ID == id {
			return true
		}
	}
	return false
}

const (
	comsvcsRule = "646ea171-dded-4578-8a4d-65e9822892e3" // Process Memory Dump Via Comsvcs.DLL
	mimikatzPS  = "189e3b02-82b2-4b90-9662-411eb64486d4" // Potential Invoke-Mimikatz PowerShell Script
	defThreat   = "57b649ef-ff42-4fb0-8bf6-62da243a1708" // Windows Defender Threat Detected
)

func TestReplayFindsRulesOnAMissedAttack(t *testing.T) {
	set := sigmahq.Load()
	if set.Err != nil {
		t.Fatal(set.Err)
	}
	x := replayOne(set, 0, exec(t, emulation.OutcomeLogged, emulation.Evidence{
		Rule: "logged",
		ProcessEvents: []protocol.EventRecord{
			proc(0, map[string]string{"NewProcessName": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, "ParentProcessName": `C:\CyberDitto\agent.exe`,
				"CommandLine": `powershell.exe -File C:\CyberDitto\work\cdrun-exec-1-0f8b0d39.ps1`, "NewProcessId": "0x10", "ProcessId": "0x4"}),
			proc(1, map[string]string{"NewProcessName": `C:\Windows\System32\rundll32.exe`, "ParentProcessName": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
				"CommandLine": `rundll32.exe C:\Windows\System32\comsvcs.dll, MiniDump 640 C:\Windows\Temp\lsass.dmp full`, "NewProcessId": "0x11", "ProcessId": "0x10"}),
		},
		ScriptBlockEvents: []protocol.EventRecord{{Log: ps, EventID: 4104, Time: t0, Summary: "Creating Scriptblock text (1 of 1): ...",
			Fields: map[string]string{"ScriptBlockText": "Invoke-Mimikatz -DumpCreds; sekurlsa::logonpasswords"}}},
	}))
	if !x.Ran || !x.CommandLines || x.Truncated {
		t.Fatalf("ran=%v commandLines=%v truncated=%v", x.Ran, x.CommandLines, x.Truncated)
	}
	if !hasRule(x, comsvcsRule) || !hasRule(x, mimikatzPS) {
		t.Fatalf("expected the comsvcs and Invoke-Mimikatz rules, got %v", titles(x))
	}
	for _, m := range x.Matches {
		if m.Author == "" || !strings.Contains(m.Link, sigmahq.PinnedCommit) || !strings.HasPrefix(m.Rule, "title:") {
			t.Fatalf("match without attribution or rule text: %+v", m)
		}
	}
	for i := 1; i < len(x.Matches); i++ {
		if levelRank(x.Matches[i].Level) > levelRank(x.Matches[i-1].Level) {
			t.Fatal("matches not sorted by level")
		}
	}
	if len(x.Gaps) != 0 {
		t.Fatalf("no gaps expected with command lines and script blocks, got %+v", x.Gaps)
	}
	if x.Alert != nil {
		t.Fatal("a logged test has no alert")
	}
}

func TestReplayDerivesParentCommandLine(t *testing.T) {
	evs := mapEvidence(emulation.Evidence{ProcessEvents: []protocol.EventRecord{
		proc(0, map[string]string{"NewProcessName": `C:\a\cmd.exe`, "CommandLine": "cmd /c x", "NewProcessId": "0x10", "ProcessId": "0x4"}),
		proc(1, map[string]string{"NewProcessName": `C:\a\reg.exe`, "CommandLine": "reg query", "NewProcessId": "0x11", "ProcessId": "0X10"}),
	}})
	if evs[1].ev["ParentCommandLine"] != "cmd /c x" || evs[0].ev["ParentCommandLine"] != "" {
		t.Fatalf("parent command lines %q %q", evs[0].ev["ParentCommandLine"], evs[1].ev["ParentCommandLine"])
	}
}

func TestReplaySaysWhatWasMissing(t *testing.T) {
	set := sigmahq.Load()
	// 4688 without command lines (CD-AUD-002 off), no 4104 at all.
	x := replayOne(set, 0, exec(t, emulation.OutcomeLogged, emulation.Evidence{
		Rule: "logged",
		ProcessEvents: []protocol.EventRecord{
			proc(1, map[string]string{"NewProcessName": `C:\Windows\System32\rundll32.exe`, "ParentProcessName": `C:\Windows\System32\cmd.exe`}),
		},
	}))
	if hasRule(x, comsvcsRule) {
		t.Fatal("comsvcs rule fired without a command line")
	}
	var aud2, log1 *Gap
	for i := range x.Gaps {
		switch x.Gaps[i].Control {
		case "CD-AUD-002":
			aud2 = &x.Gaps[i]
		case "CD-LOG-001":
			log1 = &x.Gaps[i]
		}
	}
	if aud2 == nil || aud2.Rules < 500 || !strings.Contains(aud2.Detail, "command line") {
		t.Fatalf("CD-AUD-002 gap %+v", aud2)
	}
	if log1 == nil || log1.Rules != len(set.BySource[sigmahq.SourcePSScript]) {
		t.Fatalf("CD-LOG-001 gap %+v", log1)
	}

	// No 4688 at all, and an unreadable PowerShell log.
	x = replayOne(set, 0, exec(t, emulation.OutcomeError, emulation.Evidence{Rule: "telemetry_incomplete",
		TelemetryErrors: []string{"Microsoft-Windows-PowerShell/Operational: exit status 15007"}}))
	if len(x.Gaps) != 2 || x.Gaps[0].Control != "CD-AUD-001" || !strings.Contains(x.Gaps[1].Detail, "could not be read") {
		t.Fatalf("gaps %+v", x.Gaps)
	}
}

func TestReplayFromAnOlderAgentsSummaries(t *testing.T) {
	set := sigmahq.Load()
	x := replayOne(set, 0, exec(t, emulation.OutcomeLogged, emulation.Evidence{
		Rule: "logged",
		ProcessEvents: []protocol.EventRecord{{Log: sec, EventID: 4688, Time: t0,
			Summary: `Process created: C:\Windows\System32\rundll32.exe (started by C:\Windows\System32\cmd.exe); command line: rundll32.exe C:\Windows\System32\comsvcs.dll, MiniDump 640 C:\Temp\l.dmp full`}},
		ScriptBlockEvents: []protocol.EventRecord{{Log: ps, EventID: 4104, Time: t0,
			Summary: "Creating Scriptblock text (1 of 1):\r\nInvoke-Mimikatz -DumpCreds -DumpCerts\r\n\r\nScriptBlock ID: 7a1b\r\nPath: "}},
	}))
	if !hasRule(x, comsvcsRule) || !hasRule(x, mimikatzPS) {
		t.Fatalf("got %v", titles(x))
	}
	if x.Truncated {
		t.Fatal("short, complete summaries are not truncated")
	}
	long := emulation.Evidence{ScriptBlockEvents: []protocol.EventRecord{{Log: ps, EventID: 4104, Summary: "Creating Scriptblock text (1 of 1):\r\n" + strings.Repeat("x", 600)}}}
	if y := replayOne(set, 0, exec(t, emulation.OutcomeLogged, long)); !y.Truncated {
		t.Fatal("a cut summary must be flagged")
	}
}

func TestTimeToAlert(t *testing.T) {
	set := sigmahq.Load()
	def := func(id, at int) protocol.EventRecord {
		return protocol.EventRecord{Log: dfndr, EventID: id, Time: t0.Add(time.Duration(at) * time.Second), Summary: "Microsoft Defender Antivirus has detected malware"}
	}
	x := replayOne(set, 0, exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "defender_action", DefenderEvents: []protocol.EventRecord{def(1117, 5), def(1116, 3)}}))
	if x.Alert == nil || x.Alert.Source != "defender_av" || x.Alert.EventID != 1116 || x.Alert.Seconds == nil || *x.Alert.Seconds != 3 {
		t.Fatalf("alert %+v", x.Alert)
	}
	if !hasRule(x, defThreat) {
		t.Fatal("the Defender threat rule should fire on 1116")
	}
	x = replayOne(set, 0, exec(t, emulation.OutcomeDetected, emulation.Evidence{Rule: "asr_audit", DefenderEvents: []protocol.EventRecord{def(1122, 0)}}))
	if x.Alert == nil || x.Alert.Source != "asr_audit" || *x.Alert.Seconds != 0 {
		t.Fatalf("asr alert %+v", x.Alert)
	}
	// Half a second before the start marker is rounding, not a negative time.
	early := def(1121, 0)
	early.Time = t0.Add(-500 * time.Millisecond)
	x = replayOne(set, 0, exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "defender_action", DefenderEvents: []protocol.EventRecord{early}}))
	if x.Alert.Seconds == nil || *x.Alert.Seconds != 0 {
		t.Fatalf("early alert %+v", x.Alert)
	}
	// Missing timestamps are said, not guessed.
	untimed := def(1116, 0)
	untimed.Time = time.Time{}
	x = replayOne(set, 0, exec(t, emulation.OutcomeDetected, emulation.Evidence{Rule: "defender_detect_completed", DefenderEvents: []protocol.EventRecord{untimed}}))
	if x.Alert.Seconds != nil || x.Alert.Note == "" {
		t.Fatalf("untimed alert %+v", x.Alert)
	}
	e := exec(t, emulation.OutcomeDetected, emulation.Evidence{Rule: "defender_detect_completed", DefenderEvents: []protocol.EventRecord{def(1116, 2)}})
	e.StartedAt = time.Time{}
	if x = replayOne(set, 0, e); x.Alert.Seconds != nil || !strings.Contains(x.Alert.Note, "start time") {
		t.Fatalf("no start marker %+v", x.Alert)
	}
	for _, rule := range []string{"amsi", "os_denied"} {
		x = replayOne(set, 0, exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: rule}))
		if x.Alert == nil || x.Alert.Seconds != nil || x.Alert.Note == "" {
			t.Fatalf("%s alert %+v", rule, x.Alert)
		}
	}
	if x = replayOne(set, 0, exec(t, emulation.OutcomeMissed, emulation.Evidence{Rule: "missed"})); x.Alert != nil {
		t.Fatal("a missed test has no alert")
	}
}

func TestReplayRunSummaries(t *testing.T) {
	set := sigmahq.Load()
	def := func(id, at int) protocol.EventRecord {
		return protocol.EventRecord{Log: dfndr, EventID: id, Time: t0.Add(time.Duration(at) * time.Second)}
	}
	run := emulation.Run{ID: uuid.New(), Executions: []emulation.Execution{
		exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "defender_action", DefenderEvents: []protocol.EventRecord{def(1117, 2)}}),
		exec(t, emulation.OutcomeDetected, emulation.Evidence{Rule: "defender_detect_completed", DefenderEvents: []protocol.EventRecord{def(1116, 6)}}),
		exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "defender_action", DefenderEvents: []protocol.EventRecord{def(1121, 4)}}),
		exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "amsi"}),
		exec(t, emulation.OutcomeMissed, emulation.Evidence{Rule: "missed"}),
		{TestGUID: "g", Outcome: emulation.OutcomeNotExecuted}, // fake provider: nothing ran
	}}
	after := exec(t, emulation.OutcomeBlocked, emulation.Evidence{Rule: "defender_action", DefenderEvents: []protocol.EventRecord{def(1117, 1)}})
	after.Phase = emulation.PhaseAfter
	run.Executions = append(run.Executions, after)

	rep := Replay(set, run)
	if len(rep.Executions) != 7 || rep.Executions[5].Ran {
		t.Fatalf("executions %d, not-executed ran=%v", len(rep.Executions), rep.Executions[5].Ran)
	}
	if len(rep.Summaries) != 2 || rep.Summaries[0].Phase != emulation.PhaseBefore || rep.Summaries[1].Phase != emulation.PhaseAfter {
		t.Fatalf("summaries %+v", rep.Summaries)
	}
	b := rep.Summaries[0]
	if b.Ran != 5 || b.Alerted != 4 || b.Timed != 3 || b.MedianSeconds == nil || *b.MedianSeconds != 4 || b.Unalerted != 1 {
		t.Fatalf("before summary %+v", b)
	}
	if len(b.CaughtBy) != 3 || b.CaughtBy[0].Source != "defender_av" || b.CaughtBy[0].Tests != 2 {
		t.Fatalf("caught by %+v", b.CaughtBy)
	}
	if a := rep.Summaries[1]; a.Ran != 1 || *a.MedianSeconds != 1 {
		t.Fatalf("after summary %+v", a)
	}
	if rep.RuleSet.Loaded == 0 || rep.RuleSet.Skipped == 0 || rep.RuleSet.NeedSysmon == 0 || rep.RuleSet.License != "DRL-1.1" {
		t.Fatalf("rule set %+v", rep.RuleSet)
	}
}

func TestReplayWithABrokenRuleSetSaysSo(t *testing.T) {
	bad := &sigmahq.Set{BySource: map[string][]*sigmahq.Rule{}, Err: errBroken{}}
	rep := Replay(bad, emulation.Run{ID: uuid.New(), Executions: []emulation.Execution{exec(t, emulation.OutcomeMissed, emulation.Evidence{Rule: "missed"})}})
	if rep.RuleSet.Error == "" || len(rep.Executions[0].Matches) != 0 || len(rep.Executions[0].Gaps) != 0 {
		t.Fatalf("report %+v", rep)
	}
}

type errBroken struct{}

func (errBroken) Error() string { return "broken" }

func titles(x Execution) []string {
	var out []string
	for _, m := range x.Matches {
		out = append(out, m.Title)
	}
	return out
}
