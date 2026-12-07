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
	Summary string    `json:"summary"` // first 512 chars of the rendered message
}

// ---- apply_config ----------------------------------------------------------

// Setting is one typed configuration change. There is no free-form script.
type Setting struct {
	Op string `json:"op"` // registry_set | registry_delete | firewall_profile | defender_pref
	// Registry ops: HKLM only, path must be under an allow-listed prefix.
	Path  string `json:"path,omitempty"`
	Name  string `json:"name,omitempty"`
	Type  string `json:"type,omitempty"` // REG_DWORD | REG_SZ
	Value string `json:"value,omitempty"`
	// firewall_profile
	Profile         string `json:"profile,omitempty"` // Domain | Private | Public
	Enabled         *bool  `json:"enabled,omitempty"`
	DefaultInbound  string `json:"default_inbound,omitempty"`  // Allow | Block | NotConfigured
	DefaultOutbound string `json:"default_outbound,omitempty"` // Allow | Block | NotConfigured
	// defender_pref: Name is one of AllowedDefenderPrefs, Value "true"/"false".
}

type ApplyConfig struct {
	Settings []Setting `json:"settings"`
}

// AllowedRegistryPrefixes are the only HKLM paths apply_config may write:
// the policy keys the collector reads (services/collector registry_policy.go).
var AllowedRegistryPrefixes = []string{
	`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Lsa`,
	`HKLM\SYSTEM\CurrentControlSet\Control\Terminal Server`,
	`HKLM\SOFTWARE\Policies\Microsoft\Windows NT\Terminal Services`,
	`HKLM\SOFTWARE\Policies\Microsoft\Windows\PowerShell`,
	`HKLM\SYSTEM\CurrentControlSet\Services\mrxsmb10`,
	`HKLM\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`,
	`HKLM\SOFTWARE\Policies\Microsoft\Windows\WinRM\Service`,
	`HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\Explorer`,
}

// AllowedDefenderPrefs map to Set-MpPreference switches.
var AllowedDefenderPrefs = map[string]string{
	"RealTimeProtectionEnabled": "DisableRealtimeMonitoring", // inverted
	"IoavProtectionEnabled":     "DisableIOAVProtection",     // inverted
	"NISEnabled":                "DisableIntrusionPreventionSystem",
}

const maxSettings = 200

var regNamePattern = regexp.MustCompile(`^[A-Za-z0-9_.\- ]{1,128}$`)
var regDwordPattern = regexp.MustCompile(`^0x[0-9a-fA-F]{1,8}$`)

func (p ApplyConfig) Validate() error {
	if len(p.Settings) > maxSettings {
		return fmt.Errorf("protocol: apply_config: more than %d settings", maxSettings)
	}
	for i, s := range p.Settings {
		if err := s.validate(); err != nil {
			return fmt.Errorf("protocol: apply_config: setting %d: %w", i, err)
		}
	}
	return nil
}

func (s Setting) validate() error {
	switch s.Op {
	case "registry_set", "registry_delete":
		if !RegistryPathAllowed(s.Path) {
			return fmt.Errorf("registry path %q not allowed", s.Path)
		}
		if !regNamePattern.MatchString(s.Name) {
			return fmt.Errorf("registry value name %q not allowed", s.Name)
		}
		if s.Op == "registry_set" {
			switch s.Type {
			case "REG_DWORD":
				if !regDwordPattern.MatchString(s.Value) {
					return fmt.Errorf("REG_DWORD value %q must be hex like 0x1", s.Value)
				}
			case "REG_SZ":
				if len(s.Value) > 256 || strings.ContainsAny(s.Value, "\r\n\x00") {
					return errors.New("REG_SZ value too long or contains control characters")
				}
			default:
				return fmt.Errorf("registry type %q not allowed", s.Type)
			}
		}
	case "firewall_profile":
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
	case "defender_pref":
		if _, ok := AllowedDefenderPrefs[s.Name]; !ok {
			return fmt.Errorf("defender preference %q not allowed", s.Name)
		}
		if s.Value != "true" && s.Value != "false" {
			return errors.New("defender preference value must be true or false")
		}
	default:
		return fmt.Errorf("op %q not allowed", s.Op)
	}
	return nil
}

// RegistryPathAllowed reports whether path is an allow-listed key or a
// subkey of one. Comparison is case-insensitive, like the registry.
func RegistryPathAllowed(path string) bool {
	if strings.Contains(path, `..`) || strings.Contains(path, "/") {
		return false
	}
	lp := strings.ToLower(path)
	for _, p := range AllowedRegistryPrefixes {
		lpre := strings.ToLower(p)
		if lp == lpre || strings.HasPrefix(lp, lpre+`\`) {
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
