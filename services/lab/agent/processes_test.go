package agent

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestTestProcesses(t *testing.T) {
	t0 := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	at := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	const agent = `C:\CyberDitto\agent.exe`
	const cmd = `C:\Windows\System32\cmd.exe`
	const marker = "cdrun-run-12345678-0f8b0d39"

	evs := []ProcessCreation{
		{Time: at(0), PID: "0x10", ParentPID: "0x4", Image: cmd, ParentImage: agent},                                    // the test
		{Time: at(1), PID: "0x11", ParentPID: "0x10", Image: `C:\Windows\System32\reg.exe`, ParentImage: cmd},           // its child
		{Time: at(1), PID: "0x12", ParentPID: "0x11", Image: `C:\Windows\System32\conhost.exe`, ParentImage: `reg.exe`}, // grandchild
		{Time: at(2), PID: "0x20", ParentPID: "0x4", Image: cmd, ParentImage: agent},                                    // the cleanup
		{Time: at(2), PID: "0x21", ParentPID: "0x20", Image: `C:\Windows\System32\reg.exe`, ParentImage: cmd},           // cleanup's child
		{Time: at(3), PID: "0x30", ParentPID: "0x4", Image: `C:\Windows\System32\wevtutil.exe`, ParentImage: agent},     // log read
	}
	if got := TestProcesses(evs, marker); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("without command lines: got %v, want [0 1 2]", got)
	}

	// With command-line auditing the script path decides the root, even if
	// the cleanup's event happens to sort first.
	evs[0].CommandLine = `cmd.exe /c C:\CyberDitto\work\` + marker + `.cmd`
	evs[3].CommandLine = `cmd.exe /c C:\CyberDitto\work\` + marker + `-cleanup.cmd`
	evs[3].Time = at(-1)
	if got := TestProcesses(evs, marker); !reflect.DeepEqual(got, []int{0, 1, 2}) {
		t.Fatalf("with command lines: got %v, want [0 1 2]", got)
	}

	if got := TestProcesses(evs[5:], marker); got != nil {
		t.Fatalf("no interpreter: got %v, want none", got)
	}

	s := evs[1].Summary()
	if !strings.Contains(s, `reg.exe`) || !strings.Contains(s, "started by "+cmd) {
		t.Fatalf("summary %q", s)
	}
}
