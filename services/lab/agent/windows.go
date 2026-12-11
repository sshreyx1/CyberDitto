package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Windows is the real System, used inside the twin. Every external program
// is invoked by absolute path with an argument vector (never a shell
// string built from job data, MASTER_PLAN §0.4.6); the only script bodies
// executed are verified catalog tests, written to files.
type Windows struct{}

const sys32 = `C:\Windows\System32\`

var (
	powershellExe = sys32 + `WindowsPowerShell\v1.0\powershell.exe`
	cmdExe        = sys32 + `cmd.exe`
	regExe        = sys32 + `reg.exe`
	wevtutilExe   = sys32 + `wevtutil.exe`
	taskkillExe   = sys32 + `taskkill.exe`
	shutdownExe   = sys32 + `shutdown.exe`
)

func (Windows) Info(ctx context.Context) map[string]string {
	host, _ := os.Hostname()
	info := map[string]string{"hostname": host, "agent_version": Version}
	out, err := exec.CommandContext(ctx, regExe, "query", `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion`, "/v", "CurrentBuild").Output()
	if err == nil {
		if f := strings.Fields(string(out)); len(f) > 0 {
			info["os_build"] = f[len(f)-1]
		}
	}
	if b, err := os.ReadFile(`C:\CyberDitto\provisioned.txt`); err == nil {
		info["provisioned_at"] = strings.TrimSpace(string(b))
	}
	return info
}

func (Windows) Collect(ctx context.Context, collectorPath string) (json.RawMessage, error) {
	if collectorPath == "" {
		collectorPath = `C:\CyberDitto\collector.exe`
	}
	out := filepath.Join(os.TempDir(), "cyberditto-twin-snapshot.json")
	defer os.Remove(out)
	cmd := exec.CommandContext(ctx, collectorPath, "--consent", "--output", out, "--budget", CollectBudget(ctx, time.Now()).String())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("collector: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	if !json.Valid(data) {
		return nil, errors.New("collector produced invalid JSON")
	}
	return data, nil
}

func (Windows) Apply(ctx context.Context, s protocol.Setting) error {
	switch s.Op {
	case protocol.OpRegistrySet, protocol.OpRegistryDelete, protocol.OpRegistryKey, protocol.OpRegistryKeyDelete:
		return applyRegistry(ctx, s)
	case protocol.OpAuditPolicy:
		return applyAudit(ctx, s)
	case protocol.OpServiceStart:
		return applyServiceStart(ctx, s)
	case "firewall_profile":
		// Every token below comes from a closed enum validated by the
		// protocol package; nothing free-form reaches the command line.
		args := []string{"Set-NetFirewallProfile", "-Profile", s.Profile}
		if s.Enabled != nil {
			args = append(args, "-Enabled", map[bool]string{true: "True", false: "False"}[*s.Enabled])
		}
		if s.DefaultInbound != "" {
			args = append(args, "-DefaultInboundAction", s.DefaultInbound)
		}
		if s.DefaultOutbound != "" {
			args = append(args, "-DefaultOutboundAction", s.DefaultOutbound)
		}
		return run(ctx, powershellExe, "-NoProfile", "-NonInteractive", "-Command", strings.Join(args, " "))
	case "defender_pref":
		sw, ok := protocol.AllowedDefenderPrefs[s.Name]
		if !ok {
			return fmt.Errorf("defender preference %q not allowed", s.Name)
		}
		// Every allowed preference is a Disable* switch, so it inverts.
		disable := "$true"
		if s.Value == "true" {
			disable = "$false"
		}
		return run(ctx, powershellExe, "-NoProfile", "-NonInteractive", "-Command", fmt.Sprintf("Set-MpPreference -%s %s", sw, disable))
	}
	return fmt.Errorf("op %q not supported", s.Op)
}

func run(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if len(msg) > 400 {
			msg = msg[:400]
		}
		return fmt.Errorf("%s: %v: %s", filepath.Base(name), err, msg)
	}
	return nil
}

func (Windows) WriteScript(path, executor, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	body = strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")
	var data []byte
	if executor == "powershell" {
		data = append([]byte{0xEF, 0xBB, 0xBF}, body...) // UTF-8 BOM so PowerShell 5.1 reads it as UTF-8
	} else {
		data = []byte(body + "\r\n")
	}
	return os.WriteFile(path, data, 0o600)
}

func (Windows) RemoveFile(path string) { _ = os.Remove(path) }

func (Windows) Exec(ctx context.Context, executor, script string, timeout time.Duration) (int, string, string, bool, error) {
	var cmd *exec.Cmd
	if executor == "powershell" {
		cmd = exec.Command(powershellExe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script)
	} else {
		cmd = exec.Command(cmdExe, "/c", script)
	}
	cmd.Dir = filepath.Dir(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &limitWriter{w: &stdout}, &limitWriter{w: &stderr}
	if err := cmd.Start(); err != nil {
		return -1, "", "", false, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	timedOut := false
	select {
	case <-done:
	case <-timer.C:
		timedOut = true
	case <-ctx.Done():
		timedOut = true
	}
	if timedOut {
		// Kill the whole tree: atomics often spawn children.
		_ = exec.Command(taskkillExe, "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		<-done
	}
	exit := -1
	if cmd.ProcessState != nil {
		exit = cmd.ProcessState.ExitCode()
	}
	return exit, stdout.String(), stderr.String(), timedOut, nil
}

type limitWriter struct{ w *bytes.Buffer }

func (l *limitWriter) Write(p []byte) (int, error) {
	if room := protocol.MaxOutput + 1 - l.w.Len(); room > 0 {
		if len(p) > room {
			l.w.Write(p[:room])
		} else {
			l.w.Write(p)
		}
	}
	return len(p), nil
}

// ---- telemetry ---------------------------------------------------------

type renderedEvents struct {
	Events []struct {
		System struct {
			EventID     int `xml:"EventID"`
			TimeCreated struct {
				SystemTime string `xml:"SystemTime,attr"`
			} `xml:"TimeCreated"`
		} `xml:"System"`
		Data []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
		} `xml:"EventData>Data"`
		Message string `xml:"RenderingInfo>Message"`
	} `xml:"Event"`
}

func queryLog(ctx context.Context, log string, ids []int, start, end time.Time) ([]protocol.EventRecord, error) {
	evs, err := queryEvents(ctx, log, ids, start, end)
	recs := make([]protocol.EventRecord, 0, len(evs))
	for _, e := range evs {
		recs = append(recs, e.rec)
	}
	return recs, err
}

type loggedEvent struct {
	rec  protocol.EventRecord
	data map[string]string
}

func queryEvents(ctx context.Context, log string, ids []int, start, end time.Time) ([]loggedEvent, error) {
	var idExpr []string
	for _, id := range ids {
		idExpr = append(idExpr, "EventID="+strconv.Itoa(id))
	}
	const f = "2006-01-02T15:04:05.000Z"
	q := fmt.Sprintf("*[System[(%s) and TimeCreated[@SystemTime>='%s' and @SystemTime<='%s']]]",
		strings.Join(idExpr, " or "), start.UTC().Format(f), end.UTC().Format(f))
	out, err := exec.CommandContext(ctx, wevtutilExe, "qe", log, "/q:"+q, "/f:RenderedXml", "/e:Events", "/c:200").Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %v", log, err)
	}
	var evs renderedEvents
	if err := xml.Unmarshal(out, &evs); err != nil {
		return nil, fmt.Errorf("%s: parse: %v", log, err)
	}
	var recs []loggedEvent
	for _, e := range evs.Events {
		t, _ := time.Parse(time.RFC3339Nano, e.System.TimeCreated.SystemTime)
		msg := strings.TrimSpace(e.Message)
		// Defender's message names the file (Path:) after a long help
		// link, so keep more of it: the classifier ties a detection to
		// its test by the script path.
		limit := 512
		if strings.Contains(log, "Defender") {
			limit = 2048
		}
		if len(msg) > limit {
			msg = msg[:limit]
		}
		data := map[string]string{}
		for _, d := range e.Data {
			data[d.Name] = strings.TrimSpace(d.Value)
		}
		rec := protocol.EventRecord{Log: log, EventID: e.System.EventID, Time: t, Summary: msg, Fields: EventFields(log, data)}
		recs = append(recs, loggedEvent{rec: rec, data: data})
	}
	return recs, nil
}

func (Windows) Telemetry(ctx context.Context, start, end time.Time, marker string) protocol.Telemetry {
	t := protocol.Telemetry{WindowStart: start, WindowEnd: end}
	if recs, err := queryLog(ctx, "Microsoft-Windows-Windows Defender/Operational", []int{1015, 1116, 1117, 1121, 1122}, start, end); err != nil {
		t.Errors = append(t.Errors, err.Error())
	} else {
		t.DefenderEvents = recs
	}
	if evs, err := queryEvents(ctx, "Security", []int{4688}, start, end); err != nil {
		t.Errors = append(t.Errors, err.Error())
	} else {
		procs := make([]ProcessCreation, 0, len(evs))
		for _, e := range evs {
			procs = append(procs, ProcessCreation{
				Time: e.rec.Time, PID: e.data["NewProcessId"], ParentPID: e.data["ProcessId"],
				Image: e.data["NewProcessName"], ParentImage: e.data["ParentProcessName"], CommandLine: e.data["CommandLine"],
			})
		}
		// Only the test's own interpreter and what it started count:
		// never the cleanup script or the agent's own log reads.
		for _, i := range TestProcesses(procs, marker) {
			r := evs[i].rec
			r.Summary = procs[i].Summary()
			t.ProcessEvents = append(t.ProcessEvents, r)
		}
	}
	if recs, err := queryLog(ctx, "Microsoft-Windows-PowerShell/Operational", []int{4104}, start, end); err != nil {
		t.Errors = append(t.Errors, err.Error())
	} else {
		t.ScriptBlockEvents = recs
	}
	return t
}

func (Windows) EgressProbe(ctx context.Context, targets []string) protocol.EgressProbeResult {
	var r protocol.EgressProbeResult
	d := net.Dialer{Timeout: 3 * time.Second}
	for _, target := range targets {
		a := protocol.EgressAttempt{Target: target}
		c, err := d.DialContext(ctx, "tcp", target)
		if err == nil {
			a.Reached = true
			c.Close()
		} else {
			a.Error = err.Error()
		}
		r.Attempts = append(r.Attempts, a)
	}
	return r
}

func (Windows) Shutdown(ctx context.Context) error {
	return exec.CommandContext(ctx, shutdownExe, "/s", "/t", "0", "/f").Run()
}
