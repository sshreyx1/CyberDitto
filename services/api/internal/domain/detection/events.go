// Package detection replays pinned SigmaHQ rules on the events a twin
// recorded for each test, and measures how long the twin took to raise an
// alert (docs/adr/0024). Everything is computed from an execution's stored
// evidence; nothing here talks to the twin.
package detection

import (
	"strconv"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma/sigmahq"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// summaryLimit is where the agent cuts an event's rendered message; a
// summary this long may have lost its tail.
const summaryLimit = 512

// mapped is one evidence event as a Sigma event.
type mapped struct {
	source string
	rec    protocol.EventRecord
	ev     sigma.Event
	// fromSummary: rebuilt from the rendered summary (an older agent sent
	// no fields), so values may be cut short.
	fromSummary bool
}

// The fields 4688 can give a process-creation rule. Anything else a rule
// asks for (OriginalFileName, Hashes, User, IntegrityLevel, ...) is only
// recorded by Sysmon.
var processFields = []string{"Image", "ParentImage", "CommandLine", "ParentCommandLine", "ProcessId", "ParentProcessId"}

func mapEvidence(ev emulation.Evidence) []mapped {
	var out []mapped
	procs := make([]mapped, 0, len(ev.ProcessEvents))
	for _, r := range ev.ProcessEvents {
		procs = append(procs, mapProcess(r))
	}
	// ParentCommandLine: the parent's own 4688, when it is in the window.
	byPID := map[string]string{}
	for _, m := range procs {
		if pid := strings.ToLower(m.ev["ProcessId"]); pid != "" && m.ev["CommandLine"] != "" {
			byPID[pid] = m.ev["CommandLine"]
		}
	}
	for _, m := range procs {
		if cl, ok := byPID[strings.ToLower(m.ev["ParentProcessId"])]; ok && m.ev["ParentProcessId"] != "" {
			m.ev["ParentCommandLine"] = cl
		}
		out = append(out, m)
	}
	for _, r := range ev.ScriptBlockEvents {
		out = append(out, mapScriptBlock(r))
	}
	for _, r := range ev.DefenderEvents {
		out = append(out, mapDefender(r))
	}
	return out
}

func put(e sigma.Event, k, v string) {
	if v = strings.TrimSpace(v); v != "" {
		e[k] = v
	}
}

func mapProcess(r protocol.EventRecord) mapped {
	e := sigma.Event{"EventID": "4688"}
	if len(r.Fields) > 0 {
		put(e, "Image", r.Fields["NewProcessName"])
		put(e, "ParentImage", r.Fields["ParentProcessName"])
		put(e, "CommandLine", r.Fields["CommandLine"])
		put(e, "ProcessId", r.Fields["NewProcessId"])
		put(e, "ParentProcessId", r.Fields["ProcessId"])
		return mapped{source: sigmahq.SourceProcessCreation, rec: r, ev: e}
	}
	// The agent's summary: "Process created: <image> (started by
	// <parent>); command line: <command line>".
	s := strings.TrimPrefix(r.Summary, "Process created: ")
	head, cl, hasCL := strings.Cut(s, "; command line: ")
	if hasCL {
		put(e, "CommandLine", cl)
	}
	img, parent, hasParent := strings.Cut(head, " (started by ")
	if hasParent {
		parent = strings.TrimSuffix(parent, ")")
		put(e, "ParentImage", parent)
	}
	put(e, "Image", img)
	return mapped{source: sigmahq.SourceProcessCreation, rec: r, ev: e, fromSummary: len(r.Summary) >= summaryLimit}
}

func mapScriptBlock(r protocol.EventRecord) mapped {
	e := sigma.Event{"EventID": "4104"}
	if len(r.Fields) > 0 {
		put(e, "ScriptBlockText", r.Fields["ScriptBlockText"])
		put(e, "Path", r.Fields["Path"])
		put(e, "ScriptBlockId", r.Fields["ScriptBlockId"])
		return mapped{source: sigmahq.SourcePSScript, rec: r, ev: e}
	}
	// The rendered 4104 message: "Creating Scriptblock text (1 of 1):
	// <text> ScriptBlock ID: <guid> Path: <path>".
	s := r.Summary
	if _, rest, ok := strings.Cut(s, "):"); ok && strings.HasPrefix(s, "Creating Scriptblock text") {
		s = rest
	}
	text, tail, complete := strings.Cut(s, "ScriptBlock ID:")
	put(e, "ScriptBlockText", text)
	if complete {
		id, path, _ := strings.Cut(tail, "Path:")
		put(e, "ScriptBlockId", id)
		put(e, "Path", path)
	}
	return mapped{source: sigmahq.SourcePSScript, rec: r, ev: e, fromSummary: !complete || len(r.Summary) >= summaryLimit}
}

// defenderFields: Defender's EventData names, and the Sigma names (the same
// with spaces removed).
var defenderFields = map[string]string{
	"Threat Name": "ThreatName", "Path": "Path", "Process Name": "ProcessName", "Source Name": "SourceName",
	"Detection Source": "DetectionSource", "ID": "ID", "Action Name": "ActionName",
	"Severity Name": "SeverityName", "Category Name": "CategoryName",
}

func mapDefender(r protocol.EventRecord) mapped {
	e := sigma.Event{"EventID": strconv.Itoa(r.EventID)}
	if len(r.Fields) > 0 {
		for from, to := range defenderFields {
			put(e, to, r.Fields[from])
		}
		return mapped{source: sigmahq.SourceDefender, rec: r, ev: e}
	}
	// The rendered message lists "\tName: ...", "\tPath: ...", "\tProcess
	// Name: ..." one per line.
	for _, line := range strings.Split(r.Summary, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok {
			continue
		}
		switch k {
		case "Name":
			put(e, "ThreatName", v)
		case "Path":
			put(e, "Path", v)
		case "Process Name":
			put(e, "ProcessName", v)
		}
	}
	return mapped{source: sigmahq.SourceDefender, rec: r, ev: e, fromSummary: true}
}
