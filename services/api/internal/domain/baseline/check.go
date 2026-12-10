package baseline

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// uploadOps are the only operations an uploaded baseline may use: the
// settings a security baseline is made of. Accounts, group membership,
// shares, AppLocker, Defender exclusions, firewall rules, optional
// features and user rights stay with the reviewed templates; an upload
// that names them gets them listed as "not applied".
var uploadOps = map[string]bool{
	protocol.OpRegistrySet:     true,
	protocol.OpRegistryDelete:  true,
	protocol.OpAuditPolicy:     true,
	protocol.OpDefenderSet:     true,
	protocol.OpDefenderASR:     true,
	protocol.OpServiceStart:    true,
	protocol.OpFirewallProfile: true,
	protocol.OpSecurityPolicy:  true, // "System Access" only, see admit
}

// candidate is one parsed entry before it is checked.
type candidate struct {
	setting protocol.Setting
	label   string
	origin  string
}

// builder collects a plan, enforcing the limits as it goes.
type builder struct {
	plan     Plan
	upload   bool
	seen     map[string]int // target key -> index into plan.Items
	overflow bool
}

func newBuilder(format Format, upload bool) *builder {
	return &builder{plan: Plan{Format: format, Items: []Item{}, NotApplied: []Skipped{}, Notes: []Note{}}, upload: upload, seen: map[string]int{}}
}

func (b *builder) skip(origin, description, reason string) {
	if len(b.plan.NotApplied) >= maxSkipped {
		b.overflow = true
		return
	}
	b.plan.NotApplied = append(b.plan.NotApplied, Skipped{Origin: origin, Description: clip(description, 300), Reason: reason})
}

func (b *builder) note(level NoteLevel, origin, msg string) {
	if len(b.plan.Notes) >= maxNotes {
		return
	}
	b.plan.Notes = append(b.plan.Notes, Note{Level: level, Origin: origin, Message: msg})
}

// admit checks one candidate and adds it to the plan, or lists it as not
// applied. The checks are the agent's own (protocol.Setting.Validate,
// which also refuses anything that would cut the lab off from its twin),
// plus the upload allow-list.
func (b *builder) admit(c candidate) {
	s := c.setting
	if b.upload && !uploadOps[s.Op] {
		b.skip(c.origin, c.label, "this kind of change is not accepted from an uploaded baseline; use CyberDitto's reviewed fixes for it")
		return
	}
	if b.upload && s.Op == protocol.OpSecurityPolicy && s.Section != "System Access" {
		b.skip(c.origin, c.label, "user rights assignments are not accepted from an uploaded baseline")
		return
	}
	if reason, protected := protocol.LabProtected(s); protected {
		b.skip(c.origin, c.label, "kept out of the twin to protect the lab: "+reason)
		return
	}
	if err := s.Validate(); err != nil {
		b.skip(c.origin, c.label, plainValidation(err))
		return
	}
	if len(b.plan.Items) >= MaxItems {
		b.skip(c.origin, c.label, fmt.Sprintf("the baseline has more than %d settings; split it", MaxItems))
		return
	}
	key := targetKey(s)
	if i, dup := b.seen[key]; dup {
		// The later entry wins, as it would in Group Policy.
		b.note(NoteInfo, c.origin, fmt.Sprintf("sets the same thing as %s; this later value is the one applied", b.plan.Items[i].Origin))
		b.plan.Items[i] = Item{Setting: s, Label: c.label, Origin: c.origin}
		return
	}
	b.seen[key] = len(b.plan.Items)
	b.plan.Items = append(b.plan.Items, Item{Setting: s, Label: c.label, Origin: c.origin})
}

// finish maps every item to the checks it affects and lints it.
func (b *builder) finish() Plan {
	idx := templateIndex()
	for i := range b.plan.Items {
		it := &b.plan.Items[i]
		it.Controls = []string{}
		for _, m := range idx[targetKey(it.Setting)] {
			it.Controls = append(it.Controls, m.controlID)
			if msg, contrary := m.contrary(it.Setting); contrary {
				b.note(NoteWarning, it.Origin, fmt.Sprintf("%s: %s", m.controlID, msg))
			}
		}
		sort.Strings(it.Controls)
		it.Controls = dedupe(it.Controls)
		if msg, level, weak := weakens(it.Setting); weak {
			b.note(level, it.Origin, msg)
		}
	}
	if b.overflow {
		b.note(NoteWarning, "", fmt.Sprintf("more than %d entries were not applied; only the first %d are listed", maxSkipped, maxSkipped))
	}
	return b.plan
}

// targetKey names what a setting changes, case-insensitively, so two
// entries for the same value are recognised as one.
func targetKey(s protocol.Setting) string {
	switch s.Op {
	case protocol.OpRegistrySet, protocol.OpRegistryDelete:
		return "reg|" + strings.ToLower(s.Path) + "|" + strings.ToLower(s.Name)
	case protocol.OpFirewallProfile:
		k := "fw|" + s.Profile
		switch {
		case s.Enabled != nil:
			k += "|enabled"
		case s.DefaultInbound != "":
			k += "|in"
		case s.DefaultOutbound != "":
			k += "|out"
		}
		return k
	case protocol.OpSecurityPolicy:
		return "sec|" + s.Section + "|" + s.Name
	case protocol.OpDefenderSet, protocol.OpDefenderPref:
		return "def|" + strings.ToLower(s.Name)
	case protocol.OpLocalUser:
		return "user|" + s.Builtin + "|" + strings.ToLower(s.Name)
	default:
		return s.Op + "|" + strings.ToLower(s.Name)
	}
}

// templateTarget is one setting a reviewed fix changes.
type templateTarget struct {
	controlID string
	want      protocol.Setting
	reg       *remediation.RegSetting
}

// contrary reports whether s sets the target to a value the fix's check
// would fail.
func (t templateTarget) contrary(s protocol.Setting) (string, bool) {
	if s.Op == protocol.OpRegistryDelete {
		if t.reg != nil && t.reg.AbsentCompliant {
			return "", false
		}
		return "deletes a value this check needs set", true
	}
	if t.reg != nil {
		n, err := strconv.ParseInt(strings.TrimPrefix(strings.ToLower(s.Value), "0x"), 16, 64)
		if s.Type != "REG_DWORD" || err != nil {
			return "sets this value with a different type than the check reads", true
		}
		if !t.reg.Compliant(int(n)) {
			return fmt.Sprintf("sets %s to %d, which this check fails (the reviewed fix sets %d)", s.Name, n, t.reg.Value), true
		}
		return "", false
	}
	if s.Op != t.want.Op {
		return "", false
	}
	switch s.Op {
	case protocol.OpFirewallProfile:
		if t.want.Enabled != nil && s.Enabled != nil && *s.Enabled != *t.want.Enabled {
			return "turns the firewall profile off; the reviewed fix turns it on", true
		}
		if t.want.DefaultInbound != "" && s.DefaultInbound != "" && s.DefaultInbound != t.want.DefaultInbound {
			return "allows inbound connections by default; the reviewed fix blocks them", true
		}
		return "", false
	case protocol.OpSecurityPolicy:
		got, err1 := strconv.Atoi(s.Value)
		want, err2 := strconv.Atoi(t.want.Value)
		if err1 == nil && err2 == nil && got != want {
			return fmt.Sprintf("sets %s to %d; the reviewed fix sets %d", s.Name, got, want), true
		}
		return "", false
	case protocol.OpAuditPolicy:
		got, _ := strconv.Atoi(s.Value)
		want, _ := strconv.Atoi(t.want.Value)
		if got&want != want {
			return "turns off the auditing this check needs", true
		}
		return "", false
	}
	if s.Value != t.want.Value {
		return fmt.Sprintf("sets %s to %s; the reviewed fix sets %s", s.Name, s.Value, t.want.Value), true
	}
	return "", false
}

// templateIndex maps each setting the reviewed fixes change to the
// controls they fix.
func templateIndex() map[string][]templateTarget {
	out := map[string][]templateTarget{}
	for id, tpl := range remediation.Templates() {
		if tpl.Script == nil {
			for i := range tpl.Registry {
				r := tpl.Registry[i]
				s := protocol.Setting{Op: protocol.OpRegistrySet, Path: strings.Replace(r.Path, "HKLM:", "HKLM", 1), Name: r.Name}
				out[targetKey(s)] = append(out[targetKey(s)], templateTarget{controlID: id, want: s, reg: &r})
			}
			continue
		}
		for _, s := range tpl.TwinSettings() {
			out[targetKey(s)] = append(out[targetKey(s)], templateTarget{controlID: id, want: s})
		}
	}
	return out
}

// securityServices are services a baseline should not normally disable.
var securityServices = map[string]string{
	"windefend": "Microsoft Defender Antivirus", "wdnissvc": "Defender network inspection",
	"sense": "Defender for Endpoint", "mpssvc": "Windows Firewall", "wscsvc": "Security Center",
	"sysmon": "Sysmon", "sysmon64": "Sysmon", "wuauserv": "Windows Update", "bfe": "Base Filtering Engine",
}

// weakens flags settings that switch a protection off, whatever check
// (if any) covers them.
func weakens(s protocol.Setting) (string, NoteLevel, bool) {
	switch s.Op {
	case protocol.OpDefenderSet:
		if strings.HasPrefix(s.Name, "Disable") && s.Value == "true" {
			return "turns off a Defender protection (" + s.Name + ")", NoteWarning, true
		}
		if s.Value == "0" {
			switch s.Name {
			case "MAPSReporting", "PUAProtection", "EnableNetworkProtection", "CloudBlockLevel":
				return "turns " + s.Name + " off", NoteWarning, true
			}
		}
	case protocol.OpDefenderASR:
		switch s.Value {
		case "0":
			return "turns an attack surface reduction rule off", NoteWarning, true
		case "2":
			return "puts an attack surface reduction rule in audit mode: it records, but blocks nothing", NoteInfo, true
		case "6":
			return "puts an attack surface reduction rule in warn mode: the user can let the action through", NoteInfo, true
		}
	case protocol.OpAuditPolicy:
		if s.Value == "0" {
			return "turns auditing off for this subcategory", NoteWarning, true
		}
	case protocol.OpFirewallProfile:
		if s.Enabled != nil && !*s.Enabled {
			return "turns the " + s.Profile + " firewall profile off", NoteWarning, true
		}
		if s.DefaultInbound == "Allow" {
			return "allows inbound connections by default on the " + s.Profile + " profile", NoteWarning, true
		}
	case protocol.OpServiceStart:
		if name, ok := securityServices[strings.ToLower(s.Name)]; ok && s.Value == "4" {
			return "disables " + name, NoteWarning, true
		}
	}
	return "", "", false
}

// plainValidation turns an agent validation error into a reason a person
// can act on.
func plainValidation(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "registry path") && strings.Contains(msg, "not allowed"):
		return "outside the registry areas a twin may change (policies, LSA, SMB, RDP and similar security settings)"
	case strings.Contains(msg, "registry type"):
		return "unsupported registry value type"
	}
	return "not a valid setting: " + msg
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func dedupe(in []string) []string {
	out := in[:0]
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}
