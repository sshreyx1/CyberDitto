package compliance

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
)

func factsWith(fields map[string]string) Facts {
	doc := asset.Document{SchemaVersion: "1", Fields: map[string]asset.Field{}}
	for cat, raw := range fields {
		doc.Fields[cat] = asset.Field{Source: cat, Value: json.RawMessage(raw)}
	}
	return NewFacts(doc, evalTime)
}

func controlByID(t *testing.T, id string) Control {
	t.Helper()
	for _, c := range Catalog() {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no control %s", id)
	return Control{}
}

func TestCommandLineAudit(t *testing.T) {
	c := controlByID(t, "CD-AUD-002")
	tree := func(v string) Facts {
		keys := `{}`
		if v != "" {
			keys = `{"` + jsonKey(keyAuditCmdLine) + `":{"ProcessCreationIncludeCmdLine_Enabled":{"type":"REG_DWORD","data":"` + v + `"}}}`
		}
		return factsWith(map[string]string{"registry.tree": `{"keys":` + keys + `}`})
	}
	for _, tc := range []struct {
		name string
		f    Facts
		want Status
	}{
		{"enabled", tree("0x1"), StatusPass},
		{"disabled", tree("0x0"), StatusFail},
		{"unset (Windows default: off)", tree(""), StatusFail},
		{"not collected", factsWith(nil), StatusUnknown},
		{"collector failed", NewFacts(asset.Document{SchemaVersion: "1", Fields: map[string]asset.Field{"registry.tree": {Source: "registry.tree", Error: "reg.exe failed"}}}, evalTime), StatusUnknown},
	} {
		if got := c.Check(tc.f); got.Status != tc.want {
			t.Errorf("%s: %s (%s), want %s", tc.name, got.Status, got.Reason, tc.want)
		}
	}
}

func TestDefenderEngines(t *testing.T) {
	c := controlByID(t, "CD-AV-003")
	prefs := func(raw string) Facts { return factsWith(map[string]string{"defender.preferences": raw}) }
	for _, tc := range []struct {
		name string
		f    Facts
		want Status
	}{
		{"all on", prefs(`{"disable_behavior_monitoring":false,"disable_script_scanning":false,"disable_ioav_protection":false}`), StatusPass},
		{"behaviour monitoring off", prefs(`{"disable_behavior_monitoring":true,"disable_script_scanning":false,"disable_ioav_protection":false}`), StatusFail},
		{"script scanning off", prefs(`{"disable_behavior_monitoring":false,"disable_script_scanning":true,"disable_ioav_protection":false}`), StatusFail},
		{"ioav off", prefs(`{"disable_behavior_monitoring":false,"disable_script_scanning":false,"disable_ioav_protection":true}`), StatusFail},
		{"older collector without the switches", prefs(`{"disable_realtime_monitoring":false,"asr_rules":[]}`), StatusUnknown},
		{"not collected", factsWith(nil), StatusUnknown},
	} {
		if got := c.Check(tc.f); got.Status != tc.want {
			t.Errorf("%s: %s (%s), want %s", tc.name, got.Status, got.Reason, tc.want)
		}
	}
}

func TestASRRuleControls(t *testing.T) {
	rules := map[string]string{
		"CD-ASR-002": ASRPsExecWMI,
		"CD-ASR-003": ASRWMIPersistence,
		"CD-ASR-004": ASRObfuscatedScripts,
		"CD-ASR-005": ASRVulnerableDrivers,
		"CD-ASR-006": ASRScriptDownloads,
		"CD-ASR-007": ASRCopiedSystemTools,
	}
	prefs := func(id string, action int) Facts {
		return factsWith(map[string]string{"defender.preferences": `{"asr_rules":[{"id":"` + id + `","action":` + strconv.Itoa(action) + `}]}`})
	}
	for controlID, guid := range rules {
		c := controlByID(t, controlID)
		for _, tc := range []struct {
			name string
			f    Facts
			want Status
		}{
			{"block", prefs(guid, 1), StatusPass},
			{"block, upper-case id", prefs(strings.ToUpper(guid), 1), StatusPass},
			{"audit", prefs(guid, 2), StatusFail},
			{"warn", prefs(guid, 6), StatusFail},
			{"off", prefs(guid, 0), StatusFail},
			{"only another rule configured", prefs(asrLSASS, 1), StatusFail},
			{"no rules", factsWith(map[string]string{"defender.preferences": `{"asr_rules":[]}`}), StatusFail},
			{"not collected", factsWith(nil), StatusUnknown},
		} {
			got := c.Check(tc.f)
			if got.Status != tc.want {
				t.Errorf("%s %s: %s (%s), want %s", controlID, tc.name, got.Status, got.Reason, tc.want)
			}
			if got.Status == StatusFail && got.Reason == "" {
				t.Errorf("%s %s: fail without a reason", controlID, tc.name)
			}
		}
	}
}
