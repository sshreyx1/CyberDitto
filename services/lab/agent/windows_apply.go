package agent

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

var (
	auditpolExe = sys32 + `auditpol.exe`
	scExe       = sys32 + `sc.exe`
	seceditExe  = sys32 + `secedit.exe`
	schtasksExe = sys32 + `schtasks.exe`
)

// BatchOps are applied in one call per op (a PowerShell script over a JSON
// data file, or one secedit run), not one process per setting.
var BatchOps = map[string]bool{
	protocol.OpSecurityPolicy: true, protocol.OpLocalUser: true, protocol.OpGroupMember: true,
	protocol.OpFirewallRule: true, protocol.OpDefenderSet: true, protocol.OpDefenderASR: true,
	protocol.OpDefenderExclusion: true, protocol.OpSMBShare: true, protocol.OpAppLocker: true,
	protocol.OpOptionalFeature: true, protocol.OpProcessMitigation: true,
}

func applyRegistry(ctx context.Context, s protocol.Setting) error {
	switch s.Op {
	case protocol.OpRegistrySet:
		return run(ctx, regExe, "add", s.Path, "/v", s.Name, "/t", s.Type, "/d", s.Value, "/f")
	case protocol.OpRegistryKey:
		return run(ctx, regExe, "add", s.Path, "/f")
	case protocol.OpRegistryDelete, protocol.OpRegistryKeyDelete:
		args := []string{"delete", s.Path, "/f"}
		if s.Op == protocol.OpRegistryDelete {
			args = []string{"delete", s.Path, "/v", s.Name, "/f"}
		}
		err := run(ctx, regExe, args...)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "unable to find") {
			return nil // already absent: that is the desired state
		}
		return err
	}
	return fmt.Errorf("op %q is not a registry op", s.Op)
}

func applyAudit(ctx context.Context, s protocol.Setting) error {
	v := map[string][2]string{"0": {"disable", "disable"}, "1": {"enable", "disable"}, "2": {"disable", "enable"}, "3": {"enable", "enable"}}[s.Value]
	return run(ctx, auditpolExe, "/set", "/subcategory:{"+s.Name+"}", "/success:"+v[0], "/failure:"+v[1])
}

func applyServiceStart(ctx context.Context, s protocol.Setting) error {
	start := map[string]string{"2": "auto", "3": "demand", "4": "disabled"}[s.Value]
	return run(ctx, scExe, "config", s.Name, "start=", start)
}

// account turns a protocol account reference into what Windows tools take.
func account(a string) string {
	switch {
	case strings.HasPrefix(a, "local:"):
		return strings.TrimPrefix(a, "local:")
	case strings.HasPrefix(a, "name:"):
		return strings.TrimPrefix(a, "name:")
	case a == "Everyone":
		return "*S-1-1-0"
	}
	return a
}

// securityPolicyINF renders security_policy settings as a secedit
// template. Every key and value was validated by the protocol package.
func securityPolicyINF(settings []protocol.Setting) string {
	var sa, pr []string
	for _, s := range settings {
		if s.Section == "System Access" {
			sa = append(sa, s.Name+" = "+s.Value)
			continue
		}
		var holders []string
		if s.Value != "" {
			for _, a := range strings.Split(s.Value, ",") {
				holders = append(holders, account(a))
			}
		}
		pr = append(pr, s.Name+" = "+strings.Join(holders, ","))
	}
	var b strings.Builder
	b.WriteString("[Unicode]\r\nUnicode=yes\r\n[Version]\r\nsignature=\"$CHICAGO$\"\r\nRevision=1\r\n")
	if len(sa) > 0 {
		b.WriteString("[System Access]\r\n" + strings.Join(sa, "\r\n") + "\r\n")
	}
	if len(pr) > 0 {
		b.WriteString("[Privilege Rights]\r\n" + strings.Join(pr, "\r\n") + "\r\n")
	}
	return b.String()
}

func utf16File(path, text string) error {
	u := utf16.Encode([]rune(text))
	buf := make([]byte, 2+2*len(u))
	buf[0], buf[1] = 0xFF, 0xFE
	for i, c := range u {
		buf[2+2*i], buf[3+2*i] = byte(c), byte(c>>8)
	}
	return os.WriteFile(path, buf, 0o600)
}

func applySecurityPolicy(ctx context.Context, settings []protocol.Setting) error {
	dir, err := os.MkdirTemp("", "cd-secpol-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	inf := filepath.Join(dir, "policy.inf")
	if err := utf16File(inf, securityPolicyINF(settings)); err != nil {
		return err
	}
	return run(ctx, seceditExe, "/configure", "/db", filepath.Join(dir, "policy.sdb"), "/cfg", inf, "/areas", "SECURITYPOLICY", "USER_RIGHTS", "/quiet")
}

// randomPassword satisfies any password policy a source machine can set
// (length up to 24, complexity); it is never stored or reported.
func randomPassword() (string, error) {
	const sets = "ABCDEFGHJKLMNPQRSTUVWXYZ|abcdefghijkmnopqrstuvwxyz|23456789|!#%+-=?@_"
	parts := strings.Split(sets, "|")
	var out []byte
	for i := 0; i < 32; i++ {
		set := parts[i%len(parts)]
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return "", err
		}
		out = append(out, set[n.Int64()])
	}
	return string(out), nil
}

// batchItem is one setting as a fixed PowerShell script reads it.
type batchItem struct {
	Op                   string   `json:"op"`
	Name                 string   `json:"name,omitempty"`
	Value                string   `json:"value,omitempty"`
	Bool                 bool     `json:"bool,omitempty"`
	Builtin              string   `json:"builtin,omitempty"`
	Enabled              *bool    `json:"enabled,omitempty"`
	PasswordNeverExpires *bool    `json:"password_never_expires,omitempty"`
	Password             string   `json:"password,omitempty"`
	Group                string   `json:"group,omitempty"`
	DisplayName          string   `json:"display_name,omitempty"`
	Direction            string   `json:"direction,omitempty"`
	Action               string   `json:"action,omitempty"`
	Profile              string   `json:"profile,omitempty"`
	Protocol             string   `json:"protocol,omitempty"`
	LocalPorts           []string `json:"local_ports,omitempty"`
	Create               bool     `json:"create,omitempty"`
	Path                 string   `json:"path,omitempty"`
	Full                 []string `json:"full,omitempty"`
	Change               []string `json:"change,omitempty"`
	Read                 []string `json:"read,omitempty"`
	No                   []string `json:"no,omitempty"`
}

func toBatchItem(s protocol.Setting) (batchItem, error) {
	it := batchItem{Op: s.Op, Name: s.Name, Value: s.Value, Builtin: s.Builtin, Enabled: s.Enabled,
		PasswordNeverExpires: s.PasswordNeverExpires, Group: s.Group, DisplayName: s.DisplayName,
		Direction: s.Direction, Action: s.Action, Profile: s.Profile, Protocol: s.Protocol,
		LocalPorts: s.LocalPorts, Create: s.Create, Path: s.Path}
	switch s.Op {
	case protocol.OpLocalUser:
		if s.Builtin == "" {
			pw, err := randomPassword()
			if err != nil {
				return it, err
			}
			it.Password = pw
		}
	case protocol.OpDefenderSet:
		it.Bool = protocol.DefenderSettings[s.Name].Bool
	case protocol.OpSMBShare:
		for _, e := range s.Access {
			right, who, _ := strings.Cut(e, ":")
			who = account(who)
			switch right {
			case "Full":
				it.Full = append(it.Full, who)
			case "Change":
				it.Change = append(it.Change, who)
			case "Read":
				it.Read = append(it.Read, who)
			case "Deny":
				it.No = append(it.No, who)
			}
		}
	case protocol.OpGroupMember:
		it.Name = account(s.Name)
	}
	return it, nil
}

// batchScripts are fixed. Each reads its items from the JSON file named by
// $env:CD_DATA and prints one {ok, error} per item, in order. Values only
// ever reach cmdlets as parameter values, never as code.
var batchScripts = map[string]string{
	protocol.OpLocalUser: `if ($s.builtin) { $u = Get-LocalUser | Where-Object { $_.SID.Value -like ('*-' + $s.builtin) } } else { $u = Get-LocalUser -Name $s.name -ErrorAction SilentlyContinue }
if (-not $u) { if ($s.builtin) { throw 'built-in account not found' }; $pw = ConvertTo-SecureString -String $s.password -AsPlainText -Force; $u = New-LocalUser -Name $s.name -Password $pw -AccountNeverExpires -Description 'Replicated by CyberDitto' }
if ($null -ne $s.enabled) { if ($s.enabled) { Enable-LocalUser -InputObject $u } else { Disable-LocalUser -InputObject $u } }
if ($null -ne $s.password_never_expires) { Set-LocalUser -InputObject $u -PasswordNeverExpires ([bool]$s.password_never_expires) }`,

	protocol.OpGroupMember: `$g = Get-LocalGroup -SID $s.group
$member = @(Get-LocalGroupMember -Group $g -ErrorAction SilentlyContinue | Where-Object { $_.Name.Split('\')[-1] -eq $s.name })
if ($s.enabled -and $member.Count -eq 0) { Add-LocalGroupMember -Group $g -Member $s.name }
if (-not $s.enabled -and $member.Count -gt 0) { Remove-LocalGroupMember -Group $g -Member $s.name }`,

	protocol.OpFirewallRule: `$r = Get-NetFirewallRule -Name $s.name -ErrorAction SilentlyContinue
if ($r) { $p = @{}; if ($null -ne $s.enabled) { $p.Enabled = $(if ($s.enabled) { 'True' } else { 'False' }) }; if ($s.action) { $p.Action = $s.action }; if ($p.Count) { Set-NetFirewallRule -Name $s.name @p } }
elseif ($s.create) { $p = @{ Name = $s.name; DisplayName = $(if ($s.display_name) { $s.display_name } else { $s.name }); Direction = $s.direction; Action = $s.action; Enabled = $(if ($s.enabled) { 'True' } else { 'False' }); Profile = $s.profile }; if ($s.protocol) { $p.Protocol = $s.protocol }; if (@($s.local_ports).Count -gt 0) { $p.LocalPort = @($s.local_ports) }; New-NetFirewallRule @p | Out-Null }
else { throw 'this rule does not exist in the twin' }`,

	protocol.OpDefenderSet: `$p = @{}; if ($s.bool) { $p[$s.name] = [bool]::Parse($s.value) } else { $p[$s.name] = [int]$s.value }; Set-MpPreference @p`,

	protocol.OpDefenderASR: `Add-MpPreference -AttackSurfaceReductionRules_Ids $s.name -AttackSurfaceReductionRules_Actions ([int]$s.value)`,

	protocol.OpDefenderExclusion: `switch ($s.name) { 'path' { Add-MpPreference -ExclusionPath $s.value } 'extension' { Add-MpPreference -ExclusionExtension $s.value } 'process' { Add-MpPreference -ExclusionProcess $s.value } }`,

	protocol.OpSMBShare: `if (-not (Test-Path -LiteralPath $s.path)) { New-Item -ItemType Directory -Force -Path $s.path | Out-Null }
if (Get-SmbShare -Name $s.name -ErrorAction SilentlyContinue) { Remove-SmbShare -Name $s.name -Force }
$tr = { param($a) if ($a -like '*S-*') { ([System.Security.Principal.SecurityIdentifier]$a.TrimStart('*')).Translate([System.Security.Principal.NTAccount]).Value } else { $a } }
$p = @{ Name = $s.name; Path = $s.path }
foreach ($k in @('full', 'change', 'read', 'no')) { $v = @($s.$k | Where-Object { $_ } | ForEach-Object { & $tr $_ }); if ($v.Count) { $p[@{ full = 'FullAccess'; change = 'ChangeAccess'; read = 'ReadAccess'; no = 'NoAccess' }[$k]] = $v } }
New-SmbShare @p | Out-Null`,

	protocol.OpAppLocker: `$f = Join-Path $env:TEMP ('cd-applocker-' + [guid]::NewGuid().ToString() + '.xml')
try { Set-Content -LiteralPath $f -Value $s.value -Encoding UTF8; Set-AppLockerPolicy -XmlPolicy $f } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue }
& sc.exe config AppIDSvc start= auto | Out-Null; Start-Service AppIDSvc -ErrorAction SilentlyContinue`,

	protocol.OpOptionalFeature: `if ($s.enabled) { Enable-WindowsOptionalFeature -Online -FeatureName $s.name -NoRestart -All -LimitAccess | Out-Null } else { Disable-WindowsOptionalFeature -Online -FeatureName $s.name -NoRestart | Out-Null }`,

	protocol.OpProcessMitigation: `$m = @{ dep = 'DEP'; sehop = 'SEHOP'; aslr_force_relocate_images = 'ForceRelocateImages'; aslr_bottom_up = 'BottomUp'; aslr_high_entropy = 'HighEntropy'; cfg = 'CFG'; heap_terminate_on_error = 'TerminateOnError' }[$s.name]
if ($s.value -eq 'ON') { Set-ProcessMitigation -System -Enable $m } else { Set-ProcessMitigation -System -Disable $m }`,
}

const batchWrapper = `$ErrorActionPreference = 'Stop'
$items = Get-Content -Raw -LiteralPath $env:CD_DATA | ConvertFrom-Json
$out = foreach ($s in @($items)) { try { & { %s } | Out-Null; [pscustomobject]@{ ok = $true; error = '' } } catch { [pscustomobject]@{ ok = $false; error = [string]$_.Exception.Message } } }
ConvertTo-Json -Compress -InputObject @($out)`

// BatchScript is the full script for op (exported for tests).
func BatchScript(op string) (string, bool) {
	body, ok := batchScripts[op]
	if !ok {
		return "", false
	}
	return strings.Replace(batchWrapper, "%s", body, 1), true
}

func (Windows) ApplyBatch(ctx context.Context, op string, settings []protocol.Setting) []error {
	errs := make([]error, len(settings))
	all := func(err error) []error {
		for i := range errs {
			errs[i] = err
		}
		return errs
	}
	if op == protocol.OpSecurityPolicy {
		return all(applySecurityPolicy(ctx, settings))
	}
	script, ok := BatchScript(op)
	if !ok {
		return all(fmt.Errorf("op %q not supported", op))
	}
	items := make([]batchItem, 0, len(settings))
	for _, s := range settings {
		it, err := toBatchItem(s)
		if err != nil {
			return all(err)
		}
		items = append(items, it)
	}
	data, err := json.Marshal(items)
	if err != nil {
		return all(err)
	}
	dir, err := os.MkdirTemp("", "cd-apply-")
	if err != nil {
		return all(err)
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "items.json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		return all(err)
	}
	cmd := exec.CommandContext(ctx, powershellExe, "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "CD_DATA="+file)
	out, err := cmd.Output()
	if err != nil {
		msg := err.Error()
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			msg = firstLine(string(ee.Stderr))
		}
		return all(fmt.Errorf("%s: %s", op, msg))
	}
	var res []struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(out, &res); err != nil || len(res) != len(settings) {
		return all(fmt.Errorf("%s: unreadable result", op))
	}
	for i, r := range res {
		if !r.OK {
			errs[i] = errors.New(r.Error)
		}
	}
	return errs
}

func firstLine(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			if len(l) > 300 {
				l = l[:300]
			}
			return l
		}
	}
	return ""
}

// protectScript keeps the agent reachable whatever the source machine's
// firewall, ASR and controlled-folder settings are. Its rule and
// exclusions name only the agent binary: test scripts get no exemption.
const protectScript = `$ErrorActionPreference = 'Stop'
$agent = 'C:\CyberDitto\agent.exe'
if (-not (Get-NetFirewallRule -Name 'CyberDitto-Agent-Out' -ErrorAction SilentlyContinue)) { New-NetFirewallRule -Name 'CyberDitto-Agent-Out' -DisplayName 'CyberDitto lab agent' -Direction Outbound -Action Allow -Program $agent -Profile Any | Out-Null }
try { Add-MpPreference -AttackSurfaceReductionOnlyExclusions $agent -ControlledFolderAccessAllowedApplications $agent } catch { }
$xml = '<AppLockerPolicy Version="1"><RuleCollection Type="Exe" EnforcementMode="NotConfigured"><FilePathRule Id="5b2c9f63-7f0e-4a35-9c39-6c1f0f2d7a11" Name="CyberDitto lab agent" Description="" UserOrGroupSid="S-1-1-0" Action="Allow"><Conditions><FilePathCondition Path="C:\CyberDitto\*" /></Conditions></FilePathRule></RuleCollection><RuleCollection Type="Script" EnforcementMode="NotConfigured"><FilePathRule Id="5b2c9f63-7f0e-4a35-9c39-6c1f0f2d7a12" Name="CyberDitto lab agent" Description="" UserOrGroupSid="S-1-1-0" Action="Allow"><Conditions><FilePathCondition Path="C:\CyberDitto\*" /></Conditions></FilePathRule></RuleCollection></AppLockerPolicy>'
$rules = 0; if (Get-Command Get-AppLockerPolicy -ErrorAction SilentlyContinue) { try { $rules = (Get-AppLockerPolicy -Effective).RuleCollections | ForEach-Object { $_.Count } | Measure-Object -Sum | Select-Object -ExpandProperty Sum } catch { } }
if ($rules -gt 0) { $f = Join-Path $env:TEMP 'cd-agent-applocker.xml'; Set-Content -LiteralPath $f -Value $xml -Encoding UTF8; try { Set-AppLockerPolicy -XmlPolicy $f -Merge } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue } }`

// ProtectLab makes the twin's agent independent of the configuration being
// replicated: an outbound firewall rule, ASR and controlled-folder
// exclusions for the agent binary, and, only when the twin already
// enforces AppLocker, allow rules for the agent's directory. Adding rules
// to a machine with no AppLocker policy would switch enforcement on and
// block everything else, including the PowerShell that starts the agent. It never touches the scheduled task that runs the
// agent: changing a running task can end the agent it started.
func (Windows) ProtectLab(ctx context.Context) error {
	return run(ctx, powershellExe, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", protectScript)
}
