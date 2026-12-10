package compliance

import (
	"fmt"
	"strconv"
	"strings"
)

// Controls over the full-host categories (registry.tree, security.policy,
// audit.policy, windows.features, defender.preferences). Snapshots from an
// older collector lack them, and these controls are then unknown.

const (
	keyWDigest      = `HKLM\SYSTEM\CurrentControlSet\Control\SecurityProviders\WDigest`
	keyDNSClientPol = `HKLM\SOFTWARE\Policies\Microsoft\Windows NT\DNSClient`
	keyLanmanWks    = `HKLM\SYSTEM\CurrentControlSet\Services\LanmanWorkstation\Parameters`

	minPasswordLength = 14
	maxLockoutCount   = 10
	// Audit Process Creation (auditpol subcategory GUID).
	auditProcessCreation = "0cce922b-69ae-11d9-bed3-505054503030"
	// ASR: Block credential stealing from the Windows local security
	// authority subsystem (lsass.exe).
	asrLSASS = "9e6c4e1f-7d60-472f-ba1a-a39ef669e4b2"
)

func extendedControls() []Control {
	return append([]Control{
		{
			ID: "CD-WDIG-001", Title: "Windows doesn't keep sign-in passwords in memory in plain text (WDigest)", Category: "Credential protection",
			Severity:    SeverityHigh,
			Rationale:   "With WDigest credential caching on, anyone who dumps LSASS memory reads users' passwords in clear text, not just hashes.",
			Remediation: "Set UseLogonCredential to 0 under HKLM\\SYSTEM\\CurrentControlSet\\Control\\SecurityProviders\\WDigest (the default on current Windows).",
			Techniques:  []string{"T1003.001"},
			Reads:       []string{"registry.tree"},
			Check: func(f Facts) Result {
				return treeDwordCheck(f, keyWDigest, "UseLogonCredential", 0, func(v int64) bool { return v == 0 },
					"UseLogonCredential = 0 (or unset)", "WDigest keeps a clear-text copy of every signed-in user's password in LSASS memory")
			},
		},
		{
			ID: "CD-LLMNR-001", Title: "Multicast name resolution (LLMNR) is off", Category: "Network",
			Severity:    SeverityMedium,
			Rationale:   "LLMNR answers name lookups from anyone on the local network, so an attacker can impersonate a server and capture password hashes (the Responder attack).",
			Remediation: "Turn off multicast name resolution by Group Policy (Computer Configuration > Administrative Templates > Network > DNS Client), which sets EnableMulticast = 0.",
			Techniques:  []string{"T1557.001"},
			Reads:       []string{"registry.tree"},
			Check: func(f Facts) Result {
				return treeDwordCheck(f, keyDNSClientPol, "EnableMulticast", 1, func(v int64) bool { return v == 0 },
					"EnableMulticast = 0", "LLMNR is on (Windows' default), so name lookups can be answered by any machine on the network")
			},
		},
		{
			ID: "CD-SMB-003", Title: "The SMB client requires signing", Category: "Network",
			Severity:    SeverityMedium,
			Rationale:   "Without signing, an attacker in the middle can relay or tamper with this machine's connections to file shares.",
			Remediation: "Set RequireSecuritySignature = 1 under HKLM\\SYSTEM\\CurrentControlSet\\Services\\LanmanWorkstation\\Parameters (the default from Windows 11 24H2).",
			Techniques:  []string{"T1557"},
			Reads:       []string{"registry.tree", "os.version"},
			Check: func(f Facts) Result {
				def := int64(0)
				if b, ok := f.build(); ok && b >= buildSMBSigningDefault {
					def = 1
				}
				return treeDwordCheck(f, keyLanmanWks, "RequireSecuritySignature", def, func(v int64) bool { return v == 1 },
					"RequireSecuritySignature = 1", "the SMB client doesn't require signing")
			},
		},
		{
			ID: "CD-PSV-001", Title: "PowerShell 2.0 is removed", Category: "Logging",
			Severity:    SeverityMedium,
			Rationale:   "PowerShell 2.0 predates script block logging and AMSI; attackers start it to run scripts that nothing records or scans.",
			Remediation: "Remove the Windows PowerShell 2.0 feature (Disable-WindowsOptionalFeature -Online -FeatureName MicrosoftWindowsPowerShellV2Root).",
			Techniques:  []string{"T1059.001", "T1562.010"},
			Reads:       []string{"windows.features"},
			Check:       checkPowerShell2,
		},
		{
			ID: "CD-PWD-001", Title: fmt.Sprintf("Local passwords must be at least %d characters", minPasswordLength), Category: "Accounts",
			Severity:    SeverityMedium,
			Rationale:   "Short passwords on local accounts are guessed or cracked from their hashes in minutes.",
			Remediation: fmt.Sprintf("Set the minimum password length to %d (net accounts /minpwlen:%d, or Group Policy > Account Policies > Password Policy).", minPasswordLength, minPasswordLength),
			Techniques:  []string{"T1110"},
			Reads:       []string{"security.policy"},
			Check: func(f Facts) Result {
				n, ok, reason := f.systemAccess("MinimumPasswordLength")
				if !ok {
					return unknown(reason)
				}
				want := fmt.Sprintf("MinimumPasswordLength >= %d", minPasswordLength)
				if n < minPasswordLength {
					return fail(map[string]int{"MinimumPasswordLength": n}, want, fmt.Sprintf("local passwords can be as short as %d characters", n))
				}
				return pass(map[string]int{"MinimumPasswordLength": n}, want)
			},
		},
		{
			ID: "CD-LOCK-001", Title: "Local accounts lock after repeated wrong passwords", Category: "Accounts",
			Severity:    SeverityMedium,
			Rationale:   "Without a lockout threshold, an attacker can try passwords against local accounts for as long as they like.",
			Remediation: fmt.Sprintf("Set an account lockout threshold between 1 and %d attempts (net accounts /lockoutthreshold:%d).", maxLockoutCount, maxLockoutCount),
			Techniques:  []string{"T1110.001"},
			Reads:       []string{"security.policy"},
			Check: func(f Facts) Result {
				n, ok, reason := f.systemAccess("LockoutBadCount")
				if !ok {
					return unknown(reason)
				}
				want := fmt.Sprintf("LockoutBadCount between 1 and %d", maxLockoutCount)
				obs := map[string]int{"LockoutBadCount": n}
				switch {
				case n == 0:
					return fail(obs, want, "accounts never lock, however many wrong passwords are tried")
				case n > maxLockoutCount:
					return fail(obs, want, fmt.Sprintf("accounts only lock after %d wrong passwords", n))
				}
				return pass(obs, want)
			},
		},
		{
			ID: "CD-AUD-001", Title: "New processes are recorded in the Security log", Category: "Logging",
			Severity:    SeverityMedium,
			Rationale:   "Without process-creation auditing (event 4688) there is no record of what an attacker ran on the machine.",
			Remediation: "Turn on success auditing for Detailed Tracking > Process Creation (auditpol /set /subcategory:\"Process Creation\" /success:enable).",
			Techniques:  []string{"T1059", "T1204"},
			Reads:       []string{"audit.policy"},
			Check:       checkProcessCreationAudit,
		},
		{
			ID: "CD-ASR-001", Title: "Defender blocks credential theft from LSASS", Category: "Credential protection",
			Severity:    SeverityMedium,
			Rationale:   "This attack surface reduction rule stops most tools that read passwords and hashes out of LSASS memory, even when they run as an administrator.",
			Remediation: "Turn on the ASR rule \"Block credential stealing from the Windows local security authority subsystem\" in block mode (Add-MpPreference -AttackSurfaceReductionRules_Ids " + asrLSASS + " -AttackSurfaceReductionRules_Actions Enabled).",
			Techniques:  []string{"T1003.001"},
			Reads:       []string{"defender.preferences"},
			Check:       checkASRLSASS,
		},
	}, counterControls()...)
}

type treeValue struct {
	Type string `json:"type"`
	Data string `json:"data"`
}

type registryTree struct {
	Keys map[string]map[string]treeValue `json:"keys"`
}

// treeDword reads one numeric value from registry.tree. set=false means
// the value or its key doesn't exist, so Windows' default applies.
func (f Facts) treeDword(key, name string) (value int64, set, ok bool, reason string) {
	var t registryTree
	if ok, reason := f.decode("registry.tree", &t); !ok {
		return 0, false, false, reason
	}
	for k, vals := range t.Keys {
		if !strings.EqualFold(k, key) {
			continue
		}
		for n, v := range vals {
			if strings.EqualFold(n, name) {
				x, good := parseRegNumber(v.Data)
				return x, good, true, ""
			}
		}
	}
	return 0, false, true, ""
}

func treeDwordCheck(f Facts, key, name string, windowsDefault int64, good func(int64) bool, want, failReason string) Result {
	v, set, ok, reason := f.treeDword(key, name)
	if !ok {
		return unknown(reason)
	}
	e := effective{Value: windowsDefault}
	if set {
		e = effective{Value: v, Explicit: true}
	}
	obs := map[string]effective{name: e}
	if !good(e.Value) {
		return fail(obs, want, failReason)
	}
	return pass(obs, want)
}

func (f Facts) systemAccess(name string) (int, bool, string) {
	var p struct {
		SystemAccess map[string]string `json:"system_access"`
	}
	if ok, reason := f.decode("security.policy", &p); !ok {
		return 0, false, reason
	}
	raw, present := p.SystemAccess[name]
	if !present {
		return 0, false, fmt.Sprintf("the security policy export has no %s", name)
	}
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, false, fmt.Sprintf("%s is %q, not a number", name, raw)
	}
	return n, true, ""
}

func checkPowerShell2(f Facts) Result {
	var feats []struct {
		Name  string `json:"name"`
		State int    `json:"state"`
	}
	if ok, reason := f.decode("windows.features", &feats); !ok {
		return unknown(reason)
	}
	want := "MicrosoftWindowsPowerShellV2Root not enabled"
	for _, ft := range feats {
		if strings.EqualFold(ft.Name, "MicrosoftWindowsPowerShellV2Root") || strings.EqualFold(ft.Name, "MicrosoftWindowsPowerShellV2") {
			if ft.State == 1 {
				return fail(map[string]any{ft.Name: "enabled"}, want, "PowerShell 2.0 is installed and can be started with powershell -Version 2")
			}
		}
	}
	return pass(map[string]any{"MicrosoftWindowsPowerShellV2Root": "not enabled"}, want)
}

func checkProcessCreationAudit(f Facts) Result {
	var subs []struct {
		GUID  string `json:"guid"`
		Value int    `json:"value"`
	}
	if ok, reason := f.decode("audit.policy", &subs); !ok {
		return unknown(reason)
	}
	want := "Process Creation audited on success"
	for _, s := range subs {
		if strings.EqualFold(strings.Trim(s.GUID, "{}"), auditProcessCreation) {
			obs := map[string]int{"Process Creation": s.Value}
			if s.Value&1 == 0 {
				return fail(obs, want, "starting a program leaves no event in the Security log")
			}
			return pass(obs, want)
		}
	}
	return fail(map[string]string{"Process Creation": "not configured"}, want, "starting a program leaves no event in the Security log")
}

func checkASRLSASS(f Facts) Result {
	var p struct {
		DisableRealtime bool `json:"disable_realtime_monitoring"`
		ASRRules        []struct {
			ID     string `json:"id"`
			Action int    `json:"action"`
		} `json:"asr_rules"`
	}
	if ok, reason := f.decode("defender.preferences", &p); !ok {
		return unknown(reason)
	}
	want := "ASR rule " + asrLSASS + " in block mode (1)"
	for _, r := range p.ASRRules {
		if strings.EqualFold(r.ID, asrLSASS) {
			obs := map[string]int{"action": r.Action}
			if r.Action != 1 {
				return fail(obs, want, "the rule exists but only audits or warns")
			}
			return pass(obs, want)
		}
	}
	return fail(map[string]string{"rule": "not configured"}, want, "nothing stops a program from reading LSASS memory")
}
