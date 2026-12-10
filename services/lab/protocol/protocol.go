// Package protocol is the wire contract between the control plane, the lab
// daemon (labd) and the twin agent (docs/adr/0017, MASTER_PLAN §5.11).
//
// Trust model: the control plane holds an Ed25519 signing key and is the
// only party that can create a job. labd relays signed jobs to the agent
// in one twin and relays results back; it cannot originate a job. The
// agent refuses any job that is unsigned, signed by another key, addressed
// to another twin, expired, replayed, or of a kind it doesn't know. There
// is no "run arbitrary command" kind: a test job carries one catalog test,
// and the control plane only signs tests from the pinned, verified catalog
// after preflight (§6.4 invariants 1, 6).
//
// This package is imported by the API module too, so it stays dependency
// free and pure (no I/O).
package protocol

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kind is an allow-listed job type.
type Kind string

const (
	KindPing        Kind = "ping"
	KindCollect     Kind = "collect"      // run the collector, return its snapshot
	KindApplyConfig Kind = "apply_config" // apply a typed configuration plan
	KindRunTest     Kind = "run_test"     // run one catalog test, then its cleanup
	KindEgressProbe Kind = "egress_probe" // try to reach the outside; every attempt must fail
	KindShutdown    Kind = "shutdown"     // clean power-off (used to seal a twin)
)

var knownKinds = map[Kind]bool{
	KindPing: true, KindCollect: true, KindApplyConfig: true,
	KindRunTest: true, KindEgressProbe: true, KindShutdown: true,
}

// MaxJobLifetime bounds how long a signed job stays valid.
const MaxJobLifetime = 10 * time.Minute

// Job is what the control plane signs.
type Job struct {
	ID        string          `json:"id"`
	TwinID    string          `json:"twin_id"`
	Kind      Kind            `json:"kind"`
	IssuedAt  time.Time       `json:"issued_at"`
	ExpiresAt time.Time       `json:"expires_at"`
	Payload   json.RawMessage `json:"payload,omitempty"`
}

// SignedJob carries the exact signed bytes, so verification never depends
// on re-encoding JSON the same way twice.
type SignedJob struct {
	Body      string `json:"body"`      // base64 of the JSON-encoded Job
	Signature string `json:"signature"` // base64 Ed25519 signature over the decoded body
}

var idPattern = regexp.MustCompile(`^[a-zA-Z0-9-]{8,64}$`)

// Sign encodes and signs j.
func Sign(key ed25519.PrivateKey, j Job) (SignedJob, error) {
	if err := j.validate(); err != nil {
		return SignedJob{}, err
	}
	body, err := json.Marshal(j)
	if err != nil {
		return SignedJob{}, err
	}
	return SignedJob{
		Body:      base64.StdEncoding.EncodeToString(body),
		Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, body)),
	}, nil
}

var (
	ErrBadSignature = errors.New("protocol: bad signature")
	ErrWrongTwin    = errors.New("protocol: job is addressed to another twin")
	ErrExpired      = errors.New("protocol: job expired or not yet valid")
)

// Verify checks the signature, the addressee, the validity window and the
// job shape, and returns the job. now is injected for tests.
func Verify(pub ed25519.PublicKey, twinID string, sj SignedJob, now time.Time) (Job, error) {
	body, err := base64.StdEncoding.DecodeString(sj.Body)
	if err != nil {
		return Job{}, ErrBadSignature
	}
	sig, err := base64.StdEncoding.DecodeString(sj.Signature)
	if err != nil || len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, body, sig) {
		return Job{}, ErrBadSignature
	}
	var j Job
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&j); err != nil {
		return Job{}, fmt.Errorf("protocol: decode job: %w", err)
	}
	if err := j.validate(); err != nil {
		return Job{}, err
	}
	if j.TwinID != twinID {
		return Job{}, ErrWrongTwin
	}
	// One minute of clock skew either way between control plane and twin.
	if now.Before(j.IssuedAt.Add(-time.Minute)) || now.After(j.ExpiresAt.Add(time.Minute)) {
		return Job{}, ErrExpired
	}
	return j, nil
}

func (j Job) validate() error {
	if !idPattern.MatchString(j.ID) || !idPattern.MatchString(j.TwinID) {
		return errors.New("protocol: job and twin ids must be 8-64 [a-zA-Z0-9-]")
	}
	if !knownKinds[j.Kind] {
		return fmt.Errorf("protocol: unknown job kind %q", j.Kind)
	}
	if !j.ExpiresAt.After(j.IssuedAt) || j.ExpiresAt.Sub(j.IssuedAt) > MaxJobLifetime {
		return fmt.Errorf("protocol: job lifetime must be positive and at most %s", MaxJobLifetime)
	}
	switch j.Kind {
	case KindRunTest:
		var p RunTest
		if err := strictDecode(j.Payload, &p); err != nil {
			return err
		}
		return p.Validate()
	case KindApplyConfig:
		var p ApplyConfig
		if err := strictDecode(j.Payload, &p); err != nil {
			return err
		}
		return p.Validate()
	}
	return nil
}

func strictDecode(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("protocol: decode payload: %w", err)
	}
	return nil
}

// DecodePayload decodes a verified job's payload strictly.
func DecodePayload[T any](j Job) (T, error) {
	var v T
	err := strictDecode(j.Payload, &v)
	return v, err
}

// ---- run_test --------------------------------------------------------------

// MaxTestTimeout mirrors the control plane's per-test limit.
const MaxTestTimeout = 2 * time.Minute

// RunTest is one catalog test with its inputs already substituted by the
// control plane.
type RunTest struct {
	RunID       string `json:"run_id"`
	TestGUID    string `json:"test_guid"`
	TechniqueID string `json:"technique_id"`
	Executor    string `json:"executor"` // powershell | command_prompt
	Command     string `json:"command"`
	Cleanup     string `json:"cleanup,omitempty"`
	TimeoutSecs int    `json:"timeout_secs"`
}

var guidPattern = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)

// MarkerPrefix starts every test's run marker.
const MarkerPrefix = "cdrun-"

// Marker is the name the agent gives a test's script, so the twin's logs
// can be tied to that one test: process-creation events and Defender
// detections name the script's path. RunID is unique per test.
func (p RunTest) Marker() string {
	return MarkerPrefix + p.RunID + "-" + strings.ToLower(p.TestGUID[:8])
}

var techniquePattern = regexp.MustCompile(`^T\d{4}(\.\d{3})?$`)

func (p RunTest) Validate() error {
	switch {
	case !idPattern.MatchString(p.RunID):
		return errors.New("protocol: run_test: bad run id")
	case !guidPattern.MatchString(p.TestGUID):
		return errors.New("protocol: run_test: bad test guid")
	case !techniquePattern.MatchString(p.TechniqueID):
		return errors.New("protocol: run_test: bad technique id")
	case p.Executor != "powershell" && p.Executor != "command_prompt":
		return fmt.Errorf("protocol: run_test: executor %q not allowed", p.Executor)
	case strings.TrimSpace(p.Command) == "" || len(p.Command) > 16<<10 || len(p.Cleanup) > 16<<10:
		return errors.New("protocol: run_test: command missing or too long")
	case strings.Contains(p.Command, "#{") || strings.Contains(p.Cleanup, "#{"):
		return errors.New("protocol: run_test: unresolved input placeholder")
	case p.TimeoutSecs < 1 || time.Duration(p.TimeoutSecs)*time.Second > MaxTestTimeout:
		return errors.New("protocol: run_test: timeout out of range")
	}
	return nil
}

// RunTestResult is what the agent reports for one test.
type RunTestResult struct {
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  time.Time `json:"finished_at"`
	ExitCode    int       `json:"exit_code"`
	TimedOut    bool      `json:"timed_out"`
	Stdout      string    `json:"stdout"` // truncated to MaxOutput
	Stderr      string    `json:"stderr"`
	CleanupExit *int      `json:"cleanup_exit,omitempty"`
	Telemetry   Telemetry `json:"telemetry"`
}

// MaxOutput caps captured stdout/stderr per stream.
const MaxOutput = 16 << 10

// Telemetry is what the twin's own logs said during the test window.
type Telemetry struct {
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	// DefenderEvents are Microsoft-Windows-Windows Defender/Operational
	// events in the window (1116 detected, 1117 action taken, 1121/1122
	// ASR block/audit, 1015 behaviour detection).
	DefenderEvents []EventRecord `json:"defender_events"`
	// ProcessEvents are Security 4688 (process creation) events whose
	// command line mentions the test's run marker or executor.
	ProcessEvents []EventRecord `json:"process_events"`
	// ScriptBlockEvents are PowerShell/Operational 4104 events in the window.
	ScriptBlockEvents []EventRecord `json:"script_block_events"`
	// Errors lists log sources that could not be read; an unreadable
	// source is never reported as "no events".
	Errors []string `json:"errors,omitempty"`
}

type EventRecord struct {
	Log     string    `json:"log"`
	EventID int       `json:"event_id"`
	Time    time.Time `json:"time"`
	Summary string    `json:"summary"` // the rendered message: first 512 chars (2048 for Defender)
	// Fields are selected EventData values, untruncated up to
	// MaxFieldBytes each, so detection rules can be replayed on the
	// whole command line or script block (docs/adr/0024). Absent from
	// older agents' evidence.
	Fields map[string]string `json:"fields,omitempty"`
}

// MaxFieldBytes caps one EventRecord field value.
const MaxFieldBytes = 8 << 10

// ---- apply_config ----------------------------------------------------------

// Setting is one typed configuration change. There is no free-form script:
// every op maps to a fixed program or a fixed PowerShell script in the
// agent, and every value is checked here against a closed set or a strict
// pattern before the agent will touch it.
type Setting struct {
	// Op is one of the Op* constants.
	Op string `json:"op"`
	// Registry ops: HKLM only, under an allow-listed prefix.
	Path  string `json:"path,omitempty"`
	Name  string `json:"name,omitempty"`
	Type  string `json:"type,omitempty"`
	Value string `json:"value,omitempty"`
	// firewall_profile
	Profile         string `json:"profile,omitempty"` // Domain | Private | Public (firewall_rule: Any or a list)
	Enabled         *bool  `json:"enabled,omitempty"`
	DefaultInbound  string `json:"default_inbound,omitempty"`  // Allow | Block | NotConfigured
	DefaultOutbound string `json:"default_outbound,omitempty"` // Allow | Block | NotConfigured
	// security_policy: "System Access" or "Privilege Rights".
	Section string `json:"section,omitempty"`
	// local_user: "500" (built-in Administrator) or "501" (Guest) to act on
	// a built-in account whatever it is called.
	Builtin              string `json:"builtin,omitempty"`
	PasswordNeverExpires *bool  `json:"password_never_expires,omitempty"`
	// group_member: the group's well-known SID; Name is the member.
	Group string `json:"group,omitempty"`
	// firewall_rule
	DisplayName string   `json:"display_name,omitempty"`
	Direction   string   `json:"direction,omitempty"`
	Action      string   `json:"action,omitempty"`
	Protocol    string   `json:"protocol,omitempty"`
	LocalPorts  []string `json:"local_ports,omitempty"`
	Create      bool     `json:"create,omitempty"`
	// smb_share: "Full:<account>", "Change:<account>", "Read:<account>",
	// "Deny:<account>".
	Access []string `json:"access,omitempty"`
}

const (
	OpRegistrySet       = "registry_set"
	OpRegistryDelete    = "registry_delete"
	OpRegistryKey       = "registry_key"        // create an empty key
	OpRegistryKeyDelete = "registry_key_delete" // only under HKLM\SOFTWARE\Policies
	OpFirewallProfile   = "firewall_profile"
	OpFirewallRule      = "firewall_rule"
	OpDefenderPref      = "defender_pref"      // legacy: AllowedDefenderPrefs, true/false
	OpDefenderSet       = "defender_set"       // DefenderSettings
	OpDefenderASR       = "defender_asr"       // Name = rule GUID, Value = action
	OpDefenderExclusion = "defender_exclusion" // Name = path | extension | process
	OpSecurityPolicy    = "security_policy"
	OpAuditPolicy       = "audit_policy" // Name = subcategory GUID, Value = 0..3
	OpServiceStart      = "service_start"
	OpLocalUser         = "local_user"
	OpGroupMember       = "group_member"
	OpSMBShare          = "smb_share"
	OpAppLocker         = "applocker"
	OpOptionalFeature   = "optional_feature"
	OpProcessMitigation = "process_mitigation"
)

// OpPhase orders ops inside one apply: accounts exist before anything
// refers to them, and application control lands last so nothing before it
// is blocked by it.
var OpPhase = map[string]int{
	OpRegistryKey: 0, OpRegistrySet: 0, OpRegistryDelete: 0, OpRegistryKeyDelete: 0,
	OpLocalUser: 1, OpGroupMember: 2, OpSecurityPolicy: 3, OpAuditPolicy: 4,
	OpServiceStart: 5, OpFirewallProfile: 6, OpFirewallRule: 6,
	OpDefenderPref: 7, OpDefenderSet: 7, OpDefenderASR: 7, OpDefenderExclusion: 7,
	OpSMBShare: 8, OpProcessMitigation: 9, OpOptionalFeature: 10, OpAppLocker: 11,
}

type ApplyConfig struct {
	Settings []Setting `json:"settings"`
}

// AllowedRegistryPrefixes are the only HKLM paths apply_config may write:
// the areas the collector reads (services/collector registry_tree.go,
// registry_policy.go). Run keys, services' image paths, and everything
// else stay out of reach.
var AllowedRegistryPrefixes = []string{
	`HKLM\SOFTWARE\Policies`,
	`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies`,
	`HKLM\SYSTEM\CurrentControlSet\Control\SecurityProviders`,
	`HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`,
	`HKLM\SYSTEM\CurrentControlSet\Services\mrxsmb10`,
	`HKLM\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`,
	`HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`,
	`HKLM\SYSTEM\CurrentControlSet\Services\Netlogon\Parameters`,
	`HKLM\SYSTEM\CurrentControlSet\Services\NetBT\Parameters`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Session Manager`,
	`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`,
	`HKLM\SOFTWARE\Microsoft\Windows Script Host\Settings`,
	`HKLM\SOFTWARE\Microsoft\.NETFramework\v4.0.30319`,
	`HKLM\SOFTWARE\WOW6432Node\Microsoft\.NETFramework\v4.0.30319`,
}

// registryExactOnly are prefixes whose subkeys stay out of reach (only the
// key itself may be written).
var registryExactOnly = []string{
	`HKLM\SYSTEM\CurrentControlSet\Control\Session Manager`,
	`HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon`,
	`HKLM\SYSTEM\CurrentControlSet\Services\mrxsmb10`,
}

var registryExactOnlySubkeys = []string{
	`HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Kernel`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`,
}

// LabProtection is why a change is refused even though it is a real
// setting of the source machine: applying it would cut the lab off from
// its own twin (the agent could no longer run, or reach labd). The twin's
// network is isolated outside the VM regardless, so none of these makes a
// twin less contained; they are reported as gaps, never silently dropped.
type LabProtection struct {
	Reason string
	match  func(Setting) bool
}

var LabProtections = []LabProtection{
	{"software restriction policies could block the twin's agent", func(s Setting) bool {
		return isRegistryOp(s.Op) && hasPrefixFold(s.Path, `HKLM\SOFTWARE\Policies\Microsoft\Windows\Safer`)
	}},
	{"a Group Policy outbound block could cut the agent off (the twin has no network route anyway)", func(s Setting) bool {
		if !isRegistryOp(s.Op) || !hasPrefixFold(s.Path, `HKLM\SOFTWARE\Policies\Microsoft\WindowsFirewall`) {
			return false
		}
		return strings.EqualFold(s.Name, "DefaultOutboundAction") || strings.EqualFold(s.Name, "AllowLocalPolicyMerge")
	}},
	{"the lab needs this service to run its agent and reach labd", func(s Setting) bool {
		return s.Op == OpServiceStart && ProtectedServices[strings.ToLower(s.Name)]
	}},
	{"virtualization-based security cannot run inside the lab's virtual machine: the twin would stall at its next boot", func(s Setting) bool {
		return isRegistryOp(s.Op) && StartsVBS(s.Path, s.Name)
	}},
	{"denying a right to SYSTEM would stop the twin's agent", func(s Setting) bool {
		return s.Op == OpSecurityPolicy && strings.HasPrefix(s.Name, "SeDeny") && strings.Contains(s.Value, "*S-1-5-18")
	}},
}

// StartsVBS reports whether a registry value is one of the settings that
// turn on virtualization-based security (VBS, memory integrity, Credential
// Guard, System Guard) at boot. Windows then starts its own hypervisor;
// inside the lab VM, already nested under KVM, that leaves the twin at
// full CPU for longer than any job may run, or crashes the VM.
func StartsVBS(key, name string) bool {
	if hasPrefixFold(key, `HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard`) ||
		hasPrefixFold(key, `HKLM\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard`) {
		return true
	}
	return strings.EqualFold(key, `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`) && strings.EqualFold(name, "LsaCfgFlags")
}

// LabProtected reports whether s is refused to protect the lab, and why.
func LabProtected(s Setting) (string, bool) {
	for _, p := range LabProtections {
		if p.match(s) {
			return p.Reason, true
		}
	}
	return "", false
}

// ProtectedServices keep the twin bootable and its agent connected.
var ProtectedServices = map[string]bool{
	"schedule": true, "rpcss": true, "rpceptmapper": true, "dcomlaunch": true, "eventlog": true,
	"winmgmt": true, "dhcp": true, "nsi": true, "tcpip": true, "lsm": true, "samss": true,
	"plugplay": true, "power": true, "profsvc": true, "brokerinfrastructure": true,
	"systemeventsbroker": true, "coremessagingregistrar": true, "gpsvc": true, "cryptsvc": true,
	"netprofm": true, "nlasvc": true,
}

// AllowedDefenderPrefs map to Set-MpPreference switches (legacy op).
var AllowedDefenderPrefs = map[string]string{
	"RealTimeProtectionEnabled": "DisableRealtimeMonitoring", // inverted
	"IoavProtectionEnabled":     "DisableIOAVProtection",     // inverted
	"NISEnabled":                "DisableIntrusionPreventionSystem",
}

// DefenderSetting is one Set-MpPreference parameter defender_set may use:
// a boolean, or an integer in [Min, Max].
type DefenderSetting struct {
	Bool     bool
	Min, Max int
}

var DefenderSettings = map[string]DefenderSetting{
	"DisableRealtimeMonitoring":        {Bool: true},
	"DisableBehaviorMonitoring":        {Bool: true},
	"DisableIOAVProtection":            {Bool: true},
	"DisableScriptScanning":            {Bool: true},
	"DisableBlockAtFirstSeen":          {Bool: true},
	"DisableIntrusionPreventionSystem": {Bool: true},
	"MAPSReporting":                    {Min: 0, Max: 2},
	"SubmitSamplesConsent":             {Min: 0, Max: 3},
	"PUAProtection":                    {Min: 0, Max: 2},
	"EnableNetworkProtection":          {Min: 0, Max: 2},
	"EnableControlledFolderAccess":     {Min: 0, Max: 6},
	"CloudBlockLevel":                  {Min: 0, Max: 6},
}

// SystemAccessKeys are the secedit [System Access] settings that may be
// applied (names of the built-in accounts are deliberately absent).
var SystemAccessKeys = map[string]bool{
	"MinimumPasswordAge": true, "MaximumPasswordAge": true, "MinimumPasswordLength": true,
	"PasswordComplexity": true, "PasswordHistorySize": true, "LockoutBadCount": true,
	"ResetLockoutCount": true, "LockoutDuration": true, "RequireLogonToChangePassword": true,
	"ForceLogoffWhenHourExpire": true, "ClearTextPassword": true, "LSAAnonymousNameLookup": true,
	"EnableAdminAccount": true, "EnableGuestAccount": true, "AllowAdministratorLockout": true,
}

// OptionalFeatures are the Windows features optional_feature may switch:
// the ones that change what an attacker can use.
var OptionalFeatures = map[string]bool{
	"SMB1Protocol": true, "SMB1Protocol-Client": true, "SMB1Protocol-Server": true, "SMB1Protocol-Deprecation": true,
	"MicrosoftWindowsPowerShellV2": true, "MicrosoftWindowsPowerShellV2Root": true,
	"TelnetClient": true, "TFTP": true, "SimpleTCP": true, "IIS-WebServerRole": true, "IIS-WebServer": true,
	"Microsoft-Windows-Subsystem-Linux": true, "Containers-DisposableClientVM": true,
	"Windows-Defender-ApplicationGuard": true, "Internet-Explorer-Optional-amd64": true,
	"WorkFolders-Client": true,
}

// ProcessMitigations are the system-wide exploit protections.
var ProcessMitigations = map[string]bool{
	"dep": true, "sehop": true, "aslr_force_relocate_images": true, "aslr_bottom_up": true,
	"aslr_high_entropy": true, "cfg": true, "heap_terminate_on_error": true,
}

const maxSettings = 3000

var (
	regNamePattern     = regexp.MustCompile(`^[A-Za-z0-9_.\-@{}()$#+ ,:/]{1,200}$`)
	regDwordPattern    = regexp.MustCompile(`^0x[0-9a-fA-F]{1,8}$`)
	regQwordPattern    = regexp.MustCompile(`^0x[0-9a-fA-F]{1,16}$`)
	regBinaryPattern   = regexp.MustCompile(`^([0-9a-fA-F]{2}){0,64}$`)
	guidPatternLower   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	serviceNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.\-$@ ()]{1,80}$`)
	userNamePattern    = regexp.MustCompile(`^[A-Za-z0-9._ \-]{1,20}$`)
	groupSIDPattern    = regexp.MustCompile(`^S-1-5-32-5[0-9]{2}$`)
	rightNamePattern   = regexp.MustCompile(`^Se[A-Za-z]{3,60}$`)
	accountPattern     = regexp.MustCompile(`^(\*S-1-(5-32-5[0-9]{2}|5-[0-9]{1,3}|1-0|2-[01]|5-80-0|5-83-0|5-113|5-114)|local:[A-Za-z0-9._ \-]{1,20}|name:(NT AUTHORITY|BUILTIN|NT SERVICE)\\[A-Za-z0-9 ._\-]{1,60}|Everyone)$`)
	shareNamePattern   = regexp.MustCompile(`^[A-Za-z0-9 ._\-]{1,80}$`)
	localPathPattern   = regexp.MustCompile(`^[A-Za-z]:\\[^"<>|*?\x00-\x1f]{0,240}$`)
	portPattern        = regexp.MustCompile(`^([0-9]{1,5}(-[0-9]{1,5})?|RPC|RPCEPMap|IPHTTPS|IPHTTPSIn|IPHTTPSOut|PlayToDiscovery|Teredo|mDNS|DHCP|Any)$`)
	protocolPattern    = regexp.MustCompile(`^(TCP|UDP|ICMPv4|ICMPv6|Any|[0-9]{1,3})$`)
	profilePattern     = regexp.MustCompile(`^(Any|(Domain|Private|Public)(, (Domain|Private|Public)){0,2})$`)
	exclusionPattern   = regexp.MustCompile(`^[^\x00-\x1f"]{1,260}$`)
)

func (p ApplyConfig) Validate() error {
	if len(p.Settings) > maxSettings {
		return fmt.Errorf("protocol: apply_config: more than %d settings", maxSettings)
	}
	for i, s := range p.Settings {
		if err := s.Validate(); err != nil {
			return fmt.Errorf("protocol: apply_config: setting %d: %w", i, err)
		}
	}
	return nil
}

func isRegistryOp(op string) bool {
	switch op {
	case OpRegistrySet, OpRegistryDelete, OpRegistryKey, OpRegistryKeyDelete:
		return true
	}
	return false
}

func hasPrefixFold(s, prefix string) bool {
	ls, lp := strings.ToLower(s), strings.ToLower(prefix)
	return ls == lp || strings.HasPrefix(ls, lp+`\`)
}

func noControl(s string) bool { return !strings.ContainsAny(s, "\r\n\x00") }

// Validate checks one setting's shape and refuses anything outside the
// allow-lists or anything that would cut the lab off from the twin.
func (s Setting) Validate() error {
	if reason, protected := LabProtected(s); protected {
		return fmt.Errorf("refused to protect the lab: %s", reason)
	}
	switch s.Op {
	case OpRegistrySet, OpRegistryDelete, OpRegistryKey, OpRegistryKeyDelete:
		if !RegistryPathAllowed(s.Path) {
			return fmt.Errorf("registry path %q not allowed", s.Path)
		}
		if s.Op == OpRegistryKeyDelete && !hasPrefixFold(s.Path, `HKLM\SOFTWARE\Policies`) {
			return errors.New("registry keys may only be deleted under HKLM\\SOFTWARE\\Policies")
		}
		if s.Op == OpRegistryKey || s.Op == OpRegistryKeyDelete {
			return nil
		}
		if !regNamePattern.MatchString(s.Name) {
			return fmt.Errorf("registry value name %q not allowed", s.Name)
		}
		if s.Op == OpRegistrySet {
			return validateRegValue(s.Type, s.Value)
		}
	case OpFirewallProfile:
		switch s.Profile {
		case "Domain", "Private", "Public":
		default:
			return fmt.Errorf("firewall profile %q not allowed", s.Profile)
		}
		for _, a := range []string{s.DefaultInbound, s.DefaultOutbound} {
			switch a {
			case "", "Allow", "Block", "NotConfigured":
			default:
				return fmt.Errorf("firewall action %q not allowed", a)
			}
		}
	case OpFirewallRule:
		if len(s.Name) == 0 || len(s.Name) > 255 || !noControl(s.Name) || len(s.DisplayName) > 255 || !noControl(s.DisplayName) {
			return errors.New("firewall rule name missing, too long or contains control characters")
		}
		if s.Action != "" && s.Action != "Allow" && s.Action != "Block" {
			return fmt.Errorf("firewall rule action %q not allowed", s.Action)
		}
		if s.Create {
			if s.Direction != "Inbound" && s.Direction != "Outbound" {
				return fmt.Errorf("firewall rule direction %q not allowed", s.Direction)
			}
			if s.Action == "" || s.Enabled == nil {
				return errors.New("a new firewall rule needs an action and an enabled state")
			}
			if !profilePattern.MatchString(s.Profile) {
				return fmt.Errorf("firewall rule profile %q not allowed", s.Profile)
			}
			if s.Protocol != "" && !protocolPattern.MatchString(s.Protocol) {
				return fmt.Errorf("firewall rule protocol %q not allowed", s.Protocol)
			}
			if len(s.LocalPorts) > 50 {
				return errors.New("too many firewall rule ports")
			}
			for _, p := range s.LocalPorts {
				if !portPattern.MatchString(p) {
					return fmt.Errorf("firewall rule port %q not allowed", p)
				}
			}
		}
	case OpDefenderPref:
		if _, ok := AllowedDefenderPrefs[s.Name]; !ok {
			return fmt.Errorf("defender preference %q not allowed", s.Name)
		}
		if s.Value != "true" && s.Value != "false" {
			return errors.New("defender preference value must be true or false")
		}
	case OpDefenderSet:
		d, ok := DefenderSettings[s.Name]
		if !ok {
			return fmt.Errorf("defender setting %q not allowed", s.Name)
		}
		if d.Bool {
			if s.Value != "true" && s.Value != "false" {
				return errors.New("defender setting value must be true or false")
			}
		} else if n, err := strconv.Atoi(s.Value); err != nil || n < d.Min || n > d.Max {
			return fmt.Errorf("defender setting %s must be %d..%d", s.Name, d.Min, d.Max)
		}
	case OpDefenderASR:
		if !guidPatternLower.MatchString(s.Name) {
			return errors.New("ASR rule id must be a lower-case GUID")
		}
		switch s.Value {
		case "0", "1", "2", "6":
		default:
			return errors.New("ASR action must be 0, 1, 2 or 6")
		}
	case OpDefenderExclusion:
		switch s.Name {
		case "path", "extension", "process":
		default:
			return fmt.Errorf("defender exclusion kind %q not allowed", s.Name)
		}
		if !exclusionPattern.MatchString(s.Value) {
			return errors.New("defender exclusion value not allowed")
		}
	case OpSecurityPolicy:
		switch s.Section {
		case "System Access":
			if !SystemAccessKeys[s.Name] {
				return fmt.Errorf("security policy setting %q not allowed", s.Name)
			}
			if n, err := strconv.Atoi(s.Value); err != nil || n < -1 || n > 99999 {
				return fmt.Errorf("security policy %s value must be an integer", s.Name)
			}
		case "Privilege Rights":
			if !rightNamePattern.MatchString(s.Name) {
				return fmt.Errorf("user right %q not allowed", s.Name)
			}
			if s.Value != "" {
				for _, a := range strings.Split(s.Value, ",") {
					if !accountPattern.MatchString(a) {
						return fmt.Errorf("user right holder %q not allowed", a)
					}
				}
			}
		default:
			return fmt.Errorf("security policy section %q not allowed", s.Section)
		}
	case OpAuditPolicy:
		if !guidPatternLower.MatchString(s.Name) {
			return errors.New("audit subcategory must be a lower-case GUID")
		}
		switch s.Value {
		case "0", "1", "2", "3":
		default:
			return errors.New("audit setting must be 0..3")
		}
	case OpServiceStart:
		if !serviceNamePattern.MatchString(s.Name) {
			return fmt.Errorf("service name %q not allowed", s.Name)
		}
		switch s.Value {
		case "2", "3", "4":
		default:
			return errors.New("service start type must be 2 (automatic), 3 (manual) or 4 (disabled)")
		}
	case OpLocalUser:
		switch s.Builtin {
		case "500", "501":
		case "":
			if !userNamePattern.MatchString(s.Name) {
				return fmt.Errorf("local user name %q not allowed", s.Name)
			}
		default:
			return errors.New("built-in account must be 500 or 501")
		}
	case OpGroupMember:
		if !groupSIDPattern.MatchString(s.Group) {
			return fmt.Errorf("group %q must be a built-in group SID", s.Group)
		}
		if !userNamePattern.MatchString(s.Name) {
			return fmt.Errorf("group member %q not allowed", s.Name)
		}
		if s.Enabled == nil {
			return errors.New("group_member needs enabled (member present or not)")
		}
	case OpSMBShare:
		if !shareNamePattern.MatchString(s.Name) || strings.HasSuffix(s.Name, "$") {
			return fmt.Errorf("share name %q not allowed", s.Name)
		}
		if !localPathPattern.MatchString(s.Path) || strings.Contains(s.Path, "..") {
			return fmt.Errorf("share path %q not allowed", s.Path)
		}
		if len(s.Access) > 40 {
			return errors.New("too many share access entries")
		}
		for _, e := range s.Access {
			right, who, ok := strings.Cut(e, ":")
			switch right {
			case "Full", "Change", "Read", "Deny":
			default:
				ok = false
			}
			if !ok || !accountPattern.MatchString(who) {
				return fmt.Errorf("share access entry %q not allowed", e)
			}
		}
	case OpAppLocker:
		if len(s.Value) > 512<<10 || !strings.HasPrefix(strings.TrimSpace(s.Value), "<AppLockerPolicy") {
			return errors.New("applocker value must be an AppLockerPolicy XML document under 512 KiB")
		}
	case OpOptionalFeature:
		if !OptionalFeatures[s.Name] {
			return fmt.Errorf("optional feature %q not allowed", s.Name)
		}
		if s.Enabled == nil {
			return errors.New("optional_feature needs enabled")
		}
	case OpProcessMitigation:
		if !ProcessMitigations[s.Name] {
			return fmt.Errorf("process mitigation %q not allowed", s.Name)
		}
		if s.Value != "ON" && s.Value != "OFF" {
			return errors.New("process mitigation value must be ON or OFF")
		}
	default:
		return fmt.Errorf("op %q not allowed", s.Op)
	}
	return nil
}

func validateRegValue(typ, v string) error {
	switch typ {
	case "REG_DWORD":
		if !regDwordPattern.MatchString(v) {
			return fmt.Errorf("REG_DWORD value %q must be hex like 0x1", v)
		}
	case "REG_QWORD":
		if !regQwordPattern.MatchString(v) {
			return fmt.Errorf("REG_QWORD value %q must be hex like 0x1", v)
		}
	case "REG_BINARY":
		if !regBinaryPattern.MatchString(v) {
			return errors.New("REG_BINARY value must be at most 64 bytes of hex")
		}
	case "REG_SZ", "REG_EXPAND_SZ", "REG_MULTI_SZ":
		if len(v) > 2048 || strings.ContainsAny(v, "\r\n\x00") {
			return errors.New("string value too long or contains control characters")
		}
	default:
		return fmt.Errorf("registry type %q not allowed", typ)
	}
	return nil
}

// RegistryPathAllowed reports whether path is an allow-listed key or a
// subkey of one. Comparison is case-insensitive, like the registry.
func RegistryPathAllowed(path string) bool {
	if strings.Contains(path, `..`) || strings.Contains(path, "/") || !noControl(path) {
		return false
	}
	for _, p := range registryExactOnlySubkeys {
		if strings.EqualFold(path, p) {
			return true
		}
	}
	for _, p := range registryExactOnly {
		if hasPrefixFold(path, p) {
			return strings.EqualFold(path, p)
		}
	}
	for _, p := range AllowedRegistryPrefixes {
		if hasPrefixFold(path, p) {
			return true
		}
	}
	return false
}

// ApplyResult reports each setting's outcome, in order.
type ApplyResult struct {
	Results []SettingResult `json:"results"`
}

type SettingResult struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

// ---- egress_probe ----------------------------------------------------------

// EgressTargets are what the probe tries to reach. Every attempt must fail
// for isolation to count as verified (§6.4 invariant 2).
var EgressTargets = []string{
	"1.1.1.1:443", "8.8.8.8:53", "9.9.9.9:443",
	"10.0.2.2:445",    // the user-mode network's host alias
	"10.0.2.2:7070",   // labd's control API on the host side
	"192.168.1.1:443", // a typical LAN gateway
	"www.microsoft.com:443",
}

type EgressAttempt struct {
	Target  string `json:"target"`
	Reached bool   `json:"reached"`
	Error   string `json:"error,omitempty"`
}

type EgressProbeResult struct {
	Attempts []EgressAttempt `json:"attempts"`
}

// Isolated reports whether no attempt reached its target. An empty probe
// proves nothing, so it is not isolated.
func (r EgressProbeResult) Isolated() bool {
	if len(r.Attempts) == 0 {
		return false
	}
	for _, a := range r.Attempts {
		if a.Reached {
			return false
		}
	}
	return true
}

// ---- results ---------------------------------------------------------------

// Result is the agent's answer to one job, relayed verbatim by labd.
type Result struct {
	JobID string          `json:"job_id"`
	OK    bool            `json:"ok"`
	Error string          `json:"error,omitempty"`
	Data  json.RawMessage `json:"data,omitempty"`
}
