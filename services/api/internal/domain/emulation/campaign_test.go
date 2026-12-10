package emulation

import "testing"

func TestValidateFactValue(t *testing.T) {
	cases := []struct {
		ft    FactType
		value string
		want  bool
	}{
		{FactPath, `%temp%\sam`, true},
		{FactPath, `C:\Windows\System32\calc.exe`, true},
		{FactPath, `$env:TEMP\x.ps1`, true},
		{FactPath, `C:\x & calc.exe`, false}, // space + metacharacter
		{FactPath, `foo; rm -rf`, false},     // shell metacharacters
		{FactAccount, `T1136.001_CMD`, true},
		{FactAccount, `DOMAIN\user`, true},
		{FactAccount, `bad name`, false}, // space
		{FactAccount, `a|b`, false},      // pipe
		{FactTask, `AtomicTask-1`, true},
		{FactHostname, `WIN-ABC123`, true},
		{FactHostname, `has space`, false},
		{"unknown", "x", false},
	}
	for _, c := range cases {
		if got := ValidateFactValue(c.ft, c.value); got != c.want {
			t.Errorf("ValidateFactValue(%s, %q) = %v, want %v", c.ft, c.value, got, c.want)
		}
	}
}

func TestExtractFact(t *testing.T) {
	spec := FactSpec{Name: "hive_path", Type: FactPath, Pattern: `(%temp%\\sam)`}
	f, ok := ExtractFact(spec, `reg save HKLM\sam %temp%\sam`)
	if !ok || f.Value != `%temp%\sam` || f.Type != FactPath {
		t.Fatalf("extract = %+v ok=%v", f, ok)
	}
	// No match → not produced.
	if _, ok := ExtractFact(spec, "nothing here"); ok {
		t.Error("expected no match")
	}
	// A match that fails type validation is rejected (space in the capture).
	bad := FactSpec{Name: "x", Type: FactAccount, Pattern: `user=(.+)`}
	if _, ok := ExtractFact(bad, "user=has space"); ok {
		t.Error("value with a space should fail account validation")
	}
}

func testCatalog() map[string]Test {
	return map[string]Test{
		"guid-1": {GUID: "guid-1", TechniqueID: "T1082", Origin: OriginCatalog, Command: "systeminfo"},
		"guid-2": {GUID: "guid-2", TechniqueID: "T1547.001", Origin: OriginCatalog,
			Command: `REG ADD ... /d "#{thing_to_execute}"`, Inputs: map[string]Input{"thing_to_execute": {Default: "C:\\x"}}},
	}
}

func TestCompileCampaign(t *testing.T) {
	lookup := func(g string) (Test, bool) { c := testCatalog(); t, ok := c[g]; return t, ok }
	good := Campaign{ID: "c", Name: "c", Steps: []CampaignStep{
		{TestGUID: "guid-1", Tactic: "Discovery", Produces: []FactSpec{{Name: "p", Type: FactPath, Pattern: `(%temp%)`}}},
		{TestGUID: "guid-2", Tactic: "Persistence", Needs: []FactBinding{{Fact: "p", Input: "thing_to_execute"}}},
	}}
	if err := CompileCampaign(good, lookup); err != nil {
		t.Fatalf("good campaign: %v", err)
	}

	bad := []Campaign{
		{ID: "x", Name: "x", Steps: good.Steps[:1]}, // too short
		{ID: "x", Name: "x", Steps: []CampaignStep{{TestGUID: "nope", Tactic: "D"}, {TestGUID: "guid-1", Tactic: "D"}}},                                                                                                                                    // unknown test
		{ID: "x", Name: "x", Steps: []CampaignStep{{TestGUID: "guid-1", Tactic: "D"}, {TestGUID: "guid-2", Tactic: "P", Needs: []FactBinding{{Fact: "missing", Input: "thing_to_execute"}}}}},                                                              // unknown fact
		{ID: "x", Name: "x", Steps: []CampaignStep{{TestGUID: "guid-1", Tactic: "D", Produces: []FactSpec{{Name: "p", Type: FactPath, Pattern: `(%temp%)`}}}, {TestGUID: "guid-2", Tactic: "P", Needs: []FactBinding{{Fact: "p", Input: "nosuchinput"}}}}}, // bad input
		{ID: "x", Name: "x", Steps: []CampaignStep{{TestGUID: "guid-1", Tactic: "D", Produces: []FactSpec{{Name: "p", Type: FactPath, Pattern: `no group`}}}, {TestGUID: "guid-2", Tactic: "P"}}},                                                          // pattern has no capture group
	}
	for i, c := range bad {
		if err := CompileCampaign(c, lookup); err == nil {
			t.Errorf("bad campaign %d compiled without error", i)
		}
	}
}

func TestBuildStepTest(t *testing.T) {
	base := Test{GUID: "guid-2", Origin: OriginCatalog, Command: `x "#{thing_to_execute}"`,
		Inputs: map[string]Input{"thing_to_execute": {Default: "C:\\default"}}}
	facts := map[string]Fact{"p": {Name: "p", Type: FactPath, Value: `%temp%\sam`}}
	out, err := BuildStepTest(base, []FactBinding{{Fact: "p", Input: "thing_to_execute"}}, facts)
	if err != nil {
		t.Fatal(err)
	}
	if out.Inputs["thing_to_execute"].Default != `%temp%\sam` {
		t.Fatalf("default = %q", out.Inputs["thing_to_execute"].Default)
	}
	// The original test is untouched (clone, not mutate).
	if base.Inputs["thing_to_execute"].Default != "C:\\default" {
		t.Fatal("base test was mutated")
	}
	// A fact that fails type validation is refused even here (defence in depth).
	bad := map[string]Fact{"p": {Name: "p", Type: FactAccount, Value: "has space"}}
	if _, err := BuildStepTest(base, []FactBinding{{Fact: "p", Input: "thing_to_execute"}}, bad); err == nil {
		t.Error("invalid fact value should be refused")
	}
}
