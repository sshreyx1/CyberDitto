package agent

import (
	"strings"
	"unicode/utf8"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// keptFields are the EventData values sent with each event, by log, so the
// control plane can replay detection rules on them (docs/adr/0024). Only
// what the rules for that log need: no account names or SIDs.
var keptFields = map[string][]string{
	"Security": {"NewProcessName", "ParentProcessName", "CommandLine", "NewProcessId", "ProcessId"},
	"Microsoft-Windows-PowerShell/Operational":       {"ScriptBlockText", "ScriptBlockId", "Path", "MessageNumber", "MessageTotal"},
	"Microsoft-Windows-Windows Defender/Operational": {"Threat Name", "Path", "Process Name", "Source Name", "Detection Source", "ID", "Action Name", "Severity Name", "Category Name"},
}

// EventFields picks the kept EventData values of one event, each cut to
// protocol.MaxFieldBytes on a UTF-8 boundary. It returns nil when there are
// none.
func EventFields(log string, data map[string]string) map[string]string {
	var out map[string]string
	for _, name := range keptFields[log] {
		v, ok := data[name]
		if !ok || v == "" {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		out[name] = clip(v, protocol.MaxFieldBytes)
	}
	return out
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	s = s[:n]
	// Drop a rune cut in half (at most 3 bytes).
	for i := 0; i < 3 && len(s) > 0 && !utf8.ValidString(s); i++ {
		s = s[:len(s)-1]
	}
	return strings.ToValidUTF8(s, "")
}
