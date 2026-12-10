package baseline

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
	"gopkg.in/yaml.v3"
)

// ErrInvalid wraps every reason an upload is refused outright (as opposed
// to individual entries that are listed as not applied).
var ErrInvalid = errors.New("baseline: invalid file")

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Parsed is an upload read into a plan.
type Parsed struct {
	Plan Plan
	// Name is the name the file gives itself, if any.
	Name string
}

// Parse reads an uploaded baseline. The format is chosen by the file's
// extension and checked against its content; anything that is not one of
// the declarative formats (a script, an executable, an archive, a GPO
// security template) is refused, never run. Entries that can't be mapped
// to a typed twin setting are listed in Plan.NotApplied.
func Parse(filename string, raw []byte) (Parsed, error) {
	if len(raw) == 0 {
		return Parsed{}, invalid("the file is empty")
	}
	if len(raw) > MaxUploadBytes {
		return Parsed{}, invalid("the file is larger than %d KiB", MaxUploadBytes>>10)
	}
	if bytes.HasPrefix(raw, []byte("MZ")) || bytes.HasPrefix(raw, []byte("PK\x03\x04")) || bytes.HasPrefix(raw, []byte("\x7fELF")) {
		return Parsed{}, invalid("executables and archives are not accepted; upload the baseline file itself")
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch {
	case ext == ".pol" || bytes.HasPrefix(raw, polSignature):
		p, err := parseRegistryPol(raw)
		return Parsed{Plan: p}, err
	case ext == ".csv":
		p, err := parseAuditCSV(raw)
		return Parsed{Plan: p}, err
	case ext == ".json" || ext == ".yaml" || ext == ".yml":
		return parseCyberDitto(raw)
	case ext == ".ps1" || ext == ".psm1" || ext == ".bat" || ext == ".cmd" || ext == ".vbs" || ext == ".js" || ext == ".exe" || ext == ".msi":
		return Parsed{}, invalid("scripts and programs are never accepted: a baseline must be declarative settings (CyberDitto JSON or YAML, registry.pol, or audit.csv)")
	case ext == ".inf":
		return Parsed{}, invalid("security templates (GptTmpl.inf) are not supported yet; put password and lockout policy in a CyberDitto baseline instead")
	}
	return Parsed{}, invalid("unsupported file type %q: upload a CyberDitto baseline (.json, .yaml), a Group Policy registry.pol, or an audit.csv", clip(ext, 16))
}

// ---- CyberDitto baseline (JSON or YAML) ------------------------------------

// fileDoc is the CyberDitto baseline format, version 1. Every entry names
// exactly one kind of setting with typed fields; unknown fields are an
// error, so a typo can't silently become "nothing applied".
type fileDoc struct {
	Version     int           `json:"cyberditto_baseline" yaml:"cyberditto_baseline"`
	Name        string        `json:"name" yaml:"name"`
	Description string        `json:"description" yaml:"description"`
	Settings    []fileSetting `json:"settings" yaml:"settings"`
}

type fileSetting struct {
	Registry       *fileRegistry   `json:"registry,omitempty" yaml:"registry,omitempty"`
	RegistryDelete *fileRegistry   `json:"registry_delete,omitempty" yaml:"registry_delete,omitempty"`
	Audit          *fileAudit      `json:"audit,omitempty" yaml:"audit,omitempty"`
	Defender       *fileDefender   `json:"defender,omitempty" yaml:"defender,omitempty"`
	ASR            *fileASR        `json:"asr,omitempty" yaml:"asr,omitempty"`
	Service        *fileService    `json:"service,omitempty" yaml:"service,omitempty"`
	Firewall       *fileFirewall   `json:"firewall,omitempty" yaml:"firewall,omitempty"`
	PasswordPolicy *filePassPolicy `json:"password_policy,omitempty" yaml:"password_policy,omitempty"`
}

type fileRegistry struct {
	Path  string `json:"path" yaml:"path"`
	Name  string `json:"name" yaml:"name"`
	Type  string `json:"type,omitempty" yaml:"type,omitempty"`
	Value any    `json:"value,omitempty" yaml:"value,omitempty"`
}

type fileAudit struct {
	Subcategory string `json:"subcategory" yaml:"subcategory"`
	Setting     string `json:"setting" yaml:"setting"` // none | success | failure | success_and_failure
}

type fileDefender struct {
	Name  string `json:"name" yaml:"name"`
	Value any    `json:"value" yaml:"value"`
}

type fileASR struct {
	Rule   string `json:"rule" yaml:"rule"`
	Action string `json:"action" yaml:"action"` // off | block | audit | warn
}

type fileService struct {
	Name  string `json:"name" yaml:"name"`
	Start string `json:"start" yaml:"start"` // automatic | manual | disabled
}

type fileFirewall struct {
	Profile         string `json:"profile" yaml:"profile"`
	Enabled         *bool  `json:"enabled,omitempty" yaml:"enabled,omitempty"`
	DefaultInbound  string `json:"default_inbound,omitempty" yaml:"default_inbound,omitempty"`
	DefaultOutbound string `json:"default_outbound,omitempty" yaml:"default_outbound,omitempty"`
}

type filePassPolicy struct {
	Name  string `json:"name" yaml:"name"`
	Value any    `json:"value" yaml:"value"`
}

func parseCyberDitto(raw []byte) (Parsed, error) {
	if !utf8.Valid(raw) {
		return Parsed{}, invalid("the file is not UTF-8 text")
	}
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	var doc fileDoc
	if t := bytes.TrimLeft(raw, " \t\r\n"); len(t) > 0 && t[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		dec.UseNumber()
		if err := dec.Decode(&doc); err != nil {
			return Parsed{}, invalid("not a valid CyberDitto baseline (JSON): %s", clip(err.Error(), 200))
		}
		if dec.More() {
			return Parsed{}, invalid("unexpected data after the baseline")
		}
	} else {
		if err := checkYAML(raw); err != nil {
			return Parsed{}, err
		}
		dec := yaml.NewDecoder(bytes.NewReader(raw))
		dec.KnownFields(true)
		if err := dec.Decode(&doc); err != nil {
			return Parsed{}, invalid("not a valid CyberDitto baseline (YAML): %s", clip(err.Error(), 200))
		}
		var extra any
		if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
			return Parsed{}, invalid("the file holds more than one YAML document")
		}
	}
	if doc.Version != 1 {
		return Parsed{}, invalid("set cyberditto_baseline: 1 (the only version there is)")
	}
	if len(doc.Name) > MaxNameLen || len(doc.Description) > maxDescLen {
		return Parsed{}, invalid("the name or description is too long")
	}
	if len(doc.Settings) == 0 {
		return Parsed{}, invalid("the baseline has no settings")
	}
	if len(doc.Settings) > maxEntries {
		return Parsed{}, invalid("the baseline has more than %d entries", maxEntries)
	}
	b := newBuilder(FormatCyberDitto, true)
	b.plan.Description = strings.TrimSpace(doc.Description)
	for i, fs := range doc.Settings {
		origin := fmt.Sprintf("settings[%d]", i)
		c, err := fs.candidate()
		if err != nil {
			b.skip(origin, fs.describe(), err.Error())
			continue
		}
		c.origin = origin
		b.admit(c)
	}
	return Parsed{Plan: b.finish(), Name: strings.TrimSpace(doc.Name)}, nil
}

// checkYAML refuses anchors and aliases (no "billion laughs") and deep
// nesting before the document is decoded for real.
func checkYAML(raw []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return invalid("not valid YAML: %s", clip(err.Error(), 200))
	}
	var walk func(n *yaml.Node, depth int) error
	walk = func(n *yaml.Node, depth int) error {
		if depth > maxYAMLNest {
			return invalid("the YAML is nested too deeply")
		}
		if n.Kind == yaml.AliasNode || n.Anchor != "" {
			return invalid("YAML anchors and aliases are not accepted")
		}
		if n.Tag != "" && strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
			return invalid("custom YAML tags are not accepted")
		}
		for _, c := range n.Content {
			if err := walk(c, depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(&root, 0)
}

func (fs fileSetting) count() int {
	n := 0
	for _, set := range []bool{fs.Registry != nil, fs.RegistryDelete != nil, fs.Audit != nil, fs.Defender != nil, fs.ASR != nil, fs.Service != nil, fs.Firewall != nil, fs.PasswordPolicy != nil} {
		if set {
			n++
		}
	}
	return n
}

func (fs fileSetting) describe() string {
	switch {
	case fs.Registry != nil:
		return fmt.Sprintf(`registry %s\%s`, fs.Registry.Path, fs.Registry.Name)
	case fs.RegistryDelete != nil:
		return fmt.Sprintf(`delete registry value %s\%s`, fs.RegistryDelete.Path, fs.RegistryDelete.Name)
	case fs.Audit != nil:
		return "audit " + fs.Audit.Subcategory
	case fs.Defender != nil:
		return "Defender " + fs.Defender.Name
	case fs.ASR != nil:
		return "attack surface reduction rule " + fs.ASR.Rule
	case fs.Service != nil:
		return "service " + fs.Service.Name
	case fs.Firewall != nil:
		return "firewall " + fs.Firewall.Profile
	case fs.PasswordPolicy != nil:
		return "password policy " + fs.PasswordPolicy.Name
	}
	return "empty entry"
}

func (fs fileSetting) candidate() (candidate, error) {
	if n := fs.count(); n != 1 {
		return candidate{}, fmt.Errorf("each entry must name exactly one kind of setting (this one names %d)", n)
	}
	var s protocol.Setting
	switch {
	case fs.Registry != nil:
		r := fs.Registry
		path, err := hklmPath(r.Path)
		if err != nil {
			return candidate{}, err
		}
		typ := strings.ToUpper(strings.TrimSpace(r.Type))
		if typ == "" {
			typ = "REG_DWORD"
		}
		v, err := regValue(typ, r.Value)
		if err != nil {
			return candidate{}, err
		}
		s = protocol.Setting{Op: protocol.OpRegistrySet, Path: path, Name: r.Name, Type: typ, Value: v}
	case fs.RegistryDelete != nil:
		path, err := hklmPath(fs.RegistryDelete.Path)
		if err != nil {
			return candidate{}, err
		}
		s = protocol.Setting{Op: protocol.OpRegistryDelete, Path: path, Name: fs.RegistryDelete.Name}
	case fs.Audit != nil:
		guid, ok := auditGUID(fs.Audit.Subcategory)
		if !ok {
			return candidate{}, errors.New("unknown audit subcategory: use its GUID")
		}
		v, ok := map[string]string{"none": "0", "no_auditing": "0", "success": "1", "failure": "2", "success_and_failure": "3"}[strings.ToLower(strings.TrimSpace(fs.Audit.Setting))]
		if !ok {
			return candidate{}, errors.New("audit setting must be none, success, failure or success_and_failure")
		}
		s = protocol.Setting{Op: protocol.OpAuditPolicy, Name: guid, Value: v}
	case fs.Defender != nil:
		v, err := scalar(fs.Defender.Value)
		if err != nil {
			return candidate{}, err
		}
		s = protocol.Setting{Op: protocol.OpDefenderSet, Name: fs.Defender.Name, Value: v}
	case fs.ASR != nil:
		v, ok := map[string]string{"off": "0", "disabled": "0", "block": "1", "enabled": "1", "audit": "2", "warn": "6"}[strings.ToLower(strings.TrimSpace(fs.ASR.Action))]
		if !ok {
			return candidate{}, errors.New("ASR action must be off, block, audit or warn")
		}
		s = protocol.Setting{Op: protocol.OpDefenderASR, Name: strings.ToLower(strings.Trim(strings.TrimSpace(fs.ASR.Rule), "{}")), Value: v}
	case fs.Service != nil:
		v, ok := map[string]string{"automatic": "2", "auto": "2", "manual": "3", "disabled": "4"}[strings.ToLower(strings.TrimSpace(fs.Service.Start))]
		if !ok {
			return candidate{}, errors.New("service start must be automatic, manual or disabled")
		}
		s = protocol.Setting{Op: protocol.OpServiceStart, Name: fs.Service.Name, Value: v}
	case fs.Firewall != nil:
		f := fs.Firewall
		set := 0
		for _, x := range []bool{f.Enabled != nil, f.DefaultInbound != "", f.DefaultOutbound != ""} {
			if x {
				set++
			}
		}
		if set != 1 {
			return candidate{}, errors.New("a firewall entry sets exactly one of enabled, default_inbound or default_outbound; use one entry per change")
		}
		s = protocol.Setting{Op: protocol.OpFirewallProfile, Profile: titleCase(f.Profile), Enabled: f.Enabled, DefaultInbound: titleCase(f.DefaultInbound), DefaultOutbound: titleCase(f.DefaultOutbound)}
	case fs.PasswordPolicy != nil:
		v, err := scalar(fs.PasswordPolicy.Value)
		if err != nil {
			return candidate{}, err
		}
		s = protocol.Setting{Op: protocol.OpSecurityPolicy, Section: "System Access", Name: fs.PasswordPolicy.Name, Value: v}
	}
	return candidate{setting: s, label: describe(s)}, nil
}

// hklmPath accepts HKLM\..., HKLM:\... or HKEY_LOCAL_MACHINE\... and
// returns the HKLM\... form the agent uses.
func hklmPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	for _, prefix := range []string{`HKEY_LOCAL_MACHINE\`, `HKLM:\`, `HKLM\`} {
		if len(p) > len(prefix) && strings.EqualFold(p[:len(prefix)], prefix) {
			return `HKLM\` + strings.TrimRight(p[len(prefix):], `\`), nil
		}
	}
	return "", errors.New(`registry paths must start with HKLM\ (machine settings only)`)
}

// regValue renders a value in the agent's format for its type.
func regValue(typ string, v any) (string, error) {
	switch typ {
	case "REG_DWORD", "REG_QWORD":
		max := uint64(math.MaxUint32)
		if typ == "REG_QWORD" {
			max = math.MaxUint64
		}
		var n uint64
		switch x := v.(type) {
		case int:
			if x < 0 {
				return "", errors.New("registry numbers must not be negative")
			}
			n = uint64(x)
		case uint64:
			n = x
		case json.Number:
			u, err := strconv.ParseUint(x.String(), 10, 64)
			if err != nil {
				return "", errors.New("registry numbers must be whole, non-negative numbers")
			}
			n = u
		case string:
			s := strings.ToLower(strings.TrimSpace(x))
			base := 10
			if strings.HasPrefix(s, "0x") {
				s, base = s[2:], 16
			}
			u, err := strconv.ParseUint(s, base, 64)
			if err != nil {
				return "", errors.New("registry numbers must be a number or hex like 0x1")
			}
			n = u
		default:
			return "", errors.New("registry numbers must be a number or hex like 0x1")
		}
		if n > max {
			return "", errors.New("the number is too large for " + typ)
		}
		return fmt.Sprintf("0x%x", n), nil
	case "REG_SZ", "REG_EXPAND_SZ":
		s, ok := v.(string)
		if !ok {
			return "", errors.New("string registry values must be text")
		}
		return s, nil
	}
	return "", fmt.Errorf("registry type %s is not supported (use REG_DWORD, REG_QWORD, REG_SZ or REG_EXPAND_SZ)", clip(typ, 20))
}

// scalar renders a bool or a whole number as the agent's text form.
func scalar(v any) (string, error) {
	switch x := v.(type) {
	case bool:
		return strconv.FormatBool(x), nil
	case int:
		return strconv.Itoa(x), nil
	case json.Number:
		if _, err := strconv.Atoi(x.String()); err != nil {
			return "", errors.New("the value must be true, false or a whole number")
		}
		return x.String(), nil
	}
	return "", errors.New("the value must be true, false or a whole number")
}

func titleCase(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	switch strings.ToLower(s) {
	case "notconfigured", "not_configured":
		return "NotConfigured"
	}
	return strings.ToUpper(s[:1]) + strings.ToLower(s[1:])
}

// ---- labels -----------------------------------------------------------------

// auditSubcategories are the subcategory names a CyberDitto baseline may
// use instead of a GUID, and how the console labels them.
var auditSubcategories = map[string]string{
	"0cce9210": "Security State Change", "0cce9211": "Security System Extension", "0cce9212": "System Integrity",
	"0cce9215": "Logon", "0cce9216": "Logoff", "0cce9217": "Account Lockout", "0cce921b": "Special Logon",
	"0cce921c": "Other Logon/Logoff Events", "0cce9224": "File Share", "0cce9227": "Other Object Access Events",
	"0cce9228": "Sensitive Privilege Use", "0cce922b": "Process Creation", "0cce922c": "Process Termination",
	"0cce922f": "Audit Policy Change", "0cce9230": "Authentication Policy Change", "0cce9235": "User Account Management",
	"0cce9237": "Security Group Management", "0cce923f": "Credential Validation", "0cce9244": "Detailed File Share",
	"0cce9245": "Removable Storage", "0cce9248": "Plug and Play Events", "0cce9249": "Group Membership",
}

const auditGUIDSuffix = "-69ae-11d9-bed3-505054503030"

var guidLike = regexp.MustCompile(`^\{?[0-9A-Fa-f]{8}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{4}-[0-9A-Fa-f]{12}\}?$`)

// auditGUID resolves a subcategory GUID (any case, braces optional) or a
// known name to the lower-case GUID the agent takes.
func auditGUID(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if guidLike.MatchString(s) {
		return strings.ToLower(strings.Trim(s, "{}")), true
	}
	for prefix, name := range auditSubcategories {
		if strings.EqualFold(name, s) {
			return prefix + auditGUIDSuffix, true
		}
	}
	return "", false
}

// describe says in plain words what a setting does.
func describe(s protocol.Setting) string {
	switch s.Op {
	case protocol.OpRegistrySet:
		return fmt.Sprintf(`Set %s\%s = %s`, s.Path, s.Name, s.Value)
	case protocol.OpRegistryDelete:
		return fmt.Sprintf(`Delete %s\%s`, s.Path, s.Name)
	case protocol.OpAuditPolicy:
		name := "subcategory " + s.Name
		if strings.HasSuffix(s.Name, auditGUIDSuffix) {
			if n, ok := auditSubcategories[strings.TrimSuffix(s.Name, auditGUIDSuffix)]; ok {
				name = n
			}
		}
		return fmt.Sprintf("Audit %s: %s", name, map[string]string{"0": "no auditing", "1": "success", "2": "failure", "3": "success and failure"}[s.Value])
	case protocol.OpDefenderSet, protocol.OpDefenderPref:
		return fmt.Sprintf("Defender %s = %s", s.Name, s.Value)
	case protocol.OpDefenderASR:
		return fmt.Sprintf("Attack surface reduction rule %s: %s", s.Name, map[string]string{"0": "off", "1": "block", "2": "audit", "6": "warn"}[s.Value])
	case protocol.OpServiceStart:
		return fmt.Sprintf("Service %s: %s", s.Name, map[string]string{"2": "automatic", "3": "manual", "4": "disabled"}[s.Value])
	case protocol.OpFirewallProfile:
		switch {
		case s.Enabled != nil && *s.Enabled:
			return "Firewall " + s.Profile + " profile: on"
		case s.Enabled != nil:
			return "Firewall " + s.Profile + " profile: off"
		case s.DefaultInbound != "":
			return "Firewall " + s.Profile + " profile: inbound " + s.DefaultInbound + " by default"
		default:
			return "Firewall " + s.Profile + " profile: outbound " + s.DefaultOutbound + " by default"
		}
	case protocol.OpSecurityPolicy:
		return fmt.Sprintf("%s = %s", s.Name, s.Value)
	}
	if s.Name != "" {
		return fmt.Sprintf("%s %s", strings.ReplaceAll(s.Op, "_", " "), s.Name)
	}
	return strings.ReplaceAll(s.Op, "_", " ")
}
