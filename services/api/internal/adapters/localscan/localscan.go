// Package localscan runs the CyberDitto collector on the machine the API
// itself runs on, for the console's "Scan this PC" button. The collector
// needs administrator rights for the security policy and audit policy
// categories and to sign the snapshot with the machine key (docs/adr/0021),
// so it is started through Windows' own elevation
// prompt (UAC): nothing is elevated without the person at the machine
// clicking Yes. The command line is fixed; no request data reaches it.
package localscan

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Timeout covers the UAC prompt (waiting for a person) and the scan.
const Timeout = 10 * time.Minute

type Scanner struct {
	// CollectorPath is the collector executable.
	CollectorPath string
	// DataDir keeps the pseudonymisation map (the only way to turn the
	// placeholders in a snapshot back into this machine's real names).
	DataDir string
	// Disabled turns the feature off (CD_LOCAL_SCAN=false), e.g. on a
	// server where nobody sits at the desktop to answer the prompt.
	Disabled bool
}

// FindCollector returns the first collector binary found: the explicit
// path, next to the API binary, or in the repository's build output.
func FindCollector(explicit string) string {
	candidates := []string{explicit}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), "collector.exe"))
	}
	candidates = append(candidates, filepath.Join("bin", "collector.exe"), filepath.Join("..", "..", "bin", "collector.exe"))
	for _, c := range candidates {
		if c == "" {
			continue
		}
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			abs, err := filepath.Abs(c)
			if err == nil {
				return abs
			}
		}
	}
	return ""
}

// Available reports whether this API can scan its own machine, and if not
// why (shown in the console instead of the button).
func (s Scanner) Available() (bool, string) {
	switch {
	case s.Disabled:
		return false, "scanning this machine is turned off (CD_LOCAL_SCAN=false)"
	case runtime.GOOS != "windows":
		return false, "this server is not running on Windows"
	case s.CollectorPath == "":
		return false, "the collector isn't built yet; run scripts/doctor.ps1 (or task build:collector)"
	}
	return true, ""
}

// script elevates the collector and waits for it. Every value it uses
// comes from environment variables set below, never from string
// concatenation, so a path with quotes or spaces can't change the command.
const script = `$ErrorActionPreference = 'Stop'
$argv = @('--consent', '--pseudonymise', '--pseudonymise-map', ('"' + $env:CD_SCAN_MAP + '"'), '--output', ('"' + $env:CD_SCAN_OUT + '"'))
try {
  $p = Start-Process -FilePath $env:CD_SCAN_COLLECTOR -ArgumentList $argv -Verb RunAs -Wait -PassThru -WindowStyle Hidden
} catch {
  if ($_.Exception.Message -match 'canceled|cancelled') { exit 1223 }
  throw
}
exit $p.ExitCode`

// Scan runs the collector elevated and returns the snapshot it wrote.
func (s Scanner) Scan(ctx context.Context) ([]byte, error) {
	if ok, reason := s.Available(); !ok {
		return nil, errors.New(reason)
	}
	if err := os.MkdirAll(s.DataDir, 0o700); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(s.DataDir, "scan-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "snapshot.json")
	mapPath, err := filepath.Abs(filepath.Join(s.DataDir, "collector-pseudonymise-map.json"))
	if err != nil {
		return nil, err
	}
	if strings.ContainsAny(out+mapPath, "\"\r\n") {
		return nil, errors.New("the data directory path contains characters the scan can't pass safely")
	}

	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "CD_SCAN_COLLECTOR="+s.CollectorPath, "CD_SCAN_OUT="+out, "CD_SCAN_MAP="+mapPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1223 {
			return nil, ports.ErrScanDeclined
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return nil, fmt.Errorf("the collector did not finish: %v %s", err, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		return nil, fmt.Errorf("the collector wrote no snapshot: %w", err)
	}
	return data, nil
}
