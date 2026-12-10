package fidelity

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// entry is one comparable item of a facet: its rendered value, and the
// setting that makes the twin match it (nil when it can't be applied).
type entry struct {
	value string
	set   *protocol.Setting
	// note explains why set is nil (reported as a gap when it differs).
	note string
}

// facet is one replicated category beyond the legacy registry ones.
type facet struct {
	cat  string
	read func(doc asset.Document) (map[string]entry, bool)
	// both: compare only items both sides have; items only the source has
	// are summarised as a gap with this note (e.g. services whose software
	// isn't installed in the twin).
	both string
	// twinOnly: compare items only the twin has too (they are differences
	// the plan should remove), using remove to build that setting.
	twinOnly bool
	remove   func(key string, twin entry) *protocol.Setting
}

func facets() []facet {
	return []facet{
		{cat: "registry.tree", read: readRegistryTree, twinOnly: true, remove: removeRegistryValue},
		{cat: "services", read: readServices, both: "services whose software is not installed in the twin"},
		{cat: "firewall.rules", read: readFirewallRules, both: "firewall rules the twin has no copy of and can't create (their ports couldn't be read)"},
		{cat: "defender.preferences", read: readDefender, twinOnly: true, remove: removeDefender},
		{cat: "security.policy", read: readSecurityPolicy, twinOnly: true, remove: removeRight},
		{cat: "audit.policy", read: readAudit, twinOnly: true},
		{cat: "accounts.local_users", read: readUsers, twinOnly: true, remove: removeUser},
		{cat: "accounts.local_groups", read: readGroups, twinOnly: true, remove: removeMember},
		{cat: "network.shares", read: readShares},
		{cat: "windows.features", read: readFeatures},
		{cat: "system.mitigations", read: readMitigations},
		{cat: "applocker.policy", read: readAppLocker},
	}
}

// valid returns s if the lab would accept it, or nil and the reason.
func valid(s protocol.Setting) (*protocol.Setting, string) {
	if err := s.Validate(); err != nil {
		return nil, err.Error()
	}
	return &s, ""
}

func with(e entry, s protocol.Setting) entry {
	e.set, e.note = valid(s)
	return e
}

// planFacet returns the settings that move cur toward src.
func planFacet(f facet, src, cur map[string]entry, curOK bool) []protocol.Setting {
	var out []protocol.Setting
	for _, k := range sortedKeys(src) {
		s := src[k]
		c, has := cur[k]
		if f.both != "" && curOK && !has {
			continue
		}
		if has && c.value == s.value {
			continue
		}
		if s.set != nil {
			out = append(out, *s.set)
		}
	}
	if f.twinOnly && f.remove != nil && curOK {
		for _, k := range sortedKeys(cur) {
			if _, keep := src[k]; keep {
				continue
			}
			if r := f.remove(k, cur[k]); r != nil {
				if v, _ := valid(*r); v != nil {
					out = append(out, *v)
				}
			}
		}
	}
	return dedupeKeyDeletes(out)
}

// dedupeKeyDeletes drops deletes of keys whose parent key is deleted too.
func dedupeKeyDeletes(in []protocol.Setting) []protocol.Setting {
	var dels []string
	for _, s := range in {
		if s.Op == protocol.OpRegistryKeyDelete {
			dels = append(dels, strings.ToLower(s.Path))
		}
	}
	if len(dels) == 0 {
		return in
	}
	under := func(p string) bool {
		p = strings.ToLower(p)
		for _, d := range dels {
			if strings.HasPrefix(p, d+`\`) {
				return true
			}
		}
		return false
	}
	out := in[:0]
	for _, s := range in {
		if (s.Op == protocol.OpRegistryKeyDelete || s.Op == protocol.OpRegistryDelete) && under(s.Path) {
			continue
		}
		out = append(out, s)
	}
	return out
}

// ---- registry.tree --------------------------------------------------------

type regTree struct {
	Keys map[string]map[string]struct {
		Type string `json:"type"`
		Data string `json:"data"`
	} `json:"keys"`
}

// volatileRegistry are values that differ on every machine or boot, or
// name installed packages; they say nothing about posture and copying them
// could break the twin.
var volatileRegistry = map[string]bool{
	"lsapid": true, "glasssessionid": true, "snapshotmonitors": true, "producttype": true,
	"samconnectedaccountsexist": true, "ispplautoenabled": true,
	"security packages": true, "authentication packages": true, "notification packages": true,
	"securityproviders": true,
}

// labReserved are settings the twin keeps at its own value because the lab
// depends on them: the golden image starts the agent with a PowerShell
// launcher, which a copied execution policy could block; and
// virtualization-based security (VBS, memory integrity, Credential Guard)
// would make the twin start Windows' own hypervisor inside the lab VM at
// its next boot, which stalls it for longer than any job may run.
func labReserved(key, name string) bool {
	if strings.Contains(strings.ToLower(key), `\powershell`) &&
		(strings.EqualFold(name, "ExecutionPolicy") || strings.EqualFold(name, "EnableScripts")) {
		return true
	}
	return protocol.StartsVBS(key, name)
}

// LabReservedGap explains the settings labReserved leaves out.
const LabReservedGap = "PowerShell execution policy and virtualization-based security (memory integrity, Credential Guard) are not copied: the lab agent's launcher needs PowerShell, and VBS cannot run inside the lab's virtual machine"

func volatileName(name string) bool {
	n := strings.ToLower(name)
	return volatileRegistry[n] || strings.HasPrefix(n, "servicedll") || strings.HasPrefix(n, "guid")
}

const keyMarker = "(key)"

func readRegistryTree(doc asset.Document) (map[string]entry, bool) {
	t, ok := decode[regTree](doc, "registry.tree")
	if !ok {
		return nil, false
	}
	out := map[string]entry{}
	for key, vals := range t.Keys {
		if protocol.StartsVBS(key, "") {
			continue
		}
		if len(vals) == 0 {
			out[key+`\`+keyMarker] = with(entry{value: "present"}, protocol.Setting{Op: protocol.OpRegistryKey, Path: key})
			continue
		}
		for name, v := range vals {
			if volatileName(name) || labReserved(key, name) {
				continue
			}
			e := entry{value: v.Type + " " + v.Data}
			switch {
			case v.Type == "REG_MULTI_SZ" && strings.Contains(v.Data, `""`):
				e.note = "multi-string value with empty strings can't be written by reg.exe"
			default:
				e = with(e, protocol.Setting{Op: protocol.OpRegistrySet, Path: key, Name: name, Type: v.Type, Value: v.Data})
			}
			out[key+`\`+name] = e
		}
	}
	return out, true
}

func splitKey(k string) (string, string) {
	i := strings.LastIndex(k, `\`)
	return k[:i], k[i+1:]
}

func removeRegistryValue(k string, _ entry) *protocol.Setting {
	key, name := splitKey(k)
	if name == keyMarker || strings.HasPrefix(strings.ToLower(key), `hklm\software\policies\`) {
		// A policy key the source doesn't have at all: remove the key.
		return &protocol.Setting{Op: protocol.OpRegistryKeyDelete, Path: key}
	}
	return &protocol.Setting{Op: protocol.OpRegistryDelete, Path: key, Name: name}
}

// ---- services -------------------------------------------------------------

// perUserService matches per-session service instances such as
// CDPUserSvc_4f1a2: their suffix differs on every machine.
var perUserService = regexp.MustCompile(`_[0-9a-fA-F]{4,}$`)

var startTypes = map[int]string{0: "boot", 1: "system", 2: "automatic", 3: "manual", 4: "disabled"}

func readServices(doc asset.Document) (map[string]entry, bool) {
	var svcs []struct {
		Name      string `json:"Name"`
		StartType int    `json:"StartType"`
	}
	f, ok := doc.Fields["services"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &svcs) != nil {
		return nil, false
	}
	out := map[string]entry{}
	for _, s := range svcs {
		if perUserService.MatchString(s.Name) {
			continue
		}
		e := entry{value: startTypes[s.StartType]}
		if s.StartType >= 2 && s.StartType <= 4 {
			e = with(e, protocol.Setting{Op: protocol.OpServiceStart, Name: s.Name, Value: strconv.Itoa(s.StartType)})
		} else {
			e.note = "boot and system drivers are not changed"
		}
		out[strings.ToLower(s.Name)] = e
	}
	return out, true
}

// ---- firewall.rules -------------------------------------------------------

type fwRules struct {
	PortsReadable bool `json:"ports_readable"`
	Rules         []struct {
		Name        string          `json:"name"`
		DisplayName string          `json:"display_name"`
		Enabled     bool            `json:"enabled"`
		Direction   string          `json:"direction"`
		Action      string          `json:"action"`
		Profile     string          `json:"profile"`
		Protocol    string          `json:"protocol"`
		LocalPorts  json.RawMessage `json:"local_ports"`
	} `json:"rules"`
}

func lenientList(raw json.RawMessage) []string {
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	var one string
	if json.Unmarshal(raw, &one) == nil && one != "" {
		return []string{one}
	}
	return nil
}

func readFirewallRules(doc asset.Document) (map[string]entry, bool) {
	fr, ok := decode[fwRules](doc, "firewall.rules")
	if !ok {
		return nil, false
	}
	out := map[string]entry{}
	for _, r := range fr.Rules {
		if r.Name == "" || strings.HasPrefix(r.Name, "CyberDitto-") {
			continue
		}
		en := r.Enabled
		e := entry{value: fmt.Sprintf("enabled=%v action=%s", r.Enabled, r.Action)}
		s := protocol.Setting{Op: protocol.OpFirewallRule, Name: r.Name, Enabled: &en, Action: r.Action}
		if fr.PortsReadable {
			s.Create, s.DisplayName, s.Direction, s.Profile, s.Protocol = true, r.DisplayName, r.Direction, r.Profile, r.Protocol
			s.LocalPorts = lenientList(r.LocalPorts)
			if s.Protocol == "" {
				s.Protocol = "Any"
			}
		}
		e = with(e, s)
		if e.set == nil && s.Create {
			// Could not be recreated as is: still switch it if it exists.
			s.Create, s.DisplayName, s.Direction, s.Profile, s.Protocol, s.LocalPorts = false, "", "", "", "", nil
			e = with(e, s)
		}
		out[r.Name] = e
	}
	return out, true
}

// ---- defender.preferences -------------------------------------------------

type defenderPrefs struct {
	DisableRealtimeMonitoring        bool `json:"disable_realtime_monitoring"`
	DisableBehaviorMonitoring        bool `json:"disable_behavior_monitoring"`
	DisableIOAVProtection            bool `json:"disable_ioav_protection"`
	DisableScriptScanning            bool `json:"disable_script_scanning"`
	DisableBlockAtFirstSeen          bool `json:"disable_block_at_first_seen"`
	DisableIntrusionPreventionSystem bool `json:"disable_intrusion_prevention_system"`
	MAPSReporting                    int  `json:"maps_reporting"`
	SubmitSamplesConsent             int  `json:"submit_samples_consent"`
	PUAProtection                    int  `json:"pua_protection"`
	EnableNetworkProtection          int  `json:"enable_network_protection"`
	EnableControlledFolderAccess     int  `json:"enable_controlled_folder_access"`
	CloudBlockLevel                  int  `json:"cloud_block_level"`
	ASRRules                         []struct {
		ID     string `json:"id"`
		Action int    `json:"action"`
	} `json:"asr_rules"`
	ExclusionsReadable  bool            `json:"exclusions_readable"`
	ExclusionPaths      json.RawMessage `json:"exclusion_paths"`
	ExclusionExtensions json.RawMessage `json:"exclusion_extensions"`
	ExclusionProcesses  json.RawMessage `json:"exclusion_processes"`
}

func readDefender(doc asset.Document) (map[string]entry, bool) {
	d, ok := decode[defenderPrefs](doc, "defender.preferences")
	if !ok {
		return nil, false
	}
	out := map[string]entry{}
	b := func(name string, v bool) {
		out[name] = with(entry{value: fmt.Sprint(v)}, protocol.Setting{Op: protocol.OpDefenderSet, Name: name, Value: fmt.Sprint(v)})
	}
	n := func(name string, v int) {
		out[name] = with(entry{value: fmt.Sprint(v)}, protocol.Setting{Op: protocol.OpDefenderSet, Name: name, Value: fmt.Sprint(v)})
	}
	b("DisableRealtimeMonitoring", d.DisableRealtimeMonitoring)
	b("DisableBehaviorMonitoring", d.DisableBehaviorMonitoring)
	b("DisableIOAVProtection", d.DisableIOAVProtection)
	b("DisableScriptScanning", d.DisableScriptScanning)
	b("DisableBlockAtFirstSeen", d.DisableBlockAtFirstSeen)
	b("DisableIntrusionPreventionSystem", d.DisableIntrusionPreventionSystem)
	n("MAPSReporting", d.MAPSReporting)
	n("SubmitSamplesConsent", d.SubmitSamplesConsent)
	n("PUAProtection", d.PUAProtection)
	n("EnableNetworkProtection", d.EnableNetworkProtection)
	n("EnableControlledFolderAccess", d.EnableControlledFolderAccess)
	n("CloudBlockLevel", d.CloudBlockLevel)
	for _, r := range d.ASRRules {
		id := strings.ToLower(r.ID)
		out["asr:"+id] = with(entry{value: fmt.Sprint(r.Action)}, protocol.Setting{Op: protocol.OpDefenderASR, Name: id, Value: fmt.Sprint(r.Action)})
	}
	if d.ExclusionsReadable {
		for kind, raw := range map[string]json.RawMessage{"path": d.ExclusionPaths, "extension": d.ExclusionExtensions, "process": d.ExclusionProcesses} {
			for _, v := range lenientList(raw) {
				if strings.EqualFold(v, `C:\CyberDitto\agent.exe`) {
					continue
				}
				out["exclusion:"+kind+":"+strings.ToLower(v)] = with(entry{value: "present"}, protocol.Setting{Op: protocol.OpDefenderExclusion, Name: kind, Value: v})
			}
		}
	}
	return out, true
}

func removeDefender(k string, _ entry) *protocol.Setting {
	if id, ok := strings.CutPrefix(k, "asr:"); ok {
		return &protocol.Setting{Op: protocol.OpDefenderASR, Name: id, Value: "0"}
	}
	return nil // exclusions the twin adds are kept (there is no removal op)
}

// ---- security.policy ------------------------------------------------------

type secPolicy struct {
	SystemAccess    map[string]string          `json:"system_access"`
	PrivilegeRights map[string]json.RawMessage `json:"privilege_rights"`
}

func readSecurityPolicy(doc asset.Document) (map[string]entry, bool) {
	p, ok := decode[secPolicy](doc, "security.policy")
	if !ok {
		return nil, false
	}
	out := map[string]entry{}
	for k, v := range p.SystemAccess {
		if !protocol.SystemAccessKeys[k] {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		out["access:"+k] = with(entry{value: v}, protocol.Setting{Op: protocol.OpSecurityPolicy, Section: "System Access", Name: k, Value: v})
	}
	for right, raw := range p.PrivilegeRights {
		holders := lenientList(raw)
		sort.Strings(holders)
		var usable []string
		external := 0
		for _, h := range holders {
			if h == "external" {
				external++
				continue
			}
			usable = append(usable, h)
		}
		e := with(entry{value: strings.Join(holders, ",")}, protocol.Setting{Op: protocol.OpSecurityPolicy, Section: "Privilege Rights", Name: right, Value: strings.Join(usable, ",")})
		if external > 0 && e.set != nil {
			e.note = fmt.Sprintf("%d domain or cloud account(s) holding this right can't exist in the twin", external)
		}
		out["right:"+right] = e
	}
	return out, true
}

func removeRight(k string, _ entry) *protocol.Setting {
	if right, ok := strings.CutPrefix(k, "right:"); ok {
		return &protocol.Setting{Op: protocol.OpSecurityPolicy, Section: "Privilege Rights", Name: right, Value: ""}
	}
	return nil
}

// ---- audit.policy ---------------------------------------------------------

var auditValues = map[int]string{0: "no auditing", 1: "success", 2: "failure", 3: "success and failure"}

func readAudit(doc asset.Document) (map[string]entry, bool) {
	var subs []struct {
		GUID  string `json:"guid"`
		Value int    `json:"value"`
	}
	f, ok := doc.Fields["audit.policy"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &subs) != nil {
		return nil, false
	}
	out := map[string]entry{}
	for _, s := range subs {
		g := strings.ToLower(strings.Trim(s.GUID, "{}"))
		out[g] = with(entry{value: auditValues[s.Value]}, protocol.Setting{Op: protocol.OpAuditPolicy, Name: g, Value: strconv.Itoa(s.Value)})
	}
	return out, true
}

// ---- accounts -------------------------------------------------------------

func readUsers(doc asset.Document) (map[string]entry, bool) {
	var users []struct {
		Name                 string `json:"name"`
		Enabled              bool   `json:"enabled"`
		RID                  int    `json:"rid"`
		PasswordNeverExpires bool   `json:"password_never_expires"`
	}
	f, ok := doc.Fields["accounts.local_users"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &users) != nil {
		return nil, false
	}
	out := map[string]entry{}
	for _, u := range users {
		en, pne := u.Enabled, u.PasswordNeverExpires
		val := fmt.Sprintf("enabled=%v password_never_expires=%v", en, pne)
		switch {
		case u.RID == 500 || u.RID == 501:
			b := strconv.Itoa(u.RID)
			out["builtin:"+b] = with(entry{value: val}, protocol.Setting{Op: protocol.OpLocalUser, Builtin: b, Enabled: &en, PasswordNeverExpires: &pne})
		case u.RID >= 1000 && en:
			// A disabled account can't log on: it counts as absent, which
			// is also what disabling a twin-only account achieves.
			out["user:"+strings.ToLower(u.Name)] = with(entry{value: val}, protocol.Setting{Op: protocol.OpLocalUser, Name: u.Name, Enabled: &en, PasswordNeverExpires: &pne})
		}
	}
	return out, true
}

func removeUser(k string, _ entry) *protocol.Setting {
	name, ok := strings.CutPrefix(k, "user:")
	if !ok {
		return nil
	}
	off := false
	// The twin's own accounts are disabled, not deleted.
	return &protocol.Setting{Op: protocol.OpLocalUser, Name: name, Enabled: &off}
}

func readGroups(doc asset.Document) (map[string]entry, bool) {
	var groups []struct {
		SID     string `json:"sid"`
		Error   string `json:"error"`
		Members []struct {
			Name  string `json:"name"`
			Local bool   `json:"local"`
		} `json:"members"`
	}
	f, ok := doc.Fields["accounts.local_groups"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &groups) != nil {
		return nil, false
	}
	out := map[string]entry{}
	on := true
	for _, g := range groups {
		if g.Error != "" {
			continue
		}
		for _, m := range g.Members {
			if !m.Local || m.Name == "" {
				continue
			}
			name := m.Name[strings.LastIndex(m.Name, `\`)+1:]
			out[g.SID+"/"+strings.ToLower(name)] = with(entry{value: "member"}, protocol.Setting{Op: protocol.OpGroupMember, Group: g.SID, Name: name, Enabled: &on})
		}
	}
	return out, true
}

func removeMember(k string, _ entry) *protocol.Setting {
	sid, name, ok := strings.Cut(k, "/")
	if !ok {
		return nil
	}
	off := false
	return &protocol.Setting{Op: protocol.OpGroupMember, Group: sid, Name: name, Enabled: &off}
}

// ---- network.shares -------------------------------------------------------

func shareAccount(a string) string {
	switch {
	case strings.EqualFold(a, "Everyone"):
		return "Everyone"
	case strings.HasPrefix(strings.ToUpper(a), `BUILTIN\`), strings.HasPrefix(strings.ToUpper(a), `NT AUTHORITY\`):
		return "name:" + a
	case strings.Contains(a, `\`):
		return "local:" + a[strings.LastIndex(a, `\`)+1:]
	}
	return "local:" + a
}

func readShares(doc asset.Document) (map[string]entry, bool) {
	var shares []struct {
		Name   string `json:"name"`
		Path   string `json:"path"`
		Access []struct {
			Account, Right, Type string
		} `json:"access"`
	}
	f, ok := doc.Fields["network.shares"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &shares) != nil {
		return nil, false
	}
	out := map[string]entry{}
	for _, s := range shares {
		if strings.HasSuffix(s.Name, "$") {
			continue
		}
		var access []string
		for _, a := range s.Access {
			right := a.Right
			if a.Type == "Deny" {
				right = "Deny"
			}
			if right == "Custom" {
				continue
			}
			access = append(access, right+":"+shareAccount(a.Account))
		}
		sort.Strings(access)
		out[strings.ToLower(s.Name)] = with(entry{value: s.Path + " " + strings.Join(access, ",")}, protocol.Setting{Op: protocol.OpSMBShare, Name: s.Name, Path: s.Path, Access: access})
	}
	return out, true
}

// ---- windows.features -----------------------------------------------------

func readFeatures(doc asset.Document) (map[string]entry, bool) {
	var feats []struct {
		Name  string `json:"name"`
		State int    `json:"state"`
	}
	f, ok := doc.Fields["windows.features"]
	if !ok || !f.Known() || json.Unmarshal(f.Value, &feats) != nil {
		return nil, false
	}
	out := map[string]entry{}
	for _, ft := range feats {
		if !protocol.OptionalFeatures[ft.Name] {
			continue // only the features that change what an attacker can use
		}
		on := ft.State == 1
		out[ft.Name] = with(entry{value: map[bool]string{true: "enabled", false: "disabled"}[on]}, protocol.Setting{Op: protocol.OpOptionalFeature, Name: ft.Name, Enabled: &on})
	}
	return out, true
}

// ---- system.mitigations ---------------------------------------------------

func readMitigations(doc asset.Document) (map[string]entry, bool) {
	m, ok := decode[map[string]string](doc, "system.mitigations")
	if !ok {
		return nil, false
	}
	out := map[string]entry{}
	for k, v := range m {
		if !protocol.ProcessMitigations[k] {
			continue
		}
		v = strings.ToUpper(v)
		e := entry{value: v}
		if v == "ON" || v == "OFF" {
			e = with(e, protocol.Setting{Op: protocol.OpProcessMitigation, Name: k, Value: v})
		} else {
			e.note = "left at the system default"
		}
		out[k] = e
	}
	return out, true
}

// ---- applocker.policy -----------------------------------------------------

var appLockerRule = regexp.MustCompile(`<(FilePathRule|FilePublisherRule|FileHashRule)\b[^>]*>`)

// appLockerRules counts rules, leaving out the one the lab adds so its
// own agent can run.
func appLockerRules(xml string) int {
	n := 0
	for _, r := range appLockerRule.FindAllString(xml, -1) {
		if !strings.Contains(r, `Name="CyberDitto lab agent"`) {
			n++
		}
	}
	return n
}

func readAppLocker(doc asset.Document) (map[string]entry, bool) {
	p, ok := decode[struct {
		XML        string `json:"xml"`
		Configured *bool  `json:"configured"`
		Rules      int    `json:"rules"`
	}](doc, "applocker.policy")
	if !ok {
		return nil, false
	}
	// Newer collectors read the policy from the registry where the
	// AppLocker cmdlet is missing or fails: rules are counted but there is
	// no XML to compare or copy, so the category is unknown, not "0 rules".
	if p.XML == "" && p.Configured != nil && *p.Configured && p.Rules > 0 {
		return nil, false
	}
	n := appLockerRules(p.XML)
	e := entry{value: fmt.Sprintf("%d rules", n)}
	if n > 0 {
		e = with(e, protocol.Setting{Op: protocol.OpAppLocker, Value: p.XML})
	}
	return map[string]entry{"policy": e}, true
}

// ---- plan and measure -----------------------------------------------------

func planExtended(source, baseline asset.Document) []protocol.Setting {
	var out []protocol.Setting
	for _, f := range facets() {
		src, ok := f.read(source)
		if !ok {
			continue
		}
		cur, curOK := f.read(baseline)
		if !curOK {
			continue // nothing to diff against: unknown, not guessed
		}
		out = append(out, planFacet(f, src, cur, curOK)...)
	}
	return out
}

// maxMatchedItems caps the matched items kept per category in a report:
// every mismatch is kept, but the registry alone can match thousands.
const maxMatchedItems = 150

func measureExtended(source, twin asset.Document, r *Report, add func(cat, setting, s, t string, known bool) Status) {
	for _, f := range facets() {
		src, ok := f.read(source)
		if !ok {
			if _, collected := source.Fields[f.cat]; collected {
				add(f.cat, "(category)", known(source, f.cat), known(twin, f.cat), false)
			}
			continue
		}
		tw, tok := f.read(twin)
		if !tok {
			add(f.cat, "(category)", known(source, f.cat), known(twin, f.cat), false)
			continue
		}
		keys := map[string]bool{}
		for k := range src {
			keys[k] = true
		}
		if f.twinOnly {
			for k := range tw {
				keys[k] = true
			}
		}
		missing, unapplied := 0, map[string]int{}
		for _, k := range sortedKeys(keys) {
			s, inSrc := src[k]
			t, inTw := tw[k]
			if f.both != "" && !inTw {
				missing++
				continue
			}
			sv, tv := s.value, t.value
			if !inSrc {
				sv = "(absent)"
			}
			if !inTw {
				tv = "(absent)"
			}
			st := add(f.cat, k, sv, tv, true)
			if st == Mismatch && inSrc && s.set == nil && s.note != "" {
				unapplied[s.note]++
			}
		}
		if missing > 0 {
			r.Gaps = append(r.Gaps, Gap{Category: f.cat, Reason: fmt.Sprintf("%d %s", missing, f.both)})
		}
		for _, note := range sortedKeys(unapplied) {
			r.Gaps = append(r.Gaps, Gap{Category: f.cat, Reason: fmt.Sprintf("%d setting(s) not applied: %s", unapplied[note], note)})
		}
	}
}

// treeIndex lower-cases the registry.tree item keys of doc, so a legacy
// registry category can skip values the tree already compares.
func treeIndex(doc asset.Document) map[string]bool {
	t, ok := readRegistryTree(doc)
	if !ok {
		return nil
	}
	idx := make(map[string]bool, len(t))
	for k := range t {
		idx[strings.ToLower(k)] = true
	}
	return idx
}
