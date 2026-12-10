package sigma

import (
	"reflect"
	"strings"
	"testing"
)

func rule(t *testing.T, detection string) *Rule {
	t.Helper()
	r, err := Parse("title: t\nid: 00000000-0000-0000-0000-000000000001\nlogsource:\n    product: windows\n    category: process_creation\ndetection:\n" + detection)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, detection)
	}
	return r
}

func TestMatchModifiersAndCase(t *testing.T) {
	cases := []struct {
		name, det string
		ev        Event
		want      bool
	}{
		{"equals is case-insensitive", "    s:\n        Image: 'C:\\Windows\\System32\\CMD.exe'\n    condition: s", Event{"Image": `c:\windows\system32\cmd.exe`}, true},
		{"equals is whole value", "    s:\n        Image: 'cmd.exe'\n    condition: s", Event{"Image": `C:\cmd.exe`}, false},
		{"endswith", "    s:\n        Image|endswith: '\\reg.exe'\n    condition: s", Event{"Image": `C:\Windows\System32\REG.EXE`}, true},
		{"endswith miss", "    s:\n        Image|endswith: '\\reg.exe'\n    condition: s", Event{"Image": `C:\Windows\System32\regedit.exe`}, false},
		{"startswith", "    s:\n        CommandLine|startswith: 'net '\n    condition: s", Event{"CommandLine": "NET user"}, true},
		{"contains any of list", "    s:\n        CommandLine|contains:\n            - 'sekurlsa'\n            - 'lsadump'\n    condition: s", Event{"CommandLine": "x LSADUMP::sam"}, true},
		{"contains all", "    s:\n        CommandLine|contains|all:\n            - 'save'\n            - 'hklm\\sam'\n    condition: s", Event{"CommandLine": `reg save HKLM\SAM c:\x`}, true},
		{"contains all, one missing", "    s:\n        CommandLine|contains|all:\n            - 'save'\n            - 'hklm\\system'\n    condition: s", Event{"CommandLine": `reg save HKLM\SAM c:\x`}, false},
		{"cased", "    s:\n        CommandLine|contains|cased: 'JAB'\n    condition: s", Event{"CommandLine": "-e jab"}, false},
		{"cased hit", "    s:\n        CommandLine|contains|cased: 'JAB'\n    condition: s", Event{"CommandLine": "-e JABc"}, true},
		{"absent field never matches a value", "    s:\n        CommandLine|contains: 'x'\n    condition: s", Event{"Image": "x"}, false},
		{"wildcard star", "    s:\n        CommandLine: '*\\Temp\\\\*.ps1'\n    condition: s", Event{"CommandLine": `C:\Users\a\AppData\Local\TEMP\run.ps1`}, true},
		{"backslash before a star escapes it", "    s:\n        CommandLine: '*\\Temp\\*.ps1'\n    condition: s", Event{"CommandLine": `C:\Temp\run.ps1`}, false},
		{"wildcard question", "    s:\n        Image|endswith: '\\net?.exe'\n    condition: s", Event{"Image": `C:\net1.exe`}, true},
		{"escaped star is literal", "    s:\n        CommandLine|contains: 'a\\*b'\n    condition: s", Event{"CommandLine": "xa*by"}, true},
		{"escaped star does not wildcard", "    s:\n        CommandLine|contains: 'a\\*b'\n    condition: s", Event{"CommandLine": "axxb"}, false},
		{"wildcard spans lines", "    s:\n        ScriptBlockText: 'a*b'\n    condition: s", Event{"ScriptBlockText": "a\r\nb"}, true},
		{"null matches absent", "    s:\n        ParentImage: null\n    condition: s", Event{"Image": "x"}, true},
		{"null matches empty", "    s:\n        ParentImage: null\n    condition: s", Event{"ParentImage": ""}, true},
		{"null misses a value", "    s:\n        ParentImage: null\n    condition: s", Event{"ParentImage": "x"}, false},
		{"empty string", "    s:\n        CommandLine: ''\n    condition: s", Event{"CommandLine": ""}, true},
		{"number", "    s:\n        EventID: 1116\n    condition: s", Event{"EventID": "1116"}, true},
		{"number list", "    s:\n        EventID:\n            - 1006\n            - 1117\n    condition: s", Event{"EventID": "1117"}, true},
		{"exists true", "    s:\n        CommandLine|exists: true\n    condition: s", Event{"CommandLine": ""}, true},
		{"exists false", "    s:\n        CommandLine|exists: false\n    condition: s", Event{"CommandLine": ""}, false},
		{"re is case-sensitive", "    s:\n        CommandLine|re: 'Invoke-[A-Z]+'\n    condition: s", Event{"CommandLine": "invoke-mimikatz"}, false},
		{"re with i", "    s:\n        CommandLine|re|i: 'invoke-[a-z]+'\n    condition: s", Event{"CommandLine": "x INVOKE-MIMIKATZ"}, true},
		{"re matches anywhere", "    s:\n        CommandLine|re: '\\s-enc\\s'\n    condition: s", Event{"CommandLine": "powershell -enc AAA"}, true},
		{"windash slash", "    s:\n        CommandLine|contains|windash: ' -all'\n    condition: s", Event{"CommandLine": "whoami /ALL"}, true},
		{"windash en dash", "    s:\n        CommandLine|contains|windash: ' -all'\n    condition: s", Event{"CommandLine": "whoami \u2013all"}, true},
		{"windash keeps other text", "    s:\n        CommandLine|contains|windash: ' -all'\n    condition: s", Event{"CommandLine": "whoami -priv"}, false},
		{"windash leaves inner dashes", "    s:\n        CommandLine|contains|windash: 'a-b'\n    condition: s", Event{"CommandLine": "a/b"}, false},
		{"map is AND", "    s:\n        Image|endswith: '\\net.exe'\n        CommandLine|contains: ' user'\n    condition: s", Event{"Image": `C:\net.exe`, "CommandLine": "net group"}, false},
		{"list of maps is OR", "    s:\n        - Image|endswith: '\\net.exe'\n        - OriginalFileName: 'net.exe'\n    condition: s", Event{"OriginalFileName": "NET.EXE"}, true},
		{"same field with two modifiers", "    s:\n        CommandLine|contains|all:\n            - 'comsvcs'\n            - 'full'\n        CommandLine|contains: 'MiniDump'\n    condition: s", Event{"CommandLine": "rundll32 comsvcs.dll, MiniDump 1 x full"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := rule(t, c.det).Match(c.ev); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestConditions(t *testing.T) {
	const searches = "    sel_a:\n        A: 'x'\n    sel_b:\n        B: 'x'\n    filter_c:\n        C: 'x'\n    _hidden:\n        D: 'x'\n"
	cases := []struct {
		cond string
		ev   Event
		want bool
	}{
		{"sel_a and sel_b", Event{"A": "x", "B": "x"}, true},
		{"sel_a and sel_b", Event{"A": "x"}, false},
		{"sel_a or sel_b", Event{"B": "x"}, true},
		{"sel_a and not filter_c", Event{"A": "x", "C": "x"}, false},
		{"sel_a and not filter_c", Event{"A": "x"}, true},
		{"1 of sel_*", Event{"B": "x"}, true},
		{"all of sel_*", Event{"B": "x"}, false},
		{"all of sel_*", Event{"A": "x", "B": "x"}, true},
		{"1 of sel_* and not 1 of filter_*", Event{"A": "x", "C": "x"}, false},
		{"not sel_a or sel_b", Event{"A": "x"}, false}, // not binds tighter than or
		{"not (sel_a or sel_b)", Event{"C": "x"}, true},
		{"sel_a or sel_b and filter_c", Event{"A": "x"}, true}, // and binds tighter than or
		{"(sel_a or sel_b) and filter_c", Event{"A": "x"}, false},
		{"all of them", Event{"A": "x", "B": "x", "C": "x"}, true}, // _hidden is not part of "them"
		{"1 of them", Event{"D": "x"}, false},
		{"_hidden", Event{"D": "x"}, true},
		{"sel_a AND NOT filter_c", Event{"A": "x"}, true},
	}
	for _, c := range cases {
		r := rule(t, searches+"    condition: "+c.cond+"\n")
		if got := r.Match(c.ev); got != c.want {
			t.Errorf("%q on %v: got %v, want %v", c.cond, c.ev, got, c.want)
		}
	}
	// A list of conditions: any may fire.
	r := rule(t, searches+"    condition:\n        - sel_a\n        - sel_b\n")
	if !r.Match(Event{"B": "x"}) {
		t.Error("condition list: second alternative did not fire")
	}
}

func TestUnsupportedIsSkippedNotGuessed(t *testing.T) {
	cases := map[string]string{
		"base64offset": "    s:\n        CommandLine|base64offset|contains: 'IEX'\n    condition: s",
		"aggregation":  "    s:\n        A: 'x'\n    condition: s | count() > 5",
		"keywords":     "    keywords:\n        - 'mimikatz'\n    condition: keywords",
		"timeframe":    "    s:\n        A: 'x'\n    timeframe: 5m\n    condition: s",
		"cidr":         "    s:\n        IP|cidr: '10.0.0.0/8'\n    condition: s",
		"lookahead re": "    s:\n        A|re: '(?!x)y'\n    condition: s",
		"2 of":         "    a:\n        A: 'x'\n    b:\n        B: 'x'\n    condition: 2 of them",
		"fieldref":     "    s:\n        A|fieldref: B\n    condition: s",
	}
	for name, det := range cases {
		_, err := Parse("title: t\nid: x\ndetection:\n" + det)
		if !IsUnsupported(err) {
			t.Errorf("%s: err = %v, want an UnsupportedError", name, err)
		}
	}
}

func TestMalformedRulesAreErrors(t *testing.T) {
	for name, det := range map[string]string{
		"undefined name":  "    s:\n        A: 'x'\n    condition: s and t",
		"no condition":    "    s:\n        A: 'x'\n",
		"unbalanced":      "    s:\n        A: 'x'\n    condition: (s",
		"of matches none": "    s:\n        A: 'x'\n    condition: 1 of filter_*",
		"trailing":        "    s:\n        A: 'x'\n    condition: s s",
	} {
		_, err := Parse("title: t\nid: x\ndetection:\n" + det)
		if err == nil || IsUnsupported(err) {
			t.Errorf("%s: err = %v, want a parse error", name, err)
		}
	}
	if _, err := Parse("title: t\ndetection:\n    s:\n        A: x\n    condition: s"); err == nil {
		t.Error("a rule without an id parsed")
	}
	if _, err := Parse(strings.Repeat("#", maxRuleBytes+1)); err == nil {
		t.Error("an oversized rule parsed")
	}
}

func TestFieldsAndCanMatchWith(t *testing.T) {
	r := rule(t, "    selection_img:\n        - Image|endswith: '\\certutil.exe'\n        - OriginalFileName: 'CertUtil.exe'\n    selection_cli:\n        CommandLine|contains: ' -encode '\n    filter:\n        ParentImage|endswith: '\\x.exe'\n    condition: all of selection_* and not filter\n")
	if got, want := r.Fields(), []string{"CommandLine", "Image", "OriginalFileName", "ParentImage"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("fields %v, want %v", got, want)
	}
	with := map[string]bool{"Image": true, "ParentImage": true, "CommandLine": true}
	without := map[string]bool{"Image": true, "ParentImage": true}
	if !r.CanMatchWith(with) {
		t.Error("should be able to match with command lines")
	}
	if r.CanMatchWith(without) {
		t.Error("can't match without command lines, yet said it could")
	}
	onlyHash := rule(t, "    s:\n        Hashes|contains: 'IMPHASH=ABC'\n    condition: s\n")
	if onlyHash.CanMatchWith(with) {
		t.Error("a hash-only rule can't match 4688 fields")
	}
	nullable := rule(t, "    s:\n        Image|endswith: '\\a.exe'\n        Description: null\n    condition: s\n")
	if !nullable.CanMatchWith(map[string]bool{"Image": true}) {
		t.Error("a null test on a missing field is satisfiable")
	}
}

func TestLongInputIsLinear(t *testing.T) {
	// A pathological value for a backtracking engine is ordinary for RE2.
	r := rule(t, "    s:\n        ScriptBlockText|re: '(a+)+$'\n    condition: s\n")
	long := strings.Repeat("a", 64<<10) + "!"
	if r.Match(Event{"ScriptBlockText": long}) {
		t.Fatal("matched")
	}
}
