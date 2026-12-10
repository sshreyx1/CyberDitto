package compliance

import "strings"

// Controls that counter, or make visible, the techniques the attack
// scenarios actually run (services/api/internal/adapters/atomic/
// catalog.json). Each one reads data the collector already gathers
// (registry.tree, defender.preferences) and has a reversible template in
// services/api/internal/domain/remediation, so a fix-verifying run can show
// whether it changes an attack's outcome in the twin.
//
// ASR rule GUIDs are from Microsoft Learn's "Attack surface reduction
// rules reference"; ASR block events (Defender/Operational 1121) classify
// as blocked and audit events (1122) as detected
// (docs/outcome-classification.md).

const (
	// "Include command line in process creation events" (ADMX
	// AuditSettings, Policy CSP ADMX_AuditSettings).
	keyAuditCmdLine = `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System\Audit`

	// ASR: Block process creations originating from PSExec and WMI commands.
	ASRPsExecWMI = "d1e49aac-8f56-4280-b9ba-993a6d77406c"
	// ASR: Block persistence through WMI event subscription.
	ASRWMIPersistence = "e6db77e5-3df2-4cf1-b95a-636979351e5b"
	// ASR: Block execution of potentially obfuscated scripts.
	ASRObfuscatedScripts = "5beb7efe-fd9a-4556-801d-275e5ffc04cc"
	// ASR: Block abuse of exploited vulnerable signed drivers.
	ASRVulnerableDrivers = "56a863a9-875e-4185-98a7-b882c64b5ce5"
	// ASR: Block JavaScript or VBScript from launching downloaded
	// executable content.
	ASRScriptDownloads = "d3e037e1-3eb8-44c8-a917-57927947596d"
	// ASR: Block use of copied or impersonated system tools.
	ASRCopiedSystemTools = "c0033c00-d16d-4114-a5a0-dc9b3a7d2ceb"

	asrActionBlock = 1
)

func asrRemediation(name, guid string) string {
	return "Turn on the Defender attack surface reduction rule \"" + name + "\" in block mode (Add-MpPreference -AttackSurfaceReductionRules_Ids " + guid +
		" -AttackSurfaceReductionRules_Actions Enabled), after a period in audit mode (AuditMode) if line-of-business software might trip it."
}

func counterControls() []Control {
	return []Control{
		{
			ID: "CD-AUD-002", Title: "Process-creation events record the full command line", Category: "Logging",
			Severity: SeverityMedium,
			Rationale: "Process-creation auditing (CD-AUD-001) says that reg.exe, wmic.exe or powershell.exe ran, but not with what arguments; " +
				"with this policy event 4688 also carries the command line, so 'reg save HKLM\\SAM' or a registry change is visible as what it was. " +
				"It only has an effect when Process Creation auditing is on, and it adds no alert by itself. Anyone who can read the Security log can read the command lines, which may include secrets typed on them.",
			Remediation: "Enable 'Include command line in process creation events' (Administrative Templates > System > Audit Process Creation), which sets ProcessCreationIncludeCmdLine_Enabled = 1 under " + keyAuditCmdLine + ", and keep Process Creation auditing on.",
			Techniques:  []string{"T1059", "T1003.002", "T1112", "T1047", "T1569.002", "T1053.005", "T1547.001", "T1136.001", "T1218.011"},
			Reads:       []string{"registry.tree"},
			Check: func(f Facts) Result {
				return treeDwordCheck(f, keyAuditCmdLine, "ProcessCreationIncludeCmdLine_Enabled", 0, func(v int64) bool { return v == 1 },
					"ProcessCreationIncludeCmdLine_Enabled = 1", "process-creation events don't record the command line, so what a program was asked to do is not logged")
			},
		},
		{
			ID: "CD-AV-003", Title: "Defender behaviour monitoring, script scanning and download scanning are on", Category: "Endpoint protection",
			Severity: SeverityHigh,
			Rationale: "Behaviour monitoring watches what running programs do (for example a process reading LSASS memory), script scanning hands PowerShell and other scripts to AMSI before they run, " +
				"and IOAV scans downloaded files and attachments. Turning any of them off leaves real-time protection looking only at files on disk. All three work on the local engine without cloud lookups.",
			Remediation: "Set-MpPreference -DisableBehaviorMonitoring $false -DisableScriptScanning $false -DisableIOAVProtection $false (or remove the Group Policy that turns them off).",
			Techniques:  []string{"T1059.001", "T1027", "T1003.001", "T1204.002"},
			Reads:       []string{"defender.preferences"},
			Check:       checkDefenderEngines,
		},
		{
			ID: "CD-ASR-002", Title: "Defender blocks programs started through PsExec or WMI", Category: "Endpoint protection",
			Severity: SeverityMedium,
			Rationale: "Attackers use WMI (wmic process call create, Win32_Process.Create) and PsExec-style services to start programs that don't look like children of their shell. " +
				"This attack surface reduction rule blocks processes created through WMI and PsExec. It needs Defender as the active antivirus, no cloud connection, and is not compatible with Configuration Manager clients, which rely on WMI. " +
				"It does not stop a service created directly with sc.exe.",
			Remediation: asrRemediation("Block process creations originating from PSExec and WMI commands", ASRPsExecWMI),
			Techniques:  []string{"T1047", "T1569.002"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRPsExecWMI, "a program started through WMI or PsExec runs without being stopped")
			},
		},
		{
			ID: "CD-ASR-003", Title: "Defender blocks persistence through WMI event subscriptions", Category: "Endpoint protection",
			Severity: SeverityMedium,
			Rationale: "A WMI event subscription with a command-line consumer runs an attacker's command whenever its trigger fires, survives reboots, and leaves nothing in the usual autostart locations. " +
				"This attack surface reduction rule blocks WMI being used to create such persistent subscriptions. It needs Defender as the active antivirus and no cloud connection.",
			Remediation: asrRemediation("Block persistence through WMI event subscription", ASRWMIPersistence),
			Techniques:  []string{"T1546.003"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRWMIPersistence, "anything that can write to WMI can install a WMI event subscription that runs commands")
			},
		},
		{
			ID: "CD-ASR-004", Title: "Defender blocks potentially obfuscated scripts", Category: "Endpoint protection",
			Severity: SeverityLow,
			Rationale: "Encoded and obfuscated PowerShell is how most script-based attacks hide from signatures. This rule uses AMSI to spot obfuscation and block the script. " +
				"Microsoft documents that it needs cloud-delivered protection, so it cannot work in an isolated lab twin: a verifying run there cannot prove it, and a 'no change' result there says nothing about the real machine.",
			Remediation: asrRemediation("Block execution of potentially obfuscated scripts", ASRObfuscatedScripts) + " Cloud-delivered protection must also be on.",
			Techniques:  []string{"T1027", "T1059.001"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRObfuscatedScripts, "obfuscated scripts are only stopped if a signature happens to match them")
			},
		},
		{
			ID: "CD-ASR-005", Title: "Defender blocks vulnerable signed drivers being written", Category: "Endpoint protection",
			Severity: SeverityLow,
			Rationale: "Bringing a legitimately signed but exploitable driver ('bring your own vulnerable driver') is a common way from administrator to kernel, for example to kill security software. " +
				"This rule stops applications saving known-vulnerable signed drivers to disk; it does not stop a driver that is already on the machine from loading. It needs no cloud connection.",
			Remediation: asrRemediation("Block abuse of exploited vulnerable signed drivers", ASRVulnerableDrivers) + " Microsoft's vulnerable driver block list (with memory integrity) covers drivers already present.",
			Techniques:  []string{"T1068"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRVulnerableDrivers, "nothing stops a known-vulnerable signed driver being dropped onto the machine")
			},
		},
		{
			ID: "CD-ASR-006", Title: "Defender stops scripts launching downloaded programs", Category: "Endpoint protection",
			Severity: SeverityLow,
			Rationale: "JavaScript and VBScript droppers (often in an email attachment or a download) fetch and start a payload. This rule blocks a script from launching executable content that was downloaded from the internet. " +
				"It only concerns downloaded content, so it does not stop scripts run from local files, which is how the lab's own tests run.",
			Remediation: asrRemediation("Block JavaScript or VBScript from launching downloaded executable content", ASRScriptDownloads),
			Techniques:  []string{"T1059.005", "T1059.007", "T1204.002"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRScriptDownloads, "a JavaScript or VBScript file can download and start a program")
			},
		},
		{
			ID: "CD-ASR-007", Title: "Defender blocks copied or renamed system tools", Category: "Endpoint protection",
			Severity: SeverityLow,
			Rationale: "Attackers copy or rename Windows' own programs (cmd.exe saved as lsass.exe, a system binary run from a temp folder) to slip past rules written for the real path. " +
				"This rule treats programs from System32 and SysWOW64 as system tools and blocks copies, or files with the same name, run from anywhere else, even if signed. " +
				"It can also block legitimate software that ships its own copy of a system tool, and it needs a current Defender platform; older platforms store the setting without enforcing it.",
			Remediation: asrRemediation("Block use of copied or impersonated system tools", ASRCopiedSystemTools),
			Techniques:  []string{"T1036.003", "T1036.005"},
			Reads:       []string{"defender.preferences"},
			Check: func(f Facts) Result {
				return asrRuleCheck(f, ASRCopiedSystemTools, "a copied or renamed system program runs from any folder unchallenged")
			},
		},
	}
}

type asrRuleEntry struct {
	ID     string `json:"id"`
	Action int    `json:"action"`
}

// asrRuleCheck passes only when the rule is in block mode: audit (2) and
// warn (6) record or ask, but let the attack run.
func asrRuleCheck(f Facts, guid, failReason string) Result {
	var p struct {
		ASRRules []asrRuleEntry `json:"asr_rules"`
	}
	if ok, reason := f.decode("defender.preferences", &p); !ok {
		return unknown(reason)
	}
	want := "ASR rule " + guid + " in block mode (1)"
	for _, r := range p.ASRRules {
		if strings.EqualFold(strings.Trim(r.ID, "{}"), guid) {
			obs := map[string]int{"action": r.Action}
			switch r.Action {
			case asrActionBlock:
				return pass(obs, want)
			case 2:
				return fail(obs, want, "the rule only audits: it records the attempt but doesn't stop it")
			case 6:
				return fail(obs, want, "the rule only warns, and the user can let the attempt through")
			}
			return fail(obs, want, "the rule is configured off; "+failReason)
		}
	}
	return fail(map[string]string{"rule": "not configured"}, want, failReason)
}

// checkDefenderEngines needs all three switches reported: a collector that
// didn't report one leaves the control unknown, never a guessed pass.
func checkDefenderEngines(f Facts) Result {
	var p struct {
		Behavior *bool `json:"disable_behavior_monitoring"`
		Script   *bool `json:"disable_script_scanning"`
		IOAV     *bool `json:"disable_ioav_protection"`
	}
	if ok, reason := f.decode("defender.preferences", &p); !ok {
		return unknown(reason)
	}
	if p.Behavior == nil || p.Script == nil || p.IOAV == nil {
		return unknown("the Defender preferences don't say whether behaviour monitoring, script scanning and download scanning are on (collected by an older collector)")
	}
	obs := map[string]bool{
		"DisableBehaviorMonitoring": *p.Behavior,
		"DisableScriptScanning":     *p.Script,
		"DisableIOAVProtection":     *p.IOAV,
	}
	const want = "DisableBehaviorMonitoring, DisableScriptScanning and DisableIOAVProtection all false"
	var off []string
	if *p.Behavior {
		off = append(off, "behaviour monitoring")
	}
	if *p.Script {
		off = append(off, "script scanning")
	}
	if *p.IOAV {
		off = append(off, "download (IOAV) scanning")
	}
	if len(off) > 0 {
		return fail(obs, want, "turned off: "+strings.Join(off, ", "))
	}
	return pass(obs, want)
}
