package agent

import (
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ProcessCreation is one Security 4688 event, from its structured fields.
type ProcessCreation struct {
	Time        time.Time
	PID         string // NewProcessId, e.g. 0x1a2c
	ParentPID   string // ProcessId: the creator
	Image       string // NewProcessName
	ParentImage string // ParentProcessName
	CommandLine string // only when command-line auditing is on
}

// Summary is the readable evidence line kept for the console.
func (p ProcessCreation) Summary() string {
	s := "Process created: " + p.Image
	if p.ParentImage != "" {
		s += " (started by " + p.ParentImage + ")"
	}
	if p.CommandLine != "" {
		s += "; command line: " + p.CommandLine
	}
	if len(s) > 512 {
		s = s[:512]
	}
	return s
}

func base(path string) string {
	return strings.ToLower(filepath.Base(strings.ReplaceAll(path, `\`, "/")))
}

func isInterpreter(path string) bool {
	b := base(path)
	return b == "powershell.exe" || b == "cmd.exe"
}

// TestProcesses picks, from the 4688 events of a test's window, the test's
// own interpreter and every process it started (transitively), returning
// their indexes in time order.
//
// The root is the interpreter whose command line names the test script
// (when Windows records command lines), otherwise the first interpreter
// the agent started in the window: the test runs before its cleanup
// script, and the agent's own log reads (wevtutil) are not interpreters.
// Processes are tied to the root by process id, so the cleanup script and
// anything it starts are never counted as the test.
func TestProcesses(evs []ProcessCreation, marker string) []int {
	order := make([]int, len(evs))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return evs[order[a]].Time.Before(evs[order[b]].Time) })

	marker = strings.ToLower(marker)
	cleanup := marker + "-cleanup"
	root := -1
	for _, i := range order {
		cl := strings.ToLower(evs[i].CommandLine)
		if marker != "" && strings.Contains(cl, marker) && !strings.Contains(cl, cleanup) {
			root = i
			break
		}
	}
	if root < 0 {
		for _, i := range order {
			if base(evs[i].ParentImage) == "agent.exe" && isInterpreter(evs[i].Image) &&
				!strings.Contains(strings.ToLower(evs[i].CommandLine), cleanup) {
				root = i
				break
			}
		}
	}
	if root < 0 {
		return nil
	}
	tree := map[string]bool{strings.ToLower(evs[root].PID): true}
	out := []int{root}
	for _, i := range order {
		if i == root || evs[i].Time.Before(evs[root].Time) {
			continue
		}
		if evs[i].PID != "" && tree[strings.ToLower(evs[i].ParentPID)] {
			tree[strings.ToLower(evs[i].PID)] = true
			out = append(out, i)
		}
	}
	return out
}
