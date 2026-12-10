package agent

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

func TestEventFields(t *testing.T) {
	got := EventFields("Security", map[string]string{
		"NewProcessName": `C:\Windows\System32\reg.exe`, "CommandLine": `reg save HKLM\SAM x`,
		"SubjectUserName": "someone", "TargetUserSid": "S-1-5-18", "ParentProcessName": "",
	})
	if len(got) != 2 || got["NewProcessName"] == "" || got["CommandLine"] == "" {
		t.Fatalf("kept %v", got)
	}
	if _, ok := got["SubjectUserName"]; ok {
		t.Fatal("an account name was forwarded")
	}
	if EventFields("Security", map[string]string{"SubjectUserName": "x"}) != nil {
		t.Fatal("expected nil when nothing is kept")
	}
	if EventFields("Application", map[string]string{"NewProcessName": "x"}) != nil {
		t.Fatal("an unknown log's fields were kept")
	}

	long := strings.Repeat("a", protocol.MaxFieldBytes-1) + "é" + "tail"
	sb := EventFields("Microsoft-Windows-PowerShell/Operational", map[string]string{"ScriptBlockText": long})["ScriptBlockText"]
	if len(sb) > protocol.MaxFieldBytes || !utf8.ValidString(sb) {
		t.Fatalf("clipped to %d bytes, valid=%v", len(sb), utf8.ValidString(sb))
	}

	def := EventFields("Microsoft-Windows-Windows Defender/Operational", map[string]string{"Threat Name": "HackTool:Win32/Mimikatz", "Path": `file:_C:\x`, "Detection User": "u"})
	if def["Threat Name"] == "" || def["Path"] == "" || def["Detection User"] != "" {
		t.Fatalf("defender fields %v", def)
	}
}
