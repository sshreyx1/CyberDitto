package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/collector/internal/elevation"
	"github.com/sshreyx1/cyberditto/services/collector/internal/signing"
	"github.com/sshreyx1/cyberditto/services/collector/internal/snapshot"
)

// fakeElevation swaps the token check and the UAC relaunch for the test.
func fakeElevation(t *testing.T, elevated bool, relaunchFn func([]string) (int, error)) {
	t.Helper()
	oldE, oldR := isElevated, relaunch
	isElevated = func() (bool, error) { return elevated, nil }
	relaunch = relaunchFn
	t.Cleanup(func() { isElevated, relaunch = oldE, oldR })
}

func TestRun_ElevateNeedsAnOutput(t *testing.T) {
	fakeElevation(t, false, func([]string) (int, error) {
		t.Fatal("must not relaunch")
		return 0, nil
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--consent", "--elevate"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit = %d, want 2; stderr %s", code, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--elevate needs --output or --upload") {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

func TestRun_ElevateRelaunchesWithAbsolutePathsAndReturnsItsCode(t *testing.T) {
	var got []string
	fakeElevation(t, false, func(args []string) (int, error) {
		got = args
		return 7, nil
	})
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--consent", "--elevate", "--output", "snap.json"}, &stdout, &stderr); code != 7 {
		t.Fatalf("exit = %d, want the elevated run's 7; stderr %s", code, stderr.String())
	}
	if len(got) != 3 || got[0] != "--consent" || got[1] != "--output" || !filepath.IsAbs(got[2]) {
		t.Fatalf("relaunch args = %q", got)
	}

	// --pseudonymise with the default map path: the path is pinned too.
	got = nil
	if code := run([]string{"--consent", "--elevate", "--pseudonymise", "--output", "snap.json"}, &stdout, &stderr); code != 7 {
		t.Fatalf("exit = %d", code)
	}
	if len(got) < 2 || got[0] != "--pseudonymise-map" || !filepath.IsAbs(got[1]) {
		t.Fatalf("relaunch args = %q", got)
	}
}

// The elevated copy does not inherit this process's environment, so an
// upload token from CD_UPLOAD_TOKEN is passed on.
func TestRun_ElevatePassesTheEnvironmentToken(t *testing.T) {
	t.Setenv("CD_UPLOAD_TOKEN", "cdt_from_env")
	var got []string
	fakeElevation(t, false, func(args []string) (int, error) {
		got = args
		return 0, nil
	})
	var stdout, stderr bytes.Buffer
	args := []string{"--consent", "--elevate", "--upload", "https://cd.example", "--asset", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("exit = %d; stderr %s", code, stderr.String())
	}
	if len(got) < 2 || got[0] != "--token" || got[1] != "cdt_from_env" {
		t.Fatalf("relaunch args = %q", got)
	}
}

func TestRun_ElevateDeclined(t *testing.T) {
	fakeElevation(t, false, func([]string) (int, error) { return 0, elevation.ErrDeclined })
	var stdout, stderr bytes.Buffer
	if code := run([]string{"--consent", "--elevate", "--output", "s.json"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "declined") {
		t.Fatalf("stderr = %s", stderr.String())
	}
}

func TestSignSnapshot_VerifiesAndCoversElevation(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(nil)
	yes := true
	snap := snapshot.Snapshot{
		SchemaVersion: "1", Hostname: "h", CollectedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Elevated: &yes,
		Fields: map[string]snapshot.Field{"os.version": {Source: "os.version", CollectedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Value: map[string]string{"a": "b"}}},
	}
	if err := signSnapshot(&snap, key); err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := signing.Verify(data)
	if err != nil || !pub.Equal(key.Public()) {
		t.Fatalf("Verify: pub %x err %v", pub, err)
	}
	tampered := bytes.Replace(data, []byte(`"elevated": true`), []byte(`"elevated": false`), 1)
	if _, err := signing.Verify(tampered); !errors.Is(err, signing.ErrBadSignature) {
		t.Fatalf("tampered: %v", err)
	}
}

func TestMachineKey_DefaultDirNeedsElevation(t *testing.T) {
	old := loadKey
	loadKey = func(string) (ed25519.PrivateKey, error) {
		t.Fatal("must not touch the default key directory when not elevated")
		return nil, nil
	}
	t.Cleanup(func() { loadKey = old })
	var stderr bytes.Buffer
	if k := machineKey("", false, &stderr); k != nil || !strings.Contains(stderr.String(), "not signed") {
		t.Fatalf("key %v stderr %s", k, stderr.String())
	}
}

func TestMachineKey_ExplicitDir(t *testing.T) {
	var stderr bytes.Buffer
	k := machineKey(filepath.Join(t.TempDir(), "k"), false, &stderr)
	if k == nil {
		t.Fatalf("explicit --key-dir: %s", stderr.String())
	}
}
