package collect

import (
	"context"
	"errors"
	"testing"
	"time"
)

// countingPowerShell records how many scripts it was asked to run.
type countingPowerShell struct {
	output []byte
	err    error
	runs   int
}

func (p *countingPowerShell) Run(ctx context.Context, script string) ([]byte, error) {
	p.runs++
	return p.output, p.err
}

func boolPtr(b bool) *bool { return &b }

func TestRunWith_NotElevatedMarksElevatedCategoriesWithoutRunningThem(t *testing.T) {
	secpol := &countingPowerShell{output: []byte(`{"system_access":{},"privilege_rights":{}}`)}
	plain := &countingPowerShell{output: []byte(`[]`)}
	collectors := []Collector{
		psJSONCollector[SecurityPolicy]{Runner: secpol, CategoryID: "security.policy", Script: "x", Elevated: true},
		psJSONCollector[[]OptionalFeature]{Runner: plain, CategoryID: "windows.features", Script: "x"},
	}
	snap := RunWith(context.Background(), collectors, time.Now, Options{Elevated: boolPtr(false)})

	if snap.Elevated == nil || *snap.Elevated {
		t.Fatalf("snapshot elevated = %v, want false", snap.Elevated)
	}
	if got := snap.Fields["security.policy"]; got.Error != NeedsElevationReason || got.Value != nil {
		t.Fatalf("security.policy = %+v, want the elevation reason", got)
	}
	if secpol.runs != 0 {
		t.Fatal("an elevated-only category must not be attempted on a non-elevated run")
	}
	if got := snap.Fields["windows.features"]; got.Error != "" || plain.runs != 1 {
		t.Fatalf("windows.features = %+v (runs %d), want collected", got, plain.runs)
	}
}

func TestRunWith_ElevatedOrUnknownTriesEverything(t *testing.T) {
	for name, elevated := range map[string]*bool{"elevated": boolPtr(true), "unknown": nil} {
		ps := &countingPowerShell{err: errors.New("powershell: Access is denied")}
		collectors := []Collector{psJSONCollector[SecurityPolicy]{Runner: ps, CategoryID: "security.policy", Script: "x", Elevated: true}}
		snap := RunWith(context.Background(), collectors, time.Now, Options{Elevated: elevated})
		if ps.runs != 1 {
			t.Errorf("%s: runs = %d, want 1", name, ps.runs)
		}
		// The tool's own reason is kept: it is not an elevation problem.
		if got := snap.Fields["security.policy"].Error; got != "powershell: Access is denied" {
			t.Errorf("%s: error = %q", name, got)
		}
		if (snap.Elevated == nil) != (elevated == nil) {
			t.Errorf("%s: snapshot elevated = %v", name, snap.Elevated)
		}
	}
}

// The real category list: exactly secedit and auditpol need elevation.
func TestAll_ElevatedCategories(t *testing.T) {
	var got []string
	for _, c := range All() {
		if er, ok := c.(ElevationRequired); ok && er.RequiresElevation() {
			got = append(got, c.ID())
		}
	}
	if len(got) != 2 || got[0] != "security.policy" || got[1] != "audit.policy" {
		t.Fatalf("elevated-only categories = %v", got)
	}
}

// "No AppLocker policy" is a reading, not an unknown.
func TestAppLocker_NoPolicyIsAValue(t *testing.T) {
	ps := &fakePowerShell{output: []byte(`{"configured":false,"xml":"","xml_error":"","rule_collections":0,"rules":0,"source":"registry: HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\SrpV2","service":"Stopped"}`)}
	c := psJSONCollector[AppLockerPolicy]{Runner: ps, CategoryID: "applocker.policy", Script: appLockerScript}
	v, err := c.Collect(context.Background())
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	p := v.(AppLockerPolicy)
	if p.Configured || p.Rules != 0 || p.Service != "Stopped" || p.Source == "" {
		t.Fatalf("AppLockerPolicy = %+v", p)
	}
}
