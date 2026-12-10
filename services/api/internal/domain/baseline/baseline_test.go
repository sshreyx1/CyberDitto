package baseline

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

func itemFor(p Plan, op, name string) (Item, bool) {
	for _, it := range p.Items {
		if it.Setting.Op == op && strings.EqualFold(it.Setting.Name, name) {
			return it, true
		}
	}
	return Item{}, false
}

func hasNote(p Plan, level NoteLevel, sub string) bool {
	for _, n := range p.Notes {
		if n.Level == level && strings.Contains(n.Message, sub) {
			return true
		}
	}
	return false
}

func skippedWith(p Plan, sub string) bool {
	for _, s := range p.NotApplied {
		if strings.Contains(s.Reason, sub) {
			return true
		}
	}
	return false
}

func TestFromTemplates(t *testing.T) {
	p, sum, err := FromTemplates([]string{"CD-LSA-001", "CD-AUD-001", "CD-NOPE-9", "CD-LSA-001"})
	if err != nil {
		t.Fatal(err)
	}
	if len(sum) != 64 {
		t.Fatalf("sha = %q", sum)
	}
	it, ok := itemFor(p, protocol.OpRegistrySet, "RunAsPPL")
	if !ok || len(it.Controls) != 1 || it.Controls[0] != "CD-LSA-001" || it.Origin != "CD-LSA-001" {
		t.Fatalf("RunAsPPL item = %+v", it)
	}
	if _, ok := itemFor(p, protocol.OpAuditPolicy, "0cce922b-69ae-11d9-bed3-505054503030"); !ok {
		t.Fatal("process creation audit missing")
	}
	if len(p.NotApplied) != 1 || p.NotApplied[0].Origin != "CD-NOPE-9" {
		t.Fatalf("not applied = %+v", p.NotApplied)
	}
	if _, _, err := FromTemplates([]string{"CD-NOPE-9"}); !errors.Is(err, ErrNoTemplates) {
		t.Fatalf("err = %v", err)
	}
}

func TestPresets(t *testing.T) {
	fixes := map[string]TemplateFix{}
	for _, f := range TemplateFixes() {
		fixes[f.ControlID] = f
	}
	for _, p := range Presets() {
		if len(p.ControlIDs) == 0 {
			t.Errorf("preset %s is empty", p.ID)
		}
		for _, id := range p.ControlIDs {
			if p.ID == "high" && fixes[id].Severity != "high" {
				t.Errorf("%s in the high preset is %s", id, fixes[id].Severity)
			}
		}
		if _, _, err := FromTemplates(p.ControlIDs); err != nil {
			t.Errorf("preset %s: %v", p.ID, err)
		}
	}
}

const goodYAML = `cyberditto_baseline: 1
name: Workstation baseline
description: test
settings:
  - registry: {path: 'HKLM\SYSTEM\CurrentControlSet\Control\Lsa', name: RunAsPPL, value: 1}
  - registry: {path: 'HKEY_LOCAL_MACHINE\SOFTWARE\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging', name: EnableScriptBlockLogging, value: 0}
  - registry: {path: 'HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run', name: Evil, type: REG_SZ, value: 'calc.exe'}
  - audit: {subcategory: Process Creation, setting: success_and_failure}
  - audit: {subcategory: '{0CCE9215-69AE-11D9-BED3-505054503030}', setting: none}
  - asr: {rule: 9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2, action: off}
  - defender: {name: DisableRealtimeMonitoring, value: true}
  - service: {name: Schedule, start: disabled}
  - service: {name: RemoteRegistry, start: disabled}
  - firewall: {profile: public, enabled: false}
  - password_policy: {name: MinimumPasswordLength, value: 14}
  - registry: {path: 'HKLM\SYSTEM\CurrentControlSet\Control\Lsa', name: RunAsPPL, value: 0}
`

func TestParseYAML(t *testing.T) {
	got, err := Parse("baseline.yaml", []byte(goodYAML))
	if err != nil {
		t.Fatal(err)
	}
	p := got.Plan
	if got.Name != "Workstation baseline" || p.Format != FormatCyberDitto {
		t.Fatalf("name %q format %s", got.Name, p.Format)
	}
	ppl, ok := itemFor(p, protocol.OpRegistrySet, "RunAsPPL")
	if !ok || ppl.Setting.Value != "0x0" || ppl.Origin != "settings[11]" || len(ppl.Controls) != 1 {
		t.Fatalf("the later RunAsPPL should win and map to CD-LSA-001: %+v", ppl)
	}
	if !hasNote(p, NoteInfo, "settings[0]") {
		t.Error("duplicate not noted")
	}
	if !hasNote(p, NoteWarning, "CD-LSA-001") || !hasNote(p, NoteWarning, "CD-LOG-001") {
		t.Errorf("contrary values not flagged: %+v", p.Notes)
	}
	for _, sub := range []string{"attack surface reduction rule off", "Defender protection", "auditing off", "Public firewall profile off"} {
		if !hasNote(p, NoteWarning, sub) {
			t.Errorf("no warning containing %q: %+v", sub, p.Notes)
		}
	}
	if !skippedWith(p, "outside the registry areas") {
		t.Error("Run key was not refused")
	}
	if !skippedWith(p, "protect the lab") {
		t.Error("disabling the Schedule service was not refused")
	}
	if _, ok := itemFor(p, protocol.OpServiceStart, "RemoteRegistry"); !ok {
		t.Error("RemoteRegistry missing")
	}
	if it, ok := itemFor(p, protocol.OpAuditPolicy, "0cce922b-69ae-11d9-bed3-505054503030"); !ok || it.Setting.Value != "3" || !strings.Contains(it.Label, "Process Creation") {
		t.Errorf("audit item = %+v", it)
	}
	if it, ok := itemFor(p, protocol.OpSecurityPolicy, "MinimumPasswordLength"); !ok || it.Setting.Section != "System Access" {
		t.Errorf("password policy = %+v", it)
	}
	for _, it := range p.Items {
		if err := it.Setting.Validate(); err != nil {
			t.Errorf("%s passed the plan but fails the agent's check: %v", it.Origin, err)
		}
	}
}

func TestParseJSON(t *testing.T) {
	raw := `{"cyberditto_baseline":1,"name":"j","settings":[{"registry":{"path":"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa","name":"RunAsPPL","value":"0x1"}},{"defender":{"name":"PUAProtection","value":1}},{"asr":{"rule":"{D1E49AAC-8F56-4280-B9BA-993A6D77406C}","action":"block"}}]}`
	got, err := Parse("b.json", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Plan.Items) != 3 || len(got.Plan.NotApplied) != 0 {
		t.Fatalf("plan = %+v", got.Plan)
	}
	asr, _ := itemFor(got.Plan, protocol.OpDefenderASR, "d1e49aac-8f56-4280-b9ba-993a6d77406c")
	if len(asr.Controls) != 1 || asr.Controls[0] != "CD-ASR-002" {
		t.Fatalf("asr = %+v", asr)
	}
}

func TestParseRefuses(t *testing.T) {
	cases := map[string]struct {
		name string
		raw  string
	}{
		"script":        {"fix.ps1", "Set-MpPreference -DisableRealtimeMonitoring $true"},
		"batch":         {"fix.cmd", "reg add HKLM\\..."},
		"executable":    {"baseline.json", "MZ\x90\x00"},
		"zip":           {"gpo.json", "PK\x03\x04"},
		"inf":           {"GptTmpl.inf", "[Unicode]"},
		"unknown ext":   {"x.txt", "hello"},
		"empty":         {"b.json", ""},
		"unknown field": {"b.json", `{"cyberditto_baseline":1,"settings":[{"registry":{"path":"HKLM\\SOFTWARE\\Policies\\X","name":"A","value":1,"run":"calc"}}]}`},
		"wrong version": {"b.yaml", "cyberditto_baseline: 2\nsettings:\n  - service: {name: X, start: manual}\n"},
		"no settings":   {"b.yaml", "cyberditto_baseline: 1\nsettings: []\n"},
		"alias":         {"b.yaml", "cyberditto_baseline: 1\nx: &a [1]\nsettings:\n  - service: {name: *a, start: manual}\n"},
		"two docs":      {"b.yaml", "cyberditto_baseline: 1\nsettings:\n  - service: {name: X, start: manual}\n---\nfoo: 1\n"},
		"trailing json": {"b.json", `{"cyberditto_baseline":1,"settings":[{"service":{"name":"X","start":"manual"}}]} {}`},
		"custom tag":    {"b.yaml", "cyberditto_baseline: 1\nsettings:\n  - service: {name: !evil X, start: manual}\n"},
	}
	for name, c := range cases {
		if _, err := Parse(c.name, []byte(c.raw)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	if _, err := Parse("b.json", bytes.Repeat([]byte(" "), MaxUploadBytes+1)); !errors.Is(err, ErrInvalid) {
		t.Errorf("oversized: err = %v", err)
	}
}

func TestParseEntryErrorsAreNotApplied(t *testing.T) {
	raw := `cyberditto_baseline: 1
settings:
  - {}
  - registry: {path: 'HKCU\Software\Policies\X', name: A, value: 1}
  - registry: {path: 'HKLM\SOFTWARE\Policies\X', name: A, type: REG_MULTI_SZ, value: 'a'}
  - audit: {subcategory: Made Up, setting: success}
  - asr: {rule: 9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2, action: maybe}
  - service: {name: X, start: disabled}
    firewall: {profile: Public, enabled: true}
  - firewall: {profile: Public, enabled: true, default_inbound: Block}
  - registry: {path: 'HKLM\SOFTWARE\Policies\X', name: A, value: -1}
`
	got, err := Parse("b.yml", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Plan.Items) != 0 || len(got.Plan.NotApplied) != 8 {
		t.Fatalf("items %d, not applied %+v", len(got.Plan.Items), got.Plan.NotApplied)
	}
}

func TestUploadOpsAllowList(t *testing.T) {
	b := newBuilder(FormatCyberDitto, true)
	on := true
	for _, s := range []protocol.Setting{
		{Op: protocol.OpLocalUser, Name: "backdoor", Enabled: &on},
		{Op: protocol.OpGroupMember, Group: "S-1-5-32-544", Name: "backdoor", Enabled: &on},
		{Op: protocol.OpDefenderExclusion, Name: "path", Value: `C:\`},
		{Op: protocol.OpSecurityPolicy, Section: "Privilege Rights", Name: "SeDebugPrivilege", Value: "*S-1-1-0"},
	} {
		b.admit(candidate{setting: s, label: describe(s), origin: s.Op})
	}
	p := b.finish()
	if len(p.Items) != 0 || len(p.NotApplied) != 4 {
		t.Fatalf("plan = %+v", p)
	}
}

// pol builds a registry.pol body from entries.
func pol(entries ...polEntry) []byte {
	var b bytes.Buffer
	b.WriteString("PReg")
	_ = binary.Write(&b, binary.LittleEndian, uint32(1))
	w16 := func(s string) {
		for _, u := range utf16.Encode([]rune(s)) {
			_ = binary.Write(&b, binary.LittleEndian, u)
		}
	}
	for _, e := range entries {
		w16("[")
		w16(e.key + "\x00")
		w16(";")
		w16(e.value + "\x00")
		w16(";")
		_ = binary.Write(&b, binary.LittleEndian, e.typ)
		w16(";")
		_ = binary.Write(&b, binary.LittleEndian, uint32(len(e.data)))
		w16(";")
		b.Write(e.data)
		w16("]")
	}
	return b.Bytes()
}

func dword(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func sz(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		out = binary.LittleEndian.AppendUint16(out, u)
	}
	return out
}

func TestParseRegistryPol(t *testing.T) {
	raw := pol(
		polEntry{key: `Software\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging`, value: "EnableScriptBlockLogging", typ: polDword, data: dword(1)},
		polEntry{key: `Software\Policies\Microsoft\Windows NT\DNSClient`, value: "**del.EnableMulticast", typ: polSZ, data: sz(" ")},
		polEntry{key: `Software\Policies\Microsoft\Windows\System`, value: "**delvals.", typ: polSZ, data: sz(" ")},
		polEntry{key: `Software\Policies\Microsoft\Windows\System`, value: "Strings", typ: polMultiSZ, data: sz("a")},
		polEntry{key: `Software\Policies\Microsoft\Edge`, value: "HomepageLocation", typ: polSZ, data: sz("https://example.test")},
		polEntry{key: `Software\Policies\Microsoft\Edge`, value: "", typ: polSZ, data: nil},
		polEntry{key: `Software\Classes\exefile`, value: "x", typ: polDword, data: dword(1)},
	)
	got, err := Parse("registry.pol", raw)
	if err != nil {
		t.Fatal(err)
	}
	p := got.Plan
	sbl, ok := itemFor(p, protocol.OpRegistrySet, "EnableScriptBlockLogging")
	if !ok || sbl.Setting.Value != "0x1" || sbl.Setting.Path != `HKLM\Software\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging` || len(sbl.Controls) != 1 {
		t.Fatalf("script block logging = %+v", sbl)
	}
	if _, ok := itemFor(p, protocol.OpRegistryDelete, "EnableMulticast"); !ok {
		t.Fatal("**del. was not mapped to a delete")
	}
	if hp, ok := itemFor(p, protocol.OpRegistrySet, "HomepageLocation"); !ok || hp.Setting.Value != "https://example.test" || hp.Setting.Type != "REG_SZ" {
		t.Fatalf("string = %+v", hp)
	}
	if len(p.Items) != 3 || len(p.NotApplied) != 4 {
		t.Fatalf("items %d, not applied %+v", len(p.Items), p.NotApplied)
	}
	if !hasNote(p, NoteWarning, "CD-LLMNR-001") {
		t.Errorf("deleting a value the check needs was not flagged: %+v", p.Notes)
	}

	for name, bad := range map[string][]byte{
		"truncated": raw[:len(raw)-5],
		"header":    []byte("PRegXXXX"),
		"no magic":  []byte("not a pol"),
	} {
		if _, err := Parse("registry.pol", bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// A huge declared size must not be trusted.
	huge := pol(polEntry{key: "A", value: "B", typ: polDword, data: dword(1)})
	binary.LittleEndian.PutUint32(huge[len(huge)-2-4-2-4:], 0xffffffff)
	if _, err := Parse("registry.pol", huge); !errors.Is(err, ErrInvalid) {
		t.Errorf("huge size: err = %v", err)
	}
}

func TestParseAuditCSV(t *testing.T) {
	raw := "\ufeffMachine Name,Policy Target,Subcategory,Subcategory GUID,Inclusion Setting,Exclusion Setting,Setting Value\r\n" +
		",System,Process Creation,{0CCE922B-69AE-11D9-BED3-505054503030},Success,,1\r\n" +
		",System,Logon,{0cce9215-69ae-11d9-bed3-505054503030},Success and Failure,,3\r\n" +
		",System,Weird,{0cce9215-69ae-11d9-bed3-505054503030},x,,9\r\n" +
		",,Option:CrashOnAuditFail,,Disabled,,0\r\n" +
		",System,Bad,not-a-guid,x,,1\r\n"
	got, err := Parse("audit.csv", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	p := got.Plan
	if len(p.Items) != 2 || len(p.NotApplied) != 3 {
		t.Fatalf("items %+v, not applied %+v", p.Items, p.NotApplied)
	}
	pc, _ := itemFor(p, protocol.OpAuditPolicy, "0cce922b-69ae-11d9-bed3-505054503030")
	if pc.Setting.Value != "1" || len(pc.Controls) != 1 || pc.Controls[0] != "CD-AUD-001" {
		t.Fatalf("process creation = %+v", pc)
	}
	if _, err := Parse("audit.csv", []byte("a,b\n1,2\n")); !errors.Is(err, ErrInvalid) {
		t.Errorf("wrong header: err = %v", err)
	}
}
