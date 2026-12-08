package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// System is everything the agent does to the Windows guest.
type System interface {
	Info(ctx context.Context) map[string]string
	Collect(ctx context.Context, collectorPath string) (json.RawMessage, error)
	Apply(ctx context.Context, s protocol.Setting) error
	// ApplyBatch applies settings that all share one op in a single call
	// (see BatchOps) and returns one error (or nil) per setting.
	ApplyBatch(ctx context.Context, op string, settings []protocol.Setting) []error
	// ProtectLab keeps the agent itself reachable whatever was applied.
	ProtectLab(ctx context.Context) error
	// Exec runs one script file with the given executor and returns its
	// exit code and (truncated) output. timedOut means it was killed.
	Exec(ctx context.Context, executor, scriptPath string, timeout time.Duration) (exit int, stdout, stderr string, timedOut bool, err error)
	WriteScript(path, executor, body string) error
	RemoveFile(path string)
	Telemetry(ctx context.Context, start, end time.Time, marker string) protocol.Telemetry
	EgressProbe(ctx context.Context, targets []string) protocol.EgressProbeResult
	Shutdown(ctx context.Context) error
	Restart(ctx context.Context) error
}

// telemetrySettle is how long to wait after a test before reading the
// logs, so Defender and the event log have flushed what they saw.
var telemetrySettle = 5 * time.Second

// RunTest executes one verified catalog test: script → wait (bounded) →
// cleanup → read the twin's own logs for the test window. The script file
// name carries the run marker so process-creation events can be tied to
// this test.
func RunTest(ctx context.Context, sys System, workDir string, p protocol.RunTest, now func() time.Time) protocol.RunTestResult {
	marker := fmt.Sprintf("cdrun-%s-%s", p.RunID, strings.ToLower(p.TestGUID[:8]))
	ext := ".ps1"
	if p.Executor == "command_prompt" {
		ext = ".cmd"
	}
	script := filepath.Join(workDir, marker+ext)
	cleanup := filepath.Join(workDir, marker+"-cleanup"+ext)

	res := protocol.RunTestResult{StartedAt: now()}
	if err := sys.WriteScript(script, p.Executor, p.Command); err != nil {
		// Writing the file can itself be what Defender blocks; the error
		// text is evidence and the classifier sees it.
		res.ExitCode, res.Stderr, res.FinishedAt = -1, "write test script: "+err.Error(), now()
	} else {
		exit, out, errOut, timedOut, err := sys.Exec(ctx, p.Executor, script, time.Duration(p.TimeoutSecs)*time.Second)
		res.ExitCode, res.Stdout, res.Stderr, res.TimedOut = exit, truncate(out), truncate(errOut), timedOut
		if err != nil {
			res.ExitCode = -1
			res.Stderr = truncate(strings.TrimSpace(res.Stderr + "\nstart: " + err.Error()))
		}
		res.FinishedAt = now()
	}
	sys.RemoveFile(script)

	if strings.TrimSpace(p.Cleanup) != "" {
		if err := sys.WriteScript(cleanup, p.Executor, p.Cleanup); err == nil {
			exit, _, _, _, err := sys.Exec(ctx, p.Executor, cleanup, 60*time.Second)
			if err != nil {
				exit = -1
			}
			res.CleanupExit = &exit
			sys.RemoveFile(cleanup)
		}
	}

	select {
	case <-ctx.Done():
	case <-time.After(telemetrySettle):
	}
	// Read with a fresh context: an aborted run still reports what the
	// logs saw before the abort.
	tctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer cancel()
	res.Telemetry = sys.Telemetry(tctx, res.StartedAt.Add(-time.Second), res.FinishedAt.Add(2*time.Second), marker)
	return res
}

func truncate(s string) string {
	if len(s) <= protocol.MaxOutput {
		return s
	}
	return s[:protocol.MaxOutput] + "\n[truncated]"
}
