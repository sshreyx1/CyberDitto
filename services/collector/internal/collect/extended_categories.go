package collect

import "encoding/json"

// stringList accepts a JSON array, a bare string, or null: PowerShell
// sometimes unwraps one-element arrays.
type stringList []string

func (l *stringList) UnmarshalJSON(b []byte) error {
	var many []string
	if err := json.Unmarshal(b, &many); err == nil {
		*l = many
		return nil
	}
	var one string
	if err := json.Unmarshal(b, &one); err != nil {
		if string(b) == "null" {
			*l = nil
			return nil
		}
		return err
	}
	*l = stringList{one}
	return nil
}

// FirewallRules is every Windows Firewall rule. Port filters need an
// elevated collector; without one PortsReadable is false and ports are
// empty (unknown, not "any").
type FirewallRules struct {
	PortsReadable bool           `json:"ports_readable"`
	Rules         []FirewallRule `json:"rules"`
}

type FirewallRule struct {
	Name        string     `json:"name"`
	DisplayName string     `json:"display_name"`
	Group       string     `json:"group"`
	Enabled     bool       `json:"enabled"`
	Direction   string     `json:"direction"`
	Action      string     `json:"action"`
	Profile     string     `json:"profile"`
	Protocol    string     `json:"protocol"`
	LocalPorts  stringList `json:"local_ports"`
}

// DefenderPreferences is Get-MpPreference: the policy side of Defender
// (defender.status is the live state). Exclusions are only visible to an
// elevated collector; ExclusionsReadable says which case this is.
type DefenderPreferences struct {
	DisableRealtimeMonitoring        bool       `json:"disable_realtime_monitoring"`
	DisableBehaviorMonitoring        bool       `json:"disable_behavior_monitoring"`
	DisableIOAVProtection            bool       `json:"disable_ioav_protection"`
	DisableScriptScanning            bool       `json:"disable_script_scanning"`
	DisableBlockAtFirstSeen          bool       `json:"disable_block_at_first_seen"`
	DisableIntrusionPreventionSystem bool       `json:"disable_intrusion_prevention_system"`
	MAPSReporting                    int        `json:"maps_reporting"`
	SubmitSamplesConsent             int        `json:"submit_samples_consent"`
	PUAProtection                    int        `json:"pua_protection"`
	EnableNetworkProtection          int        `json:"enable_network_protection"`
	EnableControlledFolderAccess     int        `json:"enable_controlled_folder_access"`
	CloudBlockLevel                  int        `json:"cloud_block_level"`
	ASRRules                         []ASRRule  `json:"asr_rules"`
	ExclusionsReadable               bool       `json:"exclusions_readable"`
	ExclusionPaths                   stringList `json:"exclusion_paths"`
	ExclusionExtensions              stringList `json:"exclusion_extensions"`
	ExclusionProcesses               stringList `json:"exclusion_processes"`
}

// ASRRule action: 0 off, 1 block, 2 audit, 6 warn.
type ASRRule struct {
	ID     string `json:"id"`
	Action int    `json:"action"`
}

type SMBShare struct {
	Name   string        `json:"name"`
	Path   string        `json:"path"`
	Access []ShareAccess `json:"access"`
}

type ShareAccess struct {
	Account string `json:"account"`
	Right   string `json:"right"` // Full | Change | Read | Custom
	Type    string `json:"type"`  // Allow | Deny
}

// OptionalFeature state: 1 enabled, 2 disabled, 3 absent.
type OptionalFeature struct {
	Name  string `json:"name"`
	State int    `json:"state"`
}

// LocalGroup is a privileged built-in group and who is in it. Local
// accounts are named (pseudonymised with --pseudonymise); domain, Entra ID
// and Microsoft accounts are reported by kind only.
type LocalGroup struct {
	SID     string        `json:"sid"`
	Members []GroupMember `json:"members"`
	Error   string        `json:"error,omitempty"`
}

type GroupMember struct {
	Name   string `json:"name"` // local accounts only
	Local  bool   `json:"local"`
	Source string `json:"source"`
	Class  string `json:"class"`
	SID    string `json:"sid"` // well-known SIDs only
}

// AppLockerPolicy is the effective AppLocker policy. Configured false is a
// real reading ("no policy configured"), not an unknown: either
// Get-AppLockerPolicy -Effective returned a policy with no rules, or,
// where that cmdlet is missing (Windows Home) or fails, the policy
// registry key Group Policy and local policy write to (SrpV2) holds no
// rules. Source says which of the two was read. XML is only available
// from the cmdlet; XMLError says why it is empty when rules exist.
// Service is the Application Identity service's state: rules are not
// enforced while it is stopped.
type AppLockerPolicy struct {
	Configured      bool   `json:"configured"`
	XML             string `json:"xml"`
	XMLError        string `json:"xml_error,omitempty"`
	RuleCollections int    `json:"rule_collections"`
	Rules           int    `json:"rules"`
	Source          string `json:"source"`
	Service         string `json:"service"` // Running | Stopped | ... | absent
}

// SystemMitigations are the system-wide exploit protection defaults
// (ON, OFF or NOTSET).
type SystemMitigations struct {
	DEP                     string `json:"dep"`
	SEHOP                   string `json:"sehop"`
	ASLRForceRelocateImages string `json:"aslr_force_relocate_images"`
	ASLRBottomUp            string `json:"aslr_bottom_up"`
	ASLRHighEntropy         string `json:"aslr_high_entropy"`
	CFG                     string `json:"cfg"`
	HeapTerminateOnError    string `json:"heap_terminate_on_error"`
}

type ScheduledTask struct {
	Name     string     `json:"name"`
	Path     string     `json:"path"`
	State    string     `json:"state"`
	RunLevel string     `json:"run_level"`
	User     string     `json:"user"`
	Actions  stringList `json:"actions"`
}

// AuditSubcategory value: 0 none, 1 success, 2 failure, 3 both.
type AuditSubcategory struct {
	Subcategory string `json:"subcategory"`
	GUID        string `json:"guid"`
	Value       int    `json:"value"`
}

// SecurityPolicy is the local security policy (secedit): account,
// password and lockout settings, and user rights. Rights holders are
// well-known SIDs ("*S-1-5-32-544"), local accounts ("local:name"),
// built-in service names ("name:NT AUTHORITY\..."), or "external" for
// domain/cloud principals, which are not identified further.
type SecurityPolicy struct {
	SystemAccess    map[string]string     `json:"system_access"`
	PrivilegeRights map[string]stringList `json:"privilege_rights"`
}

// The scripts below are compile-time constants (see SystemPowerShell).
const (
	firewallRulesScript = `$pf = @{}; $portsReadable = $true; try { Get-NetFirewallPortFilter -All | ForEach-Object { $pf[$_.InstanceID] = $_ } } catch { $portsReadable = $false }; ConvertTo-Json -Compress -Depth 5 -InputObject ([pscustomobject]@{ ports_readable=$portsReadable; rules=@(Get-NetFirewallRule | ForEach-Object { $p = $pf[$_.InstanceID]; [pscustomobject]@{ name=[string]$_.Name; display_name=[string]$_.DisplayName; group=[string]$_.Group; enabled=([string]$_.Enabled -eq 'True'); direction=[string]$_.Direction; action=[string]$_.Action; profile=[string]$_.Profile; protocol=[string]$p.Protocol; local_ports=@($p.LocalPort | Where-Object { $_ } | ForEach-Object { [string]$_ }) } }) })`

	defenderPrefsScript = `$p = Get-MpPreference; $ids = @($p.AttackSurfaceReductionRules_Ids); $acts = @($p.AttackSurfaceReductionRules_Actions); $ex = @($p.ExclusionPath) + @($p.ExclusionExtension) + @($p.ExclusionProcess); $readable = -not ($ex | Where-Object { [string]$_ -like 'N/A*' }); ConvertTo-Json -Compress -Depth 4 -InputObject ([pscustomobject]@{ disable_realtime_monitoring=[bool]$p.DisableRealtimeMonitoring; disable_behavior_monitoring=[bool]$p.DisableBehaviorMonitoring; disable_ioav_protection=[bool]$p.DisableIOAVProtection; disable_script_scanning=[bool]$p.DisableScriptScanning; disable_block_at_first_seen=[bool]$p.DisableBlockAtFirstSeen; disable_intrusion_prevention_system=[bool]$p.DisableIntrusionPreventionSystem; maps_reporting=[int]$p.MAPSReporting; submit_samples_consent=[int]$p.SubmitSamplesConsent; pua_protection=[int]$p.PUAProtection; enable_network_protection=[int]$p.EnableNetworkProtection; enable_controlled_folder_access=[int]$p.EnableControlledFolderAccess; cloud_block_level=[int]$p.CloudBlockLevel; asr_rules=@(for ($i = 0; $i -lt $ids.Count; $i++) { if ($ids[$i]) { [pscustomobject]@{ id=([string]$ids[$i]).ToLower(); action=[int]$acts[$i] } } }); exclusions_readable=[bool]$readable; exclusion_paths=@(if ($readable) { $p.ExclusionPath | Where-Object { $_ } | ForEach-Object { [string]$_ } }); exclusion_extensions=@(if ($readable) { $p.ExclusionExtension | Where-Object { $_ } | ForEach-Object { [string]$_ } }); exclusion_processes=@(if ($readable) { $p.ExclusionProcess | Where-Object { $_ } | ForEach-Object { [string]$_ } }) })`

	sharesScript = `ConvertTo-Json -Compress -Depth 4 -InputObject @(Get-SmbShare | Where-Object { -not $_.Special } | ForEach-Object { $s = $_; [pscustomobject]@{ name=[string]$s.Name; path=[string]$s.Path; access=@(Get-SmbShareAccess -Name $s.Name | ForEach-Object { [pscustomobject]@{ account=[string]$_.AccountName; right=[string]$_.AccessRight; type=[string]$_.AccessControlType } }) } })`

	featuresScript = `ConvertTo-Json -Compress -InputObject @(Get-CimInstance -ClassName Win32_OptionalFeature | Sort-Object Name | ForEach-Object { [pscustomobject]@{ name=[string]$_.Name; state=[int]$_.InstallState } })`

	localGroupsScript = `$me = $env:COMPUTERNAME; ConvertTo-Json -Compress -Depth 4 -InputObject @(foreach ($sid in 'S-1-5-32-544','S-1-5-32-555','S-1-5-32-580','S-1-5-32-551','S-1-5-32-578','S-1-5-32-573','S-1-5-32-562','S-1-5-32-547','S-1-5-32-556') { $g = Get-LocalGroup -SID $sid -ErrorAction SilentlyContinue; if (-not $g) { continue }; $members = @(); $err = ''; try { $members = @(Get-LocalGroupMember -SID $sid -ErrorAction Stop | ForEach-Object { $n = [string]$_.Name; $local = $n -like ($me + '\*'); [pscustomobject]@{ name=$(if ($local) { $n.Split('\')[-1] } else { '' }); local=[bool]$local; source=[string]$_.PrincipalSource; class=[string]$_.ObjectClass; sid=$(if ([string]$_.SID -match '^S-1-5-(32-\d+|4|11|18|19|20)$|^S-1-1-0$') { [string]$_.SID } else { '' }) } }) } catch { $err = $_.Exception.Message }; [pscustomobject]@{ sid=$sid; members=$members; error=$err } })`

	// appLockerScript: Get-AppLockerPolicy is absent on Windows Home and
	// can fail elsewhere, which used to make the category unknown on hosts
	// with no AppLocker policy at all. The fallback reads the registry key
	// the policy is applied to; an absent key is "no policy configured".
	appLockerScript = `$svc = Get-Service -Name AppIDSvc -ErrorAction SilentlyContinue; $svcState = $(if ($svc) { [string]$svc.Status } else { 'absent' }); $x = ''; $xmlErr = ''; if (Get-Command -Name Get-AppLockerPolicy -ErrorAction SilentlyContinue) { try { $x = [string](Get-AppLockerPolicy -Effective -Xml -ErrorAction Stop) } catch { $xmlErr = [string]$_.Exception.Message } } else { $xmlErr = 'Get-AppLockerPolicy is not available on this edition of Windows' }; $cols = 0; $rules = 0; if ($x) { foreach ($c in @(([xml]$x).AppLockerPolicy.RuleCollection | Where-Object { $_ })) { $cols++; $rules += @($c.ChildNodes | Where-Object { $_.LocalName -like '*Rule' }).Count }; $src = 'Get-AppLockerPolicy -Effective' } else { $k = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SrpV2'; if (Test-Path -LiteralPath $k) { foreach ($c in @(Get-ChildItem -LiteralPath $k)) { $n = @(Get-ChildItem -LiteralPath $c.PSPath).Count; if ($n -gt 0) { $cols++; $rules += $n } } }; $src = 'registry: HKLM\SOFTWARE\Policies\Microsoft\Windows\SrpV2' }; ConvertTo-Json -Compress -InputObject ([pscustomobject]@{ configured=[bool]($rules -gt 0); xml=$x; xml_error=$(if ($rules -gt 0 -and -not $x) { $xmlErr } else { '' }); rule_collections=$cols; rules=$rules; source=$src; service=$svcState })`

	mitigationsScript = `$m = Get-ProcessMitigation -System; ConvertTo-Json -Compress -InputObject ([pscustomobject]@{ dep=[string]$m.DEP.Enable; sehop=[string]$m.SEHOP.Enable; aslr_force_relocate_images=[string]$m.ASLR.ForceRelocateImages; aslr_bottom_up=[string]$m.ASLR.BottomUp; aslr_high_entropy=[string]$m.ASLR.HighEntropy; cfg=[string]$m.CFG.Enable; heap_terminate_on_error=[string]$m.Heap.TerminateOnError })`

	tasksScript = `ConvertTo-Json -Compress -Depth 4 -InputObject @(Get-ScheduledTask | Where-Object { $_.TaskPath -notlike '\Microsoft\*' } | ForEach-Object { [pscustomobject]@{ name=[string]$_.TaskName; path=[string]$_.TaskPath; state=[string]$_.State; run_level=[string]$_.Principal.RunLevel; user=[string]$_.Principal.UserId; actions=@($_.Actions | ForEach-Object { [string]$_.Execute } | Where-Object { $_ }) } })`

	auditScript = `$f = Join-Path $env:TEMP ('cd-audit-' + [guid]::NewGuid().ToString() + '.csv'); try { $null = & auditpol.exe /backup /file:$f; if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $f)) { throw 'auditpol could not read the audit policy (run the collector elevated)' }; ConvertTo-Json -Compress -InputObject @(Import-Csv -LiteralPath $f | Where-Object { $_.'Subcategory GUID' } | ForEach-Object { [pscustomobject]@{ subcategory=[string]$_.Subcategory; guid=([string]$_.'Subcategory GUID').Trim('{}').ToLower(); value=[int]$_.'Setting Value' } }) } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue }`

	secPolScript = `$f = Join-Path $env:TEMP ('cd-secpol-' + [guid]::NewGuid().ToString() + '.inf'); try { $null = & secedit.exe /export /cfg $f /areas SECURITYPOLICY USER_RIGHTS /quiet; if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $f)) { throw 'secedit could not export the security policy (run the collector elevated)' }; $me = $env:COMPUTERNAME; $sec = ''; $sa = [ordered]@{}; $pr = [ordered]@{}; foreach ($l in Get-Content -LiteralPath $f -Encoding Unicode) { if ($l -match '^\[(.+)\]$') { $sec = $Matches[1]; continue }; if ($l -notmatch '^\s*([^=]+?)\s*=\s*(.*)$') { continue }; $k = $Matches[1]; $v = $Matches[2].Trim(); if ($sec -eq 'System Access' -and $k -notin 'NewAdministratorName','NewGuestName') { $sa[$k] = $v } elseif ($sec -eq 'Privilege Rights') { $pr[$k] = @($v -split ',' | ForEach-Object { $e = $_.Trim(); if (-not $e) { return }; if ($e -match '^\*(S-1-5-32-\d+|S-1-5-\d{1,3}|S-1-1-0|S-1-2-[01]|S-1-5-80-0|S-1-5-83-0|S-1-5-113|S-1-5-114)$') { '*' + $Matches[1] } else { $name = $e; if ($e.StartsWith('*')) { try { $name = ([System.Security.Principal.SecurityIdentifier]$e.Substring(1)).Translate([System.Security.Principal.NTAccount]).Value } catch { $name = '' } }; if ($name -like ($me + '\*')) { 'local:' + $name.Split('\')[-1] } elseif ($name -match '^(NT AUTHORITY|BUILTIN|NT SERVICE)\\') { 'name:' + $name } else { 'external' } } }) } }; ConvertTo-Json -Compress -Depth 4 -InputObject ([pscustomobject]@{ system_access=$sa; privilege_rights=$pr }) } finally { Remove-Item -LiteralPath $f -ErrorAction SilentlyContinue }`
)

func extendedCollectors(ps PowerShellRunner) []Collector {
	return []Collector{
		psJSONCollector[SecurityPolicy]{
			Runner: ps, CategoryID: "security.policy",
			Summary:  "Local security policy: password, lockout and account settings, and who holds each user right (secedit export; needs an elevated collector). Domain and cloud accounts are not identified.",
			Script:   secPolScript,
			Elevated: true,
		},
		psJSONCollector[[]AuditSubcategory]{
			Runner: ps, CategoryID: "audit.policy",
			Summary:  "Advanced audit policy: whether success and failure are audited for each subcategory (auditpol; needs an elevated collector).",
			Script:   auditScript,
			Elevated: true,
		},
		psJSONCollector[FirewallRules]{
			Runner: ps, CategoryID: "firewall.rules",
			Summary: "Every Windows Firewall rule: name, enabled, direction, action, profile, protocol and local ports (program paths are not read; ports need an elevated collector).",
			Script:  firewallRulesScript,
		},
		psJSONCollector[DefenderPreferences]{
			Runner: ps, CategoryID: "defender.preferences",
			Summary: "Defender configuration: attack surface reduction rules, cloud and network protection, controlled folder access, PUA blocking, and exclusions (exclusions need an elevated collector).",
			Script:  defenderPrefsScript,
		},
		psJSONCollector[[]SMBShare]{
			Runner: ps, CategoryID: "network.shares",
			Summary: "Shared folders (not the built-in admin shares): name, local path, and who may access them.",
			Script:  sharesScript,
		},
		psJSONCollector[[]OptionalFeature]{
			Runner: ps, CategoryID: "windows.features",
			Summary: "Which optional Windows features are turned on (for example SMBv1, PowerShell 2.0, Telnet, IIS, WSL).",
			Script:  featuresScript,
		},
		psJSONCollector[[]LocalGroup]{
			Runner: ps, CategoryID: "accounts.local_groups",
			Summary: "Members of the privileged built-in groups (Administrators, Remote Desktop Users, Remote Management Users, Backup Operators, ...). Only local account names are read; other accounts are reported by kind.",
			Script:  localGroupsScript,
		},
		psJSONCollector[AppLockerPolicy]{
			Runner: ps, CategoryID: "applocker.policy",
			Summary: "The effective AppLocker application control policy: its rules, or that none is configured, and whether the Application Identity service that enforces it is running.",
			Script:  appLockerScript,
		},
		psJSONCollector[SystemMitigations]{
			Runner: ps, CategoryID: "system.mitigations",
			Summary: "System-wide exploit protection defaults (DEP, SEHOP, ASLR, CFG, heap termination).",
			Script:  mitigationsScript,
		},
		psJSONCollector[[]ScheduledTask]{
			Runner: ps, CategoryID: "tasks.scheduled",
			Summary: "Scheduled tasks outside Microsoft's own folders: name, state, privilege level, account, and the program each one starts.",
			Script:  tasksScript,
		},
	}
}
