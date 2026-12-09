// Package fidelity decides how a twin is made to match its source machine,
// and measures how well it did (MASTER_PLAN §4.3, §10 Phase 2: "ApplyConfig
// from snapshot, re-collect, Fidelity Score + known-gaps panel"). Pure.
//
// The plan is computed from a diff between the source snapshot and the
// twin's own baseline collection, so it only contains changes that are
// actually needed (including removing values the source doesn't have).
// The score is measured, never assumed: it compares the source snapshot
// with a second collection taken inside the twin after the plan ran.
package fidelity

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// Replicated categories are applied to the twin and scored.
var registryCategories = []string{
	"security.uac", "security.lsa", "remote.rdp", "logging.powershell",
	"network.smb", "remote.winrm", "security.autorun",
}

// Environment categories describe the (virtual) hardware and OS image; the
// twin can't be changed to match them but they are scored, because they
// change what an attack can do (Secure Boot, TPM, build).
var environmentCategories = []string{"boot.secure_boot", "os.version"}

// NotReplicated categories are reported as known gaps with a reason.
var NotReplicated = map[string]string{
	"accounts.local_admins":   "a count only; membership itself is replicated from accounts.local_groups",
	"updates.hotfixes":        "hotfix level follows the golden image, not the source",
	"software.installed":      "third-party software is not installed in the twin",
	"network.listening_ports": "listening services depend on software that isn't replicated",
	"tasks.scheduled":         "scheduled tasks are reported, not recreated (their programs aren't in the twin)",
	"security.bitlocker":      "disk encryption is not replicated (it does not change in-OS attack paths)",
	"security.tpm":            "the twin has a virtual TPM 2.0 regardless of the source hardware",
	"security.device_guard":   "virtualization-based security (memory integrity, Credential Guard) cannot run inside the lab's virtual machine, so the twin runs without it",
}

type registryValues struct {
	Present bool              `json:"present"`
	Values  map[string]string `json:"values"`
}

type firewallProfile struct {
	Name                  string `json:"Name"`
	Enabled               int    `json:"Enabled"`
	DefaultInboundAction  int    `json:"DefaultInboundAction"`
	DefaultOutboundAction int    `json:"DefaultOutboundAction"`
}

type defenderStatus struct {
	RealTimeProtectionEnabled bool `json:"RealTimeProtectionEnabled"`
	IoavProtectionEnabled     bool `json:"IoavProtectionEnabled"`
	NISEnabled                bool `json:"NISEnabled"`
}

func decode[T any](doc asset.Document, cat string) (T, bool) {
	var v T
	f, ok := doc.Fields[cat]
	if !ok || !f.Known() {
		return v, false
	}
	return v, json.Unmarshal(f.Value, &v) == nil
}

var dwordPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{1,8}$`)

// Plan returns the settings that move the twin (baseline) toward source.
// Categories unknown on either side are skipped; they show up as
// "unknown" in the score instead of being guessed.
func Plan(source, baseline asset.Document) []protocol.Setting {
	var out []protocol.Setting
	tree := treeIndex(source)
	for _, cat := range registryCategories {
		src, ok1 := decode[map[string]registryValues](source, cat)
		cur, ok2 := decode[map[string]registryValues](baseline, cat)
		if !ok1 || !ok2 {
			continue
		}
		for _, key := range sortedKeys(src) {
			if !protocol.RegistryPathAllowed(key) {
				continue
			}
			s, c := src[key], cur[key]
			for _, name := range sortedKeys(s.Values) {
				v := s.Values[name]
				if tree[strings.ToLower(key+`\`+name)] {
					continue
				}
				if c.Present && c.Values[name] == v {
					continue
				}
				typ := "REG_SZ"
				if dwordPattern.MatchString(v) {
					typ = "REG_DWORD"
				}
				out = append(out, protocol.Setting{Op: "registry_set", Path: key, Name: name, Type: typ, Value: v})
			}
			for _, name := range sortedKeys(c.Values) {
				if _, keep := s.Values[name]; !keep && c.Present && !tree[strings.ToLower(key+`\`+name)] {
					out = append(out, protocol.Setting{Op: "registry_delete", Path: key, Name: name})
				}
			}
		}
	}

	if src, ok := decode[[]firewallProfile](source, "firewall.profiles"); ok {
		cur, _ := decode[[]firewallProfile](baseline, "firewall.profiles")
		curBy := map[string]firewallProfile{}
		for _, p := range cur {
			curBy[p.Name] = p
		}
		for _, p := range src {
			c, had := curBy[p.Name]
			if had && c == p {
				continue
			}
			s := protocol.Setting{Op: "firewall_profile", Profile: p.Name}
			if en, ok := gpoBool(p.Enabled); ok {
				s.Enabled = &en
			}
			s.DefaultInbound, s.DefaultOutbound = action(p.DefaultInboundAction), action(p.DefaultOutboundAction)
			switch p.Name {
			case "Domain", "Private", "Public":
				out = append(out, s)
			}
		}
	}

	_, prefs := decode[json.RawMessage](source, "defender.preferences")
	if src, ok := decode[defenderStatus](source, "defender.status"); ok && !prefs {
		cur, curOK := decode[defenderStatus](baseline, "defender.status")
		pref := func(name string, want, have bool) {
			if !curOK || want != have {
				out = append(out, protocol.Setting{Op: "defender_pref", Name: name, Value: fmt.Sprint(want)})
			}
		}
		pref("RealTimeProtectionEnabled", src.RealTimeProtectionEnabled, cur.RealTimeProtectionEnabled)
		pref("IoavProtectionEnabled", src.IoavProtectionEnabled, cur.IoavProtectionEnabled)
		pref("NISEnabled", src.NISEnabled, cur.NISEnabled)
	}
	return append(out, planExtended(source, baseline)...)
}

func gpoBool(v int) (bool, bool) {
	switch v {
	case 0:
		return false, true
	case 1:
		return true, true
	}
	return false, false
}

func action(v int) string {
	switch v {
	case 2:
		return "Allow"
	case 4:
		return "Block"
	case 0:
		return "NotConfigured"
	}
	return ""
}

// Status of one compared item.
type Status string

const (
	Match         Status = "match"
	Mismatch      Status = "mismatch"
	Unknown       Status = "unknown"
	NotReplicable Status = "not_replicated"
)

type Item struct {
	Category string `json:"category"`
	Setting  string `json:"setting"`
	Source   string `json:"source"`
	Twin     string `json:"twin"`
	Status   Status `json:"status"`
}

type Gap struct {
	Category string `json:"category"`
	Reason   string `json:"reason"`
}

// Report is the measured fidelity of one twin.
type Report struct {
	// Score is matched / compared × 100, or nil when nothing could be
	// compared (never a made-up number).
	Score    *float64 `json:"score"`
	Matched  int      `json:"matched"`
	Compared int      `json:"compared"`
	Items    []Item   `json:"items"`
	Gaps     []Gap    `json:"known_gaps"`
	// PlanSize and PlanFailures describe the apply step.
	PlanSize     int `json:"plan_size"`
	PlanFailures int `json:"plan_failures"`
	// PlanErrors samples why Windows refused settings.
	PlanErrors []string `json:"plan_errors,omitempty"`
	// Categories summarise each category; Items keeps every difference
	// but only the first matches of large categories.
	Categories []CategoryScore `json:"categories,omitempty"`
}

type CategoryScore struct {
	Category string `json:"category"`
	Matched  int    `json:"matched"`
	Compared int    `json:"compared"`
	Unknown  int    `json:"unknown,omitempty"`
}

func (r *Report) addCategory(cat string, st Status) {
	i := len(r.Categories) - 1
	for j := range r.Categories {
		if r.Categories[j].Category == cat {
			i = j
			break
		}
	}
	if i < 0 || r.Categories[i].Category != cat {
		r.Categories = append(r.Categories, CategoryScore{Category: cat})
		i = len(r.Categories) - 1
	}
	c := &r.Categories[i]
	switch st {
	case Unknown:
		c.Unknown++
	case Match:
		c.Matched++
		c.Compared++
	default:
		c.Compared++
	}
}

// Measure compares the source snapshot with the twin's post-apply snapshot.
func Measure(source, twin asset.Document) Report {
	var r Report
	shown := map[string]int{}
	add := func(cat, setting, s, t string, known bool) Status {
		st := Match
		switch {
		case !known:
			st = Unknown
		case s != t:
			st = Mismatch
		}
		if st != Match || shown[cat] < maxMatchedItems {
			r.Items = append(r.Items, Item{Category: cat, Setting: setting, Source: s, Twin: t, Status: st})
			if st == Match {
				shown[cat]++
			}
		}
		r.addCategory(cat, st)
		if st != Unknown {
			r.Compared++
			if st == Match {
				r.Matched++
			}
		}
		return st
	}
	tree := treeIndex(source)

	for _, cat := range registryCategories {
		src, ok1 := decode[map[string]registryValues](source, cat)
		tw, ok2 := decode[map[string]registryValues](twin, cat)
		if !ok1 || !ok2 {
			add(cat, "(category)", known(source, cat), known(twin, cat), false)
			continue
		}
		names := map[string]bool{}
		for key, v := range src {
			for n := range v.Values {
				names[key+`\`+n] = true
			}
		}
		for key, v := range tw {
			for n := range v.Values {
				names[key+`\`+n] = true
			}
		}
		for _, kn := range sortedKeys(names) {
			i := strings.LastIndex(kn, `\`)
			key, n := kn[:i], kn[i+1:]
			if tree[strings.ToLower(kn)] {
				continue
			}
			add(cat, kn, regValue(src[key], n), regValue(tw[key], n), true)
		}
	}

	if src, ok := decode[[]firewallProfile](source, "firewall.profiles"); ok {
		tw, tok := decode[[]firewallProfile](twin, "firewall.profiles")
		twBy := map[string]firewallProfile{}
		for _, p := range tw {
			twBy[p.Name] = p
		}
		for _, p := range src {
			t, has := twBy[p.Name]
			k := tok && has
			add("firewall.profiles", p.Name+".Enabled", fmt.Sprint(p.Enabled), fmt.Sprint(t.Enabled), k)
			add("firewall.profiles", p.Name+".DefaultInboundAction", fmt.Sprint(p.DefaultInboundAction), fmt.Sprint(t.DefaultInboundAction), k)
			add("firewall.profiles", p.Name+".DefaultOutboundAction", fmt.Sprint(p.DefaultOutboundAction), fmt.Sprint(t.DefaultOutboundAction), k)
		}
	} else {
		add("firewall.profiles", "(category)", known(source, "firewall.profiles"), known(twin, "firewall.profiles"), false)
	}

	if src, ok := decode[defenderStatus](source, "defender.status"); ok {
		tw, tok := decode[defenderStatus](twin, "defender.status")
		add("defender.status", "RealTimeProtectionEnabled", fmt.Sprint(src.RealTimeProtectionEnabled), fmt.Sprint(tw.RealTimeProtectionEnabled), tok)
		add("defender.status", "IoavProtectionEnabled", fmt.Sprint(src.IoavProtectionEnabled), fmt.Sprint(tw.IoavProtectionEnabled), tok)
		add("defender.status", "NISEnabled", fmt.Sprint(src.NISEnabled), fmt.Sprint(tw.NISEnabled), tok)
	} else {
		add("defender.status", "(category)", known(source, "defender.status"), known(twin, "defender.status"), false)
	}

	if src, ok := decode[map[string]registryValues](source, "boot.secure_boot"); ok {
		tw, tok := decode[map[string]registryValues](twin, "boot.secure_boot")
		for key, v := range src {
			add("boot.secure_boot", "UEFISecureBootEnabled", regValue(v, "UEFISecureBootEnabled"), regValue(tw[key], "UEFISecureBootEnabled"), tok)
		}
	}
	type osv struct {
		CurrentBuild string `json:"current_build"`
	}
	if src, ok := decode[osv](source, "os.version"); ok {
		tw, tok := decode[osv](twin, "os.version")
		add("os.version", "current_build", src.CurrentBuild, tw.CurrentBuild, tok)
	}

	measureExtended(source, twin, &r, add)

	for _, cat := range sortedKeys(NotReplicated) {
		if _, collected := source.Fields[cat]; collected {
			r.Gaps = append(r.Gaps, Gap{Category: cat, Reason: NotReplicated[cat]})
		}
	}
	if _, collected := source.Fields["registry.tree"]; collected {
		r.Gaps = append(r.Gaps, Gap{Category: "registry.tree", Reason: LabReservedGap})
	}
	if r.Compared > 0 {
		s := float64(r.Matched) / float64(r.Compared) * 100
		s = float64(int(s*100+0.5)) / 100
		r.Score = &s
	}
	return r
}

func regValue(v registryValues, name string) string {
	if !v.Present {
		return "(key absent)"
	}
	if val, ok := v.Values[name]; ok {
		return val
	}
	return "(not set)"
}

func known(doc asset.Document, cat string) string {
	f, ok := doc.Fields[cat]
	switch {
	case !ok:
		return "(not collected)"
	case !f.Known():
		return "(unknown: " + f.Error + ")"
	}
	return "(collected)"
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Categories for docs/tests.
func ReplicatedCategories() []string {
	out := append(append([]string{}, registryCategories...), "firewall.profiles", "defender.status")
	for _, f := range facets() {
		out = append(out, f.cat)
	}
	return out
}

func EnvironmentCategories() []string { return append([]string{}, environmentCategories...) }
