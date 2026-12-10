// Package remediation holds the reviewed fix templates for failed controls
// and renders them into an exportable PowerShell bundle
// (docs/MASTER_PLAN.md §5.14). Templates over free-form generation: every
// fix here is a fixed, reviewed change with a recorded rollback. Nothing
// in this package applies anything; CyberDitto never changes a production
// machine itself — a person runs the exported bundle.
package remediation

import (
	"fmt"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

// RegSetting is one DWORD a template sets. A present value is compliant if
// it's in Accept (default: just Value) or, when Reject is set, if it's not
// in Reject — mirroring exactly what the compliance control accepts, so the
// bundle never "fixes" a value the control already passes (e.g. it must not
// downgrade RunAsPPL=2, UEFI-locked, to 1). AbsentCompliant means Windows'
// default for an unset value already satisfies the control.
type RegSetting struct {
	Path            string // PowerShell provider path, e.g. HKLM:\SYSTEM\...
	Name            string
	Value           int
	AbsentCompliant bool
	Accept          []int
	Reject          []int
}

func (r RegSetting) accepted() []int {
	if len(r.Accept) > 0 {
		return r.Accept
	}
	return []int{r.Value}
}

// Compliant reports whether a present value v satisfies the setting.
func (r RegSetting) Compliant(v int) bool {
	if len(r.Reject) > 0 {
		for _, x := range r.Reject {
			if v == x {
				return false
			}
		}
		return true
	}
	for _, x := range r.accepted() {
		if v == x {
			return true
		}
	}
	return false
}

// ScriptAction is a non-registry fix as four PowerShell scriptblock
// bodies sharing one contract: Get returns the current state (JSON-
// serialisable, saved for rollback), Test($s) says whether $s is already
// compliant, Set applies the fix, Restore($s) puts back a saved state.
type ScriptAction struct {
	Get     string
	Test    string
	Set     string
	Restore string
}

type Template struct {
	ControlID      string
	Summary        string
	Registry       []RegSetting
	Script         *ScriptAction
	RebootRequired bool
	Risk           string
	// Twin is how a Script fix is applied to a lab twin through the
	// agent's typed operations (registry fixes are translated directly).
	Twin []protocol.Setting
}

// TwinSettings is the fix as agent operations, so it can be applied to a
// twin and the attacks re-run before anyone touches the real machine.
// A template with no twin form returns nil.
func (t Template) TwinSettings() []protocol.Setting {
	if t.Script != nil {
		return append([]protocol.Setting(nil), t.Twin...)
	}
	out := make([]protocol.Setting, 0, len(t.Registry))
	for _, r := range t.Registry {
		out = append(out, protocol.Setting{
			Op: protocol.OpRegistrySet, Path: strings.Replace(r.Path, "HKLM:", "HKLM", 1),
			Name: r.Name, Type: "REG_DWORD", Value: fmt.Sprintf("0x%x", r.Value),
		})
	}
	return out
}

const (
	pathUAC        = `HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`
	pathLSA        = `HKLM:\SYSTEM\CurrentControlSet\Control\Lsa`
	pathRDPTcp     = `HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server\WinStations\RDP-Tcp`
	pathLanmanSrv  = `HKLM:\SYSTEM\CurrentControlSet\Services\LanmanServer\Parameters`
	pathPSScript   = `HKLM:\SOFTWARE\Policies\Microsoft\Windows\PowerShell\ScriptBlockLogging`
	pathWinRM      = `HKLM:\SOFTWARE\Policies\Microsoft\Windows\WinRM\Service`
	pathExplorerPo = `HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\Explorer`
	pathWDigest    = `HKLM:\SYSTEM\CurrentControlSet\Control\SecurityProviders\WDigest`
	pathDNSClient  = `HKLM:\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient`
	pathLanmanWks  = `HKLM:\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`
	pathAuditCmd   = `HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System\Audit`

	guidProcessCreation = `{0CCE922B-69AE-11D9-BED3-505054503030}`
	asrLSASS            = `9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2`
)

// secpolGet reads one [System Access] value through a secedit export.
func secpolGet(name string) string {
	return `$f = Join-Path $env:TEMP ('cd-secpol-' + [guid]::NewGuid().ToString() + '.inf'); try { secedit.exe /export /cfg $f /areas SECURITYPOLICY /quiet | Out-Null; [int]((Get-Content -LiteralPath $f -Encoding Unicode | Where-Object { $_ -match '^` + name + `\s*=' }) -split '=')[1].Trim() } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue }`
}

// asrTemplate turns one Defender attack surface reduction rule to block
// mode, saving and restoring the rule's previous action (0 when it was not
// configured, which Restore writes back as Disabled).
func asrTemplate(controlID, rule, summary, risk string) Template {
	return Template{ControlID: controlID, Summary: summary, Script: &ScriptAction{
		Get:     `$p = Get-MpPreference; $a = 0; $ids = @($p.AttackSurfaceReductionRules_Ids); for ($i = 0; $i -lt $ids.Count; $i++) { if ($ids[$i] -eq '` + rule + `') { $a = [int]@($p.AttackSurfaceReductionRules_Actions)[$i] } }; $a`,
		Test:    `param($s) [int]$s -eq 1`,
		Set:     `Add-MpPreference -AttackSurfaceReductionRules_Ids ` + rule + ` -AttackSurfaceReductionRules_Actions Enabled`,
		Restore: `param($s) Add-MpPreference -AttackSurfaceReductionRules_Ids ` + rule + ` -AttackSurfaceReductionRules_Actions ([int]$s)`,
	}, Twin: []protocol.Setting{{Op: protocol.OpDefenderASR, Name: rule, Value: "1"}}, Risk: risk}
}

// Templates returns every automated fix, keyed by control ID. A failed
// control with no entry here is exported as a manual step.
func Templates() map[string]Template {
	on, off := true, false
	list := []Template{
		{ControlID: "CD-UAC-001", Summary: "Turn User Account Control on (EnableLUA = 1).",
			Registry: []RegSetting{{Path: pathUAC, Name: "EnableLUA", Value: 1, AbsentCompliant: true}}, RebootRequired: true},
		{ControlID: "CD-UAC-002", Summary: "Prompt administrators before elevation (ConsentPromptBehaviorAdmin = 5, the Windows default, if it is 0).",
			Registry: []RegSetting{{Path: pathUAC, Name: "ConsentPromptBehaviorAdmin", Value: 5, AbsentCompliant: true, Reject: []int{0}}}},
		{ControlID: "CD-UAC-003", Summary: "Filter remote local-administrator tokens (LocalAccountTokenFilterPolicy = 0).",
			Registry: []RegSetting{{Path: pathUAC, Name: "LocalAccountTokenFilterPolicy", Value: 0, AbsentCompliant: true, Reject: []int{1}}},
			Risk:     "Tools that rely on remote admin access with a local account (some management agents) stop working; use domain accounts or LAPS-managed accounts for them."},
		{ControlID: "CD-LSA-001", Summary: "Run LSA as a protected process (RunAsPPL = 1; an existing 2, UEFI-locked, is kept).",
			Registry: []RegSetting{{Path: pathLSA, Name: "RunAsPPL", Value: 1, Accept: []int{1, 2}}}, RebootRequired: true,
			Risk: "Unsigned LSA plug-ins and some smart-card or password-filter drivers fail to load; check the CodeIntegrity event log for blocked modules after the reboot."},
		{ControlID: "CD-LSA-002", Summary: "Stop storing LAN Manager password hashes (NoLMHash = 1).",
			Registry: []RegSetting{{Path: pathLSA, Name: "NoLMHash", Value: 1, AbsentCompliant: true}},
			Risk:     "Existing LM hashes are only cleared when each password is next changed."},
		{ControlID: "CD-LSA-003", Summary: "Send NTLMv2 only and refuse LM and NTLMv1 (LmCompatibilityLevel = 5).",
			Registry: []RegSetting{{Path: pathLSA, Name: "LmCompatibilityLevel", Value: 5}},
			Risk:     "Very old clients or appliances that only speak LM/NTLMv1 can no longer authenticate to this machine."},
		{ControlID: "CD-LSA-004", Summary: "Block anonymous enumeration of local accounts (RestrictAnonymousSAM = 1).",
			Registry: []RegSetting{{Path: pathLSA, Name: "RestrictAnonymousSAM", Value: 1, AbsentCompliant: true}}},
		{ControlID: "CD-RDP-001", Summary: "Require Network Level Authentication for Remote Desktop (UserAuthentication = 1).",
			Registry: []RegSetting{{Path: pathRDPTcp, Name: "UserAuthentication", Value: 1, AbsentCompliant: true}},
			Risk:     "If Group Policy sets this, the policy wins; change it there instead. Clients that don't support NLA can no longer connect."},
		{ControlID: "CD-SMB-002", Summary: "Require SMB signing on the SMB server (RequireSecuritySignature = 1).",
			Registry: []RegSetting{{Path: pathLanmanSrv, Name: "RequireSecuritySignature", Value: 1}},
			Risk:     "SMB clients that can't sign (very old devices, some NAS or printers) can no longer connect to shares on this machine."},
		{ControlID: "CD-LOG-001", Summary: "Turn on PowerShell script block logging (EnableScriptBlockLogging = 1).",
			Registry: []RegSetting{{Path: pathPSScript, Name: "EnableScriptBlockLogging", Value: 1}},
			Risk:     "Increases event log volume (Microsoft-Windows-PowerShell/Operational); size the log accordingly."},
		{ControlID: "CD-WINRM-001", Summary: "Disallow WinRM Basic authentication and unencrypted traffic.",
			Registry: []RegSetting{
				{Path: pathWinRM, Name: "AllowBasic", Value: 0, AbsentCompliant: true, Reject: []int{1}},
				{Path: pathWinRM, Name: "AllowUnencryptedTraffic", Value: 0, AbsentCompliant: true, Reject: []int{1}},
			}},
		{ControlID: "CD-AUTO-001", Summary: "Turn off AutoRun for every drive type (NoDriveTypeAutoRun = 0xFF).",
			Registry: []RegSetting{{Path: pathExplorerPo, Name: "NoDriveTypeAutoRun", Value: 0xFF}}},
		{ControlID: "CD-FW-001", Summary: "Turn Windows Firewall on for every profile.", Script: &ScriptAction{
			Get:     `@(Get-NetFirewallProfile | ForEach-Object { [pscustomobject]@{ Name = $_.Name; Enabled = $_.Enabled.ToString() } })`,
			Test:    `param($s) -not ($s | Where-Object { $_.Enabled -eq 'False' })`,
			Set:     `Set-NetFirewallProfile -All -Enabled True`,
			Restore: `param($s) foreach ($p in $s) { Set-NetFirewallProfile -Name $p.Name -Enabled $p.Enabled }`,
		}, Twin: []protocol.Setting{
			{Op: protocol.OpFirewallProfile, Profile: "Domain", Enabled: &on},
			{Op: protocol.OpFirewallProfile, Profile: "Private", Enabled: &on},
			{Op: protocol.OpFirewallProfile, Profile: "Public", Enabled: &on},
		}},
		{ControlID: "CD-FW-002", Summary: "Block inbound connections by default on every profile.", Script: &ScriptAction{
			Get:     `@(Get-NetFirewallProfile | ForEach-Object { [pscustomobject]@{ Name = $_.Name; DefaultInboundAction = $_.DefaultInboundAction.ToString() } })`,
			Test:    `param($s) -not ($s | Where-Object { $_.DefaultInboundAction -eq 'Allow' })`,
			Set:     `Set-NetFirewallProfile -All -DefaultInboundAction Block`,
			Restore: `param($s) foreach ($p in $s) { Set-NetFirewallProfile -Name $p.Name -DefaultInboundAction $p.DefaultInboundAction }`,
		}, Twin: []protocol.Setting{
			{Op: protocol.OpFirewallProfile, Profile: "Domain", DefaultInbound: "Block"},
			{Op: protocol.OpFirewallProfile, Profile: "Private", DefaultInbound: "Block"},
			{Op: protocol.OpFirewallProfile, Profile: "Public", DefaultInbound: "Block"},
		}, Risk: "Inbound services that relied on default-allow need explicit allow rules."},
		{ControlID: "CD-AV-001", Summary: "Turn Defender real-time protection on.", Script: &ScriptAction{
			Get:     `[bool](Get-MpPreference).DisableRealtimeMonitoring`,
			Test:    `param($s) -not $s`,
			Set:     `Set-MpPreference -DisableRealtimeMonitoring $false`,
			Restore: `param($s) Set-MpPreference -DisableRealtimeMonitoring ([bool]$s)`,
		}, Twin: []protocol.Setting{{Op: protocol.OpDefenderSet, Name: "DisableRealtimeMonitoring", Value: "false"}}, Risk: "Fails if another antivirus product is registered as primary, or Tamper Protection blocks the change; turn it on in Windows Security instead."},
		{ControlID: "CD-ACC-001", Summary: "Disable the built-in Guest account.", Script: &ScriptAction{
			Get:     `[bool](Get-LocalUser | Where-Object { $_.SID.Value -like '*-501' }).Enabled`,
			Test:    `param($s) -not $s`,
			Set:     `Get-LocalUser | Where-Object { $_.SID.Value -like '*-501' } | Disable-LocalUser`,
			Restore: `param($s) if ($s) { Get-LocalUser | Where-Object { $_.SID.Value -like '*-501' } | Enable-LocalUser }`,
		}, Twin: []protocol.Setting{{Op: protocol.OpLocalUser, Builtin: "501", Enabled: &off}}},
		{ControlID: "CD-ACC-002", Summary: "Disable the built-in Administrator account, only if another enabled administrator exists.", Script: &ScriptAction{
			Get:  `[bool](Get-LocalUser | Where-Object { $_.SID.Value -like '*-500' }).Enabled`,
			Test: `param($s) -not $s`,
			Set: `$others = @(Get-LocalGroupMember -SID 'S-1-5-32-544' | Where-Object { $_.SID.Value -notlike '*-500' -and $_.ObjectClass -eq 'User' } | Where-Object {
    $u = Get-LocalUser -SID $_.SID -ErrorAction SilentlyContinue
    ($null -eq $u) -or $u.Enabled
})
if ($others.Count -eq 0) { throw 'refusing: disabling the built-in Administrator would leave no enabled administrator account' }
Get-LocalUser | Where-Object { $_.SID.Value -like '*-500' } | Disable-LocalUser`,
			Restore: `param($s) if ($s) { Get-LocalUser | Where-Object { $_.SID.Value -like '*-500' } | Enable-LocalUser }`,
		}, Twin: []protocol.Setting{{Op: protocol.OpLocalUser, Builtin: "500", Enabled: &off}}, Risk: "Make sure you can sign in with another administrator account before applying."},
		{ControlID: "CD-WDIG-001", Summary: "Stop WDigest keeping clear-text passwords in memory (UseLogonCredential = 0).",
			Registry: []RegSetting{{Path: pathWDigest, Name: "UseLogonCredential", Value: 0, AbsentCompliant: true}},
			Risk:     "Only very old applications that rely on Digest authentication notice; passwords already cached stay in memory until each user signs out."},
		{ControlID: "CD-LLMNR-001", Summary: "Turn off multicast name resolution (LLMNR) by policy (EnableMulticast = 0).",
			Registry: []RegSetting{{Path: pathDNSClient, Name: "EnableMulticast", Value: 0}},
			Risk:     "Names that only resolve through LLMNR on a network without DNS for them (small home or lab networks) stop resolving; add them to DNS or the hosts file."},
		{ControlID: "CD-SMB-003", Summary: "Require signing on the SMB client (RequireSecuritySignature = 1).",
			Registry: []RegSetting{{Path: pathLanmanWks, Name: "RequireSecuritySignature", Value: 1}},
			Risk:     "File shares on devices that can't sign (some NAS boxes and printers) can no longer be opened from this machine."},
		{ControlID: "CD-PSV-001", Summary: "Remove Windows PowerShell 2.0.", Script: &ScriptAction{
			Get:     `[string](Get-WindowsOptionalFeature -Online -FeatureName MicrosoftWindowsPowerShellV2Root).State`,
			Test:    `param($s) $s -ne 'Enabled'`,
			Set:     `Disable-WindowsOptionalFeature -Online -FeatureName MicrosoftWindowsPowerShellV2Root -NoRestart | Out-Null`,
			Restore: `param($s) if ($s -eq 'Enabled') { Enable-WindowsOptionalFeature -Online -FeatureName MicrosoftWindowsPowerShellV2Root -All -NoRestart | Out-Null }`,
		}, Twin: []protocol.Setting{{Op: protocol.OpOptionalFeature, Name: "MicrosoftWindowsPowerShellV2Root", Enabled: &off}},
			Risk: "Scripts that explicitly start PowerShell 2.0 (powershell -Version 2) stop working; they run under PowerShell 5.1 instead."},
		{ControlID: "CD-PWD-001", Summary: "Require local passwords of at least 14 characters.", Script: &ScriptAction{
			Get:     secpolGet("MinimumPasswordLength"),
			Test:    `param($s) [int]$s -ge 14`,
			Set:     `net.exe accounts /minpwlen:14 | Out-Null`,
			Restore: `param($s) net.exe accounts /minpwlen:$([int]$s) | Out-Null`,
		}, Twin: []protocol.Setting{{Op: protocol.OpSecurityPolicy, Section: "System Access", Name: "MinimumPasswordLength", Value: "14"}},
			Risk: "Applies the next time each local password is changed; existing shorter passwords keep working until then."},
		{ControlID: "CD-LOCK-001", Summary: "Lock local accounts after 10 wrong passwords.", Script: &ScriptAction{
			Get:     secpolGet("LockoutBadCount"),
			Test:    `param($s) [int]$s -ge 1 -and [int]$s -le 10`,
			Set:     `net.exe accounts /lockoutthreshold:10 | Out-Null`,
			Restore: `param($s) net.exe accounts /lockoutthreshold:$([int]$s) | Out-Null`,
		}, Twin: []protocol.Setting{{Op: protocol.OpSecurityPolicy, Section: "System Access", Name: "LockoutBadCount", Value: "10"}},
			Risk: "Someone guessing can lock a local account out for the lockout duration (30 minutes by default)."},
		{ControlID: "CD-AUD-001", Summary: "Record every new process in the Security log (audit Process Creation on success).", Script: &ScriptAction{
			Get:     `$f = Join-Path $env:TEMP ('cd-audit-' + [guid]::NewGuid().ToString() + '.csv'); try { auditpol.exe /backup /file:$f | Out-Null; [int](Import-Csv -LiteralPath $f | Where-Object { $_.'Subcategory GUID' -eq '` + guidProcessCreation + `' } | Select-Object -First 1).'Setting Value' } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue }`,
			Test:    `param($s) ([int]$s -band 1) -eq 1`,
			Set:     `auditpol.exe /set /subcategory:'` + guidProcessCreation + `' /success:enable | Out-Null`,
			Restore: `param($s) $v = [int]$s; auditpol.exe /set /subcategory:'` + guidProcessCreation + `' /success:$(if ($v -band 1) { 'enable' } else { 'disable' }) /failure:$(if ($v -band 2) { 'enable' } else { 'disable' }) | Out-Null`,
		}, Twin: []protocol.Setting{{Op: protocol.OpAuditPolicy, Name: strings.ToLower(strings.Trim(guidProcessCreation, "{}")), Value: "1"}},
			Risk: "Adds event 4688 for every program started; size the Security log accordingly."},
		asrTemplate("CD-ASR-001", asrLSASS, "Turn on the Defender rule that blocks credential theft from LSASS.",
			"Needs Defender as the active antivirus. A few management or backup tools that read LSASS are blocked; check the Defender event log and add a per-rule exclusion for them."),
		{ControlID: "CD-AUD-002", Summary: "Record the command line in process-creation events (ProcessCreationIncludeCmdLine_Enabled = 1).",
			Registry: []RegSetting{{Path: pathAuditCmd, Name: "ProcessCreationIncludeCmdLine_Enabled", Value: 1}},
			Risk:     "Only takes effect with Process Creation auditing on (CD-AUD-001). Command lines are stored in clear text in the Security log, so passwords typed on a command line become readable by anyone who can read that log; it also makes each 4688 event larger."},
		{ControlID: "CD-AV-003", Summary: "Turn Defender behaviour monitoring, script scanning and download (IOAV) scanning on.", Script: &ScriptAction{
			Get:     `$p = Get-MpPreference; [pscustomobject]@{ Behavior = [bool]$p.DisableBehaviorMonitoring; Script = [bool]$p.DisableScriptScanning; IOAV = [bool]$p.DisableIOAVProtection }`,
			Test:    `param($s) -not ([bool]$s.Behavior -or [bool]$s.Script -or [bool]$s.IOAV)`,
			Set:     `Set-MpPreference -DisableBehaviorMonitoring $false -DisableScriptScanning $false -DisableIOAVProtection $false`,
			Restore: `param($s) Set-MpPreference -DisableBehaviorMonitoring ([bool]$s.Behavior) -DisableScriptScanning ([bool]$s.Script) -DisableIOAVProtection ([bool]$s.IOAV)`,
		}, Twin: []protocol.Setting{
			{Op: protocol.OpDefenderSet, Name: "DisableBehaviorMonitoring", Value: "false"},
			{Op: protocol.OpDefenderSet, Name: "DisableScriptScanning", Value: "false"},
			{Op: protocol.OpDefenderSet, Name: "DisableIOAVProtection", Value: "false"},
		}, Risk: "Fails if another antivirus product is primary, or Tamper Protection or Group Policy holds the setting; change it there instead."},
		asrTemplate("CD-ASR-002", compliance.ASRPsExecWMI, "Turn on the Defender rule that blocks programs started through PsExec or WMI.",
			"Not compatible with Configuration Manager clients and other management tools that start programs through WMI or PsExec; run the rule in audit mode first and check Defender event 1122 for what it would block."),
		asrTemplate("CD-ASR-003", compliance.ASRWMIPersistence, "Turn on the Defender rule that blocks persistence through WMI event subscriptions.",
			"Management software that registers its own WMI event subscriptions can be blocked; check Defender event 1121 after applying."),
		asrTemplate("CD-ASR-004", compliance.ASRObfuscatedScripts, "Turn on the Defender rule that blocks potentially obfuscated scripts.",
			"Needs cloud-delivered protection to work, so it has no effect in an isolated lab twin. Some legitimately minified or packed scripts can be blocked."),
		asrTemplate("CD-ASR-005", compliance.ASRVulnerableDrivers, "Turn on the Defender rule that blocks known-vulnerable signed drivers being written.",
			"Old hardware utilities that install a driver on Microsoft's vulnerable list can no longer install it. Drivers already on the machine still load."),
		asrTemplate("CD-ASR-006", compliance.ASRScriptDownloads, "Turn on the Defender rule that stops JavaScript and VBScript launching downloaded programs.",
			"Line-of-business installers that use a script to download and start a setup program are blocked."),
		asrTemplate("CD-ASR-007", compliance.ASRCopiedSystemTools, "Turn on the Defender rule that blocks copied or renamed Windows system tools.",
			"Software that ships or runs its own copy of a system program from outside System32 can be blocked; add a per-rule exclusion once it is confirmed legitimate. Needs a current Defender platform."),
	}
	out := make(map[string]Template, len(list))
	for _, t := range list {
		out[t.ControlID] = t
	}
	return out
}
