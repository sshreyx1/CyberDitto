package elevation

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestRelaunchArgs_DropsElevateAndAbsolutisesPaths(t *testing.T) {
	cwd := filepath.Join(t.TempDir(), "work")
	abs := filepath.Join(t.TempDir(), "already-absolute.json")
	got := RelaunchArgs([]string{
		"--consent", "--elevate", "-output", "snap.json",
		"--pseudonymise", "--pseudonymise-map=map.json",
		"--key-dir", abs, "--upload", "https://cd.example", "-elevate=true",
	}, cwd)
	want := []string{
		"--consent", "-output", filepath.Join(cwd, "snap.json"),
		"--pseudonymise", "--pseudonymise-map=" + filepath.Join(cwd, "map.json"),
		"--key-dir", abs, "--upload", "https://cd.example",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RelaunchArgs =\n%q\nwant\n%q", got, want)
	}
}

func TestRelaunchArgs_StopsAtDoubleDash(t *testing.T) {
	got := RelaunchArgs([]string{"--consent", "--", "--elevate", "x"}, t.TempDir())
	want := []string{"--consent", "--", "--elevate", "x"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("RelaunchArgs = %q, want %q", got, want)
	}
}

// Elevated must answer on every platform without error; its value
// depends on how the tests are run.
func TestElevated_Answers(t *testing.T) {
	if _, err := Elevated(); err != nil {
		t.Fatalf("Elevated: %v", err)
	}
}
