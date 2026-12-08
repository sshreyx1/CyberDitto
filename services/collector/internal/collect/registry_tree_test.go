package collect

import (
	"context"
	"errors"
	"strings"
	"testing"
)

var sampleTree = "\r\nHKEY_LOCAL_MACHINE\\SOFTWARE\\Policies\\Microsoft\\Windows\\WindowsUpdate\r\n" +
	"    NoAutoUpdate    REG_DWORD    0x1\r\n" +
	"    WUServer    REG_SZ    http://wsus.example\r\n" +
	"    Empty Value    REG_SZ    \r\n" +
	"    ProxyPassword    REG_SZ    hunter2\r\n" +
	"\r\n" +
	"HKEY_LOCAL_MACHINE\\SOFTWARE\\Policies\\Microsoft\\Windows\\WindowsUpdate\\AU\r\n" +
	"\r\n" +
	"HKEY_LOCAL_MACHINE\\SOFTWARE\\Policies\\Microsoft\\Big\r\n" +
	"    Blob    REG_BINARY    " + strings.Repeat("ab", 100) + "\r\n" +
	"    Security Packages    REG_MULTI_SZ    \"\"\\0wsauth\r\n"

func TestParseRegTree_KeysValuesAndSpaces(t *testing.T) {
	got := ParseRegTree([]byte(sampleTree))
	wu := got[`HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`]
	if wu["NoAutoUpdate"] != (RegValue{Type: "REG_DWORD", Data: "0x1"}) {
		t.Errorf("NoAutoUpdate = %+v", wu["NoAutoUpdate"])
	}
	if v, ok := wu["Empty Value"]; !ok || v.Data != "" || v.Type != "REG_SZ" {
		t.Errorf("an empty REG_SZ with a spaced name must parse: %+v %v", v, ok)
	}
	if _, ok := got[`HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU`]; !ok {
		t.Error("a key with no values must still be listed")
	}
	if got[`HKLM\SOFTWARE\Policies\Microsoft\Big`]["Security Packages"].Type != "REG_MULTI_SZ" {
		t.Error("multi-word value names must parse")
	}
}

type fakeTree struct {
	out  map[string]string
	errs map[string]error
	asks []string
}

func (f *fakeTree) QueryTree(_ context.Context, key string, recursive bool) ([]byte, error) {
	f.asks = append(f.asks, key)
	if err, ok := f.errs[key]; ok {
		return []byte(f.out[key]), err
	}
	o, ok := f.out[key]
	if !ok {
		return nil, ErrKeyNotFound
	}
	return []byte(o), nil
}

func TestRegistryTreeCollector_FiltersSecretsBlobsAndUnlistedValues(t *testing.T) {
	r := &fakeTree{out: map[string]string{
		`HKLM\SOFTWARE\Policies`: sampleTree,
		`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`: "\r\nHKEY_LOCAL_MACHINE\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion\\Winlogon\r\n" +
			"    CachedLogonsCount    REG_SZ    10\r\n    DefaultPassword    REG_SZ    secret\r\n    Shell    REG_SZ    explorer.exe\r\n" +
			"\r\nHKEY_LOCAL_MACHINE\\SOFTWARE\\Microsoft\\Windows NT\\CurrentVersion\\Winlogon\\GPExtensions\r\n",
	}}
	c := RegistryTreeCollector{Reader: r, Roots: []TreeRoot{
		{Key: `HKLM\SOFTWARE\Policies`, Recursive: true},
		{Key: `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`, Values: []string{"CachedLogonsCount", "AutoAdminLogon"}},
		{Key: `HKLM\SOFTWARE\Missing`},
	}}
	got, err := c.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tree := got.(RegistryTree)
	wu := tree.Keys[`HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate`]
	if _, leaked := wu["ProxyPassword"]; leaked {
		t.Error("a value named like a password must never be collected")
	}
	if _, ok := tree.Keys[`HKLM\SOFTWARE\Policies\Microsoft\Big`]["Blob"]; ok {
		t.Error("large binary values must be dropped")
	}
	wl := tree.Keys[`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`]
	if len(wl) != 1 || wl["CachedLogonsCount"].Data != "10" {
		t.Errorf("Winlogon must keep only listed values, got %+v", wl)
	}
	if _, ok := tree.Keys[`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon\GPExtensions`]; ok {
		t.Error("a non-recursive root must not report its subkeys")
	}
	if len(tree.AbsentRoots) != 1 || tree.AbsentRoots[0] != `HKLM\SOFTWARE\Missing` {
		t.Errorf("absent roots = %v", tree.AbsentRoots)
	}
}

func TestRegistryTreeCollector_PartialReadIsRecordedNotHidden(t *testing.T) {
	r := &fakeTree{
		out:  map[string]string{`HKLM\A`: "\r\nHKEY_LOCAL_MACHINE\\A\r\n    X    REG_DWORD    0x1\r\n"},
		errs: map[string]error{`HKLM\A`: errors.New("reg query: Access is denied.")},
	}
	got, err := RegistryTreeCollector{Reader: r, Roots: []TreeRoot{{Key: `HKLM\A`, Recursive: true}}}.Collect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	tree := got.(RegistryTree)
	if tree.Keys[`HKLM\A`]["X"].Data != "0x1" || len(tree.Errors) != 1 {
		t.Errorf("readable part must be kept and the error recorded: %+v", tree)
	}
}

func TestRegistryTreeCollector_NothingReadableIsUnknown(t *testing.T) {
	r := &fakeTree{errs: map[string]error{`HKLM\A`: errors.New("denied")}}
	if _, err := (RegistryTreeCollector{Reader: r, Roots: []TreeRoot{{Key: `HKLM\A`}}}).Collect(context.Background()); err == nil {
		t.Fatal("when no root can be read the category must be unknown")
	}
}

func TestExtendedCollectors_DecodeRealShapes(t *testing.T) {
	cases := map[string]string{
		"firewall.rules":        `{"ports_readable":false,"rules":[{"name":"R1","display_name":"Rule","group":"","enabled":true,"direction":"Inbound","action":"Allow","profile":"Any","protocol":"TCP","local_ports":"445"}]}`,
		"defender.preferences":  `{"disable_realtime_monitoring":false,"maps_reporting":2,"asr_rules":[{"id":"9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2","action":1}],"exclusions_readable":false,"exclusion_paths":[]}`,
		"accounts.local_groups": `[{"sid":"S-1-5-32-544","members":[{"name":"alice","local":true,"source":"Local","class":"User","sid":""}],"error":""}]`,
		"security.policy":       `{"system_access":{"MinimumPasswordLength":"0"},"privilege_rights":{"SeDebugPrivilege":"*S-1-5-32-544"}}`,
		"audit.policy":          `[{"subcategory":"Process Creation","guid":"0cce922b-69ae-11d9-bed3-505054503030","value":0}]`,
	}
	for _, c := range extendedCollectors(nil) {
		out, ok := cases[c.ID()]
		if !ok {
			continue
		}
		ps := &fakePowerShell{output: []byte(out)}
		var col Collector
		switch x := c.(type) {
		case psJSONCollector[FirewallRules]:
			x.Runner = ps
			col = x
		case psJSONCollector[DefenderPreferences]:
			x.Runner = ps
			col = x
		case psJSONCollector[[]LocalGroup]:
			x.Runner = ps
			col = x
		case psJSONCollector[SecurityPolicy]:
			x.Runner = ps
			col = x
		case psJSONCollector[[]AuditSubcategory]:
			x.Runner = ps
			col = x
		default:
			t.Fatalf("unexpected collector type for %s", c.ID())
		}
		if _, err := col.Collect(context.Background()); err != nil {
			t.Errorf("%s: %v", c.ID(), err)
		}
	}
	got, _ := psJSONCollector[SecurityPolicy]{Runner: &fakePowerShell{output: []byte(cases["security.policy"])}}.Collect(context.Background())
	if sp := got.(SecurityPolicy); len(sp.PrivilegeRights["SeDebugPrivilege"]) != 1 {
		t.Errorf("a single right holder must decode as a one-element list: %+v", sp)
	}
}
