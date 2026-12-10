package sigmahq

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma"
)

func byID(t *testing.T, s *Set, id string) *Rule {
	t.Helper()
	for _, r := range s.Rules {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("rule %s is not in the pinned set", id)
	return nil
}

func TestPinnedSetLoadsAndVerifies(t *testing.T) {
	s := Load()
	if s.Err != nil {
		t.Fatal(s.Err)
	}
	if s.Meta.Release != PinnedRelease || s.Meta.Commit != PinnedCommit || s.Meta.License != "DRL-1.1" {
		t.Fatalf("meta %+v", s.Meta)
	}
	if n := len(s.BySource[SourceProcessCreation]); n < 900 {
		t.Errorf("only %d process-creation rules", n)
	}
	if len(s.BySource[SourcePSScript]) < 100 || len(s.BySource[SourceDefender]) < 10 {
		t.Errorf("ps_script %d, windefend %d", len(s.BySource[SourcePSScript]), len(s.BySource[SourceDefender]))
	}
	// Rules the evaluator can't run are counted with a reason, never dropped.
	if len(s.Skipped) == 0 {
		t.Error("expected the base64offset rules to be skipped")
	}
	for _, k := range s.Skipped {
		if k.Reason == "" || k.Source == "" {
			t.Errorf("skipped rule without reason or source: %+v", k)
		}
	}
	for _, r := range s.Rules {
		if r.Author == "" && r.Link == "" {
			t.Errorf("%s has neither author nor link (the licence needs attribution)", r.Path)
		}
		if !strings.HasPrefix(r.Link, "https://github.com/SigmaHQ/sigma/blob/"+PinnedCommit+"/rules/windows/") {
			t.Errorf("%s: link %s", r.Path, r.Link)
		}
	}
}

func TestTamperedOrRepinnedFileFailsClosed(t *testing.T) {
	bad := bytes.Replace(embedded, []byte("Mimikatz"), []byte("Mimikatx"), 1)
	if s := load(bad, RulesSHA256, PinnedCommit); s.Err == nil || len(s.Rules) != 0 {
		t.Fatal("a modified rules file loaded")
	}
	if s := load(embedded, RulesSHA256, strings.Repeat("0", 40)); s.Err == nil || len(s.Rules) != 0 {
		t.Fatal("a file from another commit loaded")
	}
}

// The stored spec of every rule is exactly what reading its verbatim text
// gives: the file can't evaluate something other than the published rule.
func TestStoredSpecMatchesRuleText(t *testing.T) {
	var f File
	if err := json.Unmarshal(embedded, &f); err != nil {
		t.Fatal(err)
	}
	for _, e := range f.Rules {
		meta, spec, err := sigma.Read(e.Text)
		meta.References, meta.FalsePositives = nil, nil // not stored
		if !reflect.DeepEqual(meta, e.Meta) {
			t.Errorf("%s: stored meta differs from the rule text", e.Path)
		}
		if err != nil {
			if e.Spec != nil || e.Skip != SkipReason(err) {
				t.Errorf("%s: read error %v, stored spec %v skip %q", e.Path, err, e.Spec != nil, e.Skip)
			}
			continue
		}
		if e.Spec == nil || !reflect.DeepEqual(spec, *e.Spec) {
			t.Errorf("%s: stored spec differs from the rule text", e.Path)
		}
	}
}

// Real SigmaHQ rules against events shaped like the twin's.
func TestRealRules(t *testing.T) {
	s := Load()
	cases := []struct {
		id, name string
		ev       sigma.Event
		want     bool
	}{
		{"646ea171-dded-4578-8a4d-65e9822892e3", "comsvcs MiniDump of LSASS",
			sigma.Event{"Image": `C:\Windows\System32\rundll32.exe`, "CommandLine": `rundll32.exe C:\windows\System32\comsvcs.dll, MiniDump 624 C:\Windows\Temp\lsass.dmp full`}, true},
		{"646ea171-dded-4578-8a4d-65e9822892e3", "comsvcs without command line",
			sigma.Event{"Image": `C:\Windows\System32\rundll32.exe`}, false},
		{"c248c896-e412-4279-8c15-1c558067b6fa", "whoami /all (windash)",
			sigma.Event{"Image": `C:\Windows\System32\whoami.exe`, "CommandLine": `whoami /all`}, true},
		{"c248c896-e412-4279-8c15-1c558067b6fa", "whoami /priv",
			sigma.Event{"Image": `C:\Windows\System32\whoami.exe`, "CommandLine": `whoami /priv`}, false},
		{"d95de845-b83c-4a9a-8a6a-4fc802ebf6c0", "net localgroup administrators",
			sigma.Event{"Image": `C:\Windows\System32\net.exe`, "CommandLine": `net localgroup administrators`}, true},
		{"d95de845-b83c-4a9a-8a6a-4fc802ebf6c0", "net localgroup administrators /add is filtered",
			sigma.Event{"Image": `C:\Windows\System32\net.exe`, "CommandLine": `net localgroup administrators bob /add`}, false},
		{"ca2092a1-c273-4878-9b4b-0d60115bf5ea", "encoded PowerShell",
			sigma.Event{"Image": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, "CommandLine": `powershell.exe -enc JABzAD0AJwBoAGkAJwA=`}, true},
		{"ca2092a1-c273-4878-9b4b-0d60115bf5ea", "encoded PowerShell, RemoteSigned filter",
			sigma.Event{"Image": `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, "CommandLine": `powershell.exe -ExecutionPolicy remotesigned -enc JABzAD0A`}, false},
		{"189e3b02-82b2-4b90-9662-411eb64486d4", "Invoke-Mimikatz script block",
			sigma.Event{"ScriptBlockText": "Invoke-Mimikatz -Command 'privilege::debug sekurlsa::logonpasswords'"}, true},
		{"189e3b02-82b2-4b90-9662-411eb64486d4", "harmless script block",
			sigma.Event{"ScriptBlockText": "Get-Process | Select-Object Name"}, false},
		{"57b649ef-ff42-4fb0-8bf6-62da243a1708", "Defender 1116",
			sigma.Event{"EventID": "1116"}, true},
		{"57b649ef-ff42-4fb0-8bf6-62da243a1708", "Defender 1122 (ASR audit) is not a threat event",
			sigma.Event{"EventID": "1122"}, false},
	}
	for _, c := range cases {
		r := byID(t, s, c.id)
		if got := r.Match(c.ev); got != c.want {
			t.Errorf("%s (%s): got %v, want %v", c.name, r.Title, got, c.want)
		}
	}
}

// Every loaded rule evaluates without panicking on events with and without
// the fields it names, and on a long script block.
func TestEveryRuleEvaluates(t *testing.T) {
	s := Load()
	evs := []sigma.Event{
		{},
		{"Image": `C:\Windows\System32\cmd.exe`, "ParentImage": `C:\CyberDitto\agent.exe`, "CommandLine": `cmd.exe /c whoami`},
		{"ScriptBlockText": strings.Repeat("Invoke-Expression ", 4000)},
		{"EventID": "1116", "Path": `C:\x`, "ProcessName": `C:\y`},
	}
	for _, r := range s.Rules {
		for _, ev := range evs {
			r.Match(ev)
		}
	}
}
