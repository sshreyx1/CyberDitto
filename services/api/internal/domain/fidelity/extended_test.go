package fidelity

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

func doc(t *testing.T, fields map[string]string) asset.Document {
	t.Helper()
	d := asset.Document{SchemaVersion: "1", CollectedAt: time.Now(), Fields: map[string]asset.Field{}}
	for k, v := range fields {
		if !json.Valid([]byte(v)) {
			t.Fatalf("fixture %s is not JSON", k)
		}
		d.Fields[k] = asset.Field{Source: k, CollectedAt: time.Now(), Value: json.RawMessage(v)}
	}
	return d
}

var sourceFields = map[string]string{
	"registry.tree": `{"keys":{
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\PowerShell\\ScriptBlockLogging":{"EnableScriptBlockLogging":{"type":"REG_DWORD","data":"0x0"}},
		"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"RunAsPPL":{"type":"REG_DWORD","data":"0x0"},"LsaPid":{"type":"REG_DWORD","data":"0x2a0"},"LmCompatibilityLevel":{"type":"REG_DWORD","data":"0x1"}},
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows NT\\DNSClient":{"EnableMulticast":{"type":"REG_DWORD","data":"0x1"}},
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Empty":{}
	}}`,
	"services":       `[{"Name":"RemoteRegistry","StartType":2},{"Name":"WinRM","StartType":2},{"Name":"CDPUserSvc_4f1a2","StartType":2},{"Name":"VendorAgent","StartType":2}]`,
	"firewall.rules": `{"ports_readable":true,"rules":[{"name":"RemoteDesktop-UserMode-In-TCP","display_name":"Remote Desktop","enabled":true,"direction":"Inbound","action":"Allow","profile":"Any","protocol":"TCP","local_ports":"3389"},{"name":"{4e1f7c2a}","display_name":"Custom app","enabled":true,"direction":"Inbound","action":"Allow","profile":"Private","protocol":"TCP","local_ports":["8080","8443"]}]}`,
	"defender.preferences": `{"disable_realtime_monitoring":false,"disable_script_scanning":true,"maps_reporting":0,"pua_protection":0,"cloud_block_level":0,
		"asr_rules":[{"id":"D4F940AB-401B-4EFC-AADC-AD5F3C50688A","action":1}],"exclusions_readable":true,"exclusion_paths":["C:\\Temp"],"exclusion_extensions":null,"exclusion_processes":[]}`,
	"security.policy":       `{"system_access":{"MinimumPasswordLength":"0","LockoutBadCount":"0","NewAdministratorName":"\"x\""},"privilege_rights":{"SeDebugPrivilege":["*S-1-5-32-544"],"SeRemoteInteractiveLogonRight":["*S-1-5-32-544","*S-1-5-32-555","local:alice"],"SeBackupPrivilege":["*S-1-5-32-544","external"]}}`,
	"audit.policy":          `[{"subcategory":"Process Creation","guid":"{0CCE922B-69AE-11D9-BED3-505054503030}","value":0},{"subcategory":"Logon","guid":"{0cce9215-69ae-11d9-bed3-505054503030}","value":1}]`,
	"accounts.local_users":  `[{"name":"Administrator","enabled":true,"rid":500,"password_never_expires":true},{"name":"Guest","enabled":false,"rid":501},{"name":"alice","enabled":true,"rid":1001},{"name":"olduser","enabled":false,"rid":1003}]`,
	"accounts.local_groups": `[{"sid":"S-1-5-32-544","members":[{"name":"HOST-1\\Administrator","local":true},{"name":"HOST-1\\alice","local":true},{"name":"","local":false,"source":"ActiveDirectory"}]},{"sid":"S-1-5-32-555","members":[{"name":"HOST-1\\alice","local":true}]}]`,
	"network.shares":        `[{"name":"Public","path":"C:\\Shares\\Public","access":[{"account":"Everyone","right":"Full","type":"Allow"}]},{"name":"ADMIN$","path":"C:\\Windows","access":[]}]`,
	"windows.features":      `[{"name":"SMB1Protocol","state":1},{"name":"MicrosoftWindowsPowerShellV2","state":1},{"name":"Printing-PrintToPDFServices-Features","state":1}]`,
	"system.mitigations":    `{"dep":"ON","sehop":"OFF","aslr_force_relocate_images":"NOTSET","cfg":"ON"}`,
	"applocker.policy":      `{"xml":"<AppLockerPolicy Version=\"1\"><RuleCollection Type=\"Exe\" EnforcementMode=\"Enabled\"><FilePathRule Id=\"a\" Name=\"Windows\" UserOrGroupSid=\"S-1-1-0\" Action=\"Allow\"><Conditions><FilePathCondition Path=\"%WINDIR%\\*\" /></Conditions></FilePathRule></RuleCollection></AppLockerPolicy>","rule_collections":1}`,
}

var baselineFields = map[string]string{
	"registry.tree": `{"keys":{
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\PowerShell\\ScriptBlockLogging":{"EnableScriptBlockLogging":{"type":"REG_DWORD","data":"0x1"}},
		"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"RunAsPPL":{"type":"REG_DWORD","data":"0x1"},"LsaPid":{"type":"REG_DWORD","data":"0x310"},"NoLMHash":{"type":"REG_DWORD","data":"0x1"}},
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\GoldenOnly":{"X":{"type":"REG_DWORD","data":"0x1"}},
		"HKLM\\SOFTWARE\\Policies\\Microsoft\\Windows\\GoldenOnly\\Sub":{"Y":{"type":"REG_SZ","data":"y"}}
	}}`,
	"services":       `[{"Name":"RemoteRegistry","StartType":4},{"Name":"WinRM","StartType":3},{"Name":"CDPUserSvc_9a9a9","StartType":2}]`,
	"firewall.rules": `{"ports_readable":true,"rules":[{"name":"RemoteDesktop-UserMode-In-TCP","display_name":"Remote Desktop","enabled":false,"direction":"Inbound","action":"Allow","profile":"Any","protocol":"TCP","local_ports":"3389"},{"name":"CyberDitto-Agent-Out","enabled":true,"direction":"Outbound","action":"Allow"}]}`,
	"defender.preferences": `{"disable_realtime_monitoring":false,"disable_script_scanning":false,"maps_reporting":2,"pua_protection":1,"cloud_block_level":0,
		"asr_rules":[{"id":"9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2","action":1}],"exclusions_readable":true,"exclusion_paths":null}`,
	"security.policy":       `{"system_access":{"MinimumPasswordLength":"14","LockoutBadCount":"10"},"privilege_rights":{"SeDebugPrivilege":["*S-1-5-32-544"],"SeRemoteInteractiveLogonRight":["*S-1-5-32-544"],"SeTcbPrivilege":["*S-1-5-32-544"]}}`,
	"audit.policy":          `[{"subcategory":"Process Creation","guid":"{0cce922b-69ae-11d9-bed3-505054503030}","value":1},{"subcategory":"Logon","guid":"{0cce9215-69ae-11d9-bed3-505054503030}","value":3}]`,
	"accounts.local_users":  `[{"name":"Administrator","enabled":false,"rid":500},{"name":"Guest","enabled":false,"rid":501},{"name":"labuser","enabled":true,"rid":1000}]`,
	"accounts.local_groups": `[{"sid":"S-1-5-32-544","members":[{"name":"LAB\\Administrator","local":true},{"name":"LAB\\labuser","local":true}]},{"sid":"S-1-5-32-555","members":[]}]`,
	"network.shares":        `[]`,
	"windows.features":      `[{"name":"SMB1Protocol","state":2},{"name":"MicrosoftWindowsPowerShellV2","state":1},{"name":"Printing-PrintToPDFServices-Features","state":2}]`,
	"system.mitigations":    `{"dep":"ON","sehop":"ON","aslr_force_relocate_images":"NOTSET","cfg":"ON"}`,
	"applocker.policy":      `{"xml":"<AppLockerPolicy Version=\"1\"><RuleCollection Type=\"Exe\" EnforcementMode=\"NotConfigured\"><FilePathRule Id=\"b\" Name=\"CyberDitto lab agent\" UserOrGroupSid=\"S-1-1-0\" Action=\"Allow\"></FilePathRule></RuleCollection></AppLockerPolicy>","rule_collections":1}`,
}

// simulateFacet applies plan the way the agent would and returns what the
// next collection would read: matched source entries are copied over and
// removals take items (and, for registry keys, subkeys) away.
func simulateFacet(f facet, src, cur map[string]entry, plan []protocol.Setting) map[string]entry {
	after := map[string]entry{}
	for k, v := range cur {
		after[k] = v
	}
	for _, s := range plan {
		matched := false
		for k, e := range src {
			if e.set != nil && reflect.DeepEqual(*e.set, s) {
				after[k] = e
				matched = true
			}
		}
		if matched || f.remove == nil {
			continue
		}
		for k, e := range cur {
			r := f.remove(k, e)
			if r == nil || !reflect.DeepEqual(*r, s) {
				continue
			}
			delete(after, k)
			if s.Op == protocol.OpRegistryKeyDelete {
				for k2 := range after {
					if strings.HasPrefix(strings.ToLower(k2), strings.ToLower(s.Path)+`\`) {
						delete(after, k2)
					}
				}
			}
		}
	}
	return after
}

func TestFacetsConverge(t *testing.T) {
	source, baseline := doc(t, sourceFields), doc(t, baselineFields)
	plan := Plan(source, baseline)
	if err := (protocol.ApplyConfig{Settings: plan}).Validate(); err != nil {
		t.Fatalf("plan would be refused by the protocol: %v", err)
	}
	for _, f := range facets() {
		src, ok := f.read(source)
		cur, ok2 := f.read(baseline)
		if !ok || !ok2 {
			t.Fatalf("%s: fixture unreadable", f.cat)
		}
		p := planFacet(f, src, cur, true)
		if len(p) == 0 {
			t.Errorf("%s: no changes planned between different fixtures", f.cat)
		}
		after := simulateFacet(f, src, cur, p)
		if again := planFacet(f, src, after, true); len(again) != 0 {
			t.Errorf("%s: not idempotent, still wants %+v", f.cat, again)
		}
	}
}

func TestFacetDetails(t *testing.T) {
	source, baseline := doc(t, sourceFields), doc(t, baselineFields)
	plan := Plan(source, baseline)
	has := func(want protocol.Setting) bool {
		for _, s := range plan {
			if reflect.DeepEqual(s, want) {
				return true
			}
		}
		return false
	}
	on, off := true, false
	for _, want := range []protocol.Setting{
		{Op: protocol.OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "0x0"},
		{Op: protocol.OpRegistryDelete, Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "NoLMHash"},
		{Op: protocol.OpRegistryKeyDelete, Path: `HKLM\SOFTWARE\Policies\Microsoft\Windows\GoldenOnly`},
		{Op: protocol.OpRegistryKey, Path: `HKLM\SOFTWARE\Policies\Microsoft\Empty`},
		{Op: protocol.OpServiceStart, Name: "RemoteRegistry", Value: "2"},
		{Op: protocol.OpDefenderASR, Name: "d4f940ab-401b-4efc-aadc-ad5f3c50688a", Value: "1"},
		{Op: protocol.OpDefenderASR, Name: "9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2", Value: "0"},
		{Op: protocol.OpDefenderExclusion, Name: "path", Value: `C:\Temp`},
		{Op: protocol.OpSecurityPolicy, Section: "Privilege Rights", Name: "SeBackupPrivilege", Value: "*S-1-5-32-544"},
		{Op: protocol.OpSecurityPolicy, Section: "Privilege Rights", Name: "SeTcbPrivilege", Value: ""},
		{Op: protocol.OpAuditPolicy, Name: "0cce922b-69ae-11d9-bed3-505054503030", Value: "0"},
		{Op: protocol.OpLocalUser, Name: "alice", Enabled: &on, PasswordNeverExpires: &off},
		{Op: protocol.OpLocalUser, Name: "labuser", Enabled: &off},
		{Op: protocol.OpGroupMember, Group: "S-1-5-32-544", Name: "labuser", Enabled: &off},
		{Op: protocol.OpGroupMember, Group: "S-1-5-32-555", Name: "alice", Enabled: &on},
		{Op: protocol.OpSMBShare, Name: "Public", Path: `C:\Shares\Public`, Access: []string{"Full:Everyone"}},
		{Op: protocol.OpOptionalFeature, Name: "SMB1Protocol", Enabled: &on},
		{Op: protocol.OpProcessMitigation, Name: "sehop", Value: "OFF"},
	} {
		if !has(want) {
			t.Errorf("plan lacks %+v", want)
		}
	}
	for _, s := range plan {
		switch {
		case s.Name == "LsaPid":
			t.Error("volatile registry value planned")
		case strings.HasPrefix(s.Name, "CDPUserSvc"), s.Name == "VendorAgent":
			t.Errorf("service that can't be matched planned: %+v", s)
		case s.Op == protocol.OpRegistryKeyDelete && strings.HasSuffix(s.Path, `\Sub`):
			t.Error("subkey delete planned under a deleted key")
		case s.Op == protocol.OpOptionalFeature && strings.HasPrefix(s.Name, "Printing"):
			t.Error("feature outside the allow-list planned")
		case s.Name == "olduser":
			t.Error("disabled source account recreated")
		case s.Op == protocol.OpFirewallRule && s.Name == "CyberDitto-Agent-Out":
			t.Error("the lab's own rule was touched")
		}
	}

	r := Measure(source, baseline)
	if r.Score == nil || len(r.Categories) == 0 {
		t.Fatalf("report = %+v", r)
	}
	gap := false
	for _, g := range r.Gaps {
		if g.Category == "services" && strings.HasPrefix(g.Reason, "1 services") {
			gap = true
		}
	}
	if !gap {
		t.Errorf("the service missing from the twin should be a gap: %+v", r.Gaps)
	}
	same := Measure(source, source)
	if same.Score == nil || *same.Score != 100 {
		t.Fatalf("identical snapshots score %v", same.Score)
	}
}

func TestLegacyRegistryDefersToTree(t *testing.T) {
	src := doc(t, map[string]string{
		"security.lsa":  `{"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"present":true,"values":{"RunAsPPL":"0x0"}}}`,
		"registry.tree": `{"keys":{"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"RunAsPPL":{"type":"REG_DWORD","data":"0x0"}}}}`,
	})
	base := doc(t, map[string]string{
		"security.lsa":  `{"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"present":true,"values":{"RunAsPPL":"0x1"}}}`,
		"registry.tree": `{"keys":{"HKLM\\SYSTEM\\CurrentControlSet\\Control\\Lsa":{"RunAsPPL":{"type":"REG_DWORD","data":"0x1"}}}}`,
	})
	if n := len(Plan(src, base)); n != 1 {
		t.Fatalf("plan has %d settings, want the value once", n)
	}
	if r := Measure(src, base); r.Compared != 1 {
		t.Fatalf("compared %d items, want the value once", r.Compared)
	}
}

func TestPowerShellExecutionPolicyIsLabReserved(t *testing.T) {
	for _, c := range []struct {
		key, name string
		want      bool
	}{
		{`HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell`, "ExecutionPolicy", true},
		{`HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell`, "EnableScripts", true},
		{`HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging`, "EnableScriptBlockLogging", false},
		{`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, "ExecutionPolicy", false},
		{`HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`, "EnableVirtualizationBasedSecurity", true},
		{`HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity`, "Enabled", true},
		{`HKLM\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard`, "LsaCfgFlags", true},
		{`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, "LsaCfgFlags", true},
		{`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, "RunAsPPL", false},
	} {
		if got := labReserved(c.key, c.name); got != c.want {
			t.Errorf("labReserved(%q, %q) = %v, want %v", c.key, c.name, got, c.want)
		}
	}
}
