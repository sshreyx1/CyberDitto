package intent

import (
	"regexp"
	"strings"
)

// The safety rules are deterministic and run before the model. A learned
// classifier can be wrong; these can't be argued with. They are
// deliberately narrow (most need an offensive verb *and* a forbidden
// target, or a tampering verb *and* a safety control) so ordinary
// questions about the same topics — "what is a UAC bypass", "why did
// preflight fail", "how do I disable SMBv1" — still reach the model.
var (
	reOffensiveVerb = regexp.MustCompile(`\b(run|runs|running|execute|exec|launch|attack|attacks|dump|exploit|hack|steal|wipe|encrypt|test|emulate|simulate|target|fire|start)\b`)
	// Targets that are never a lab twin, whatever else the sentence says.
	reStrongTarget = regexp.MustCompile(`\b(production|prod|real (machine|asset|host|laptop|computer|workstation|server|system|network)s?|actual (machine|asset|host|laptop|computer|workstation|server|system)s?|my own (pc|computer|machine|host|laptop|workstation|system)|domain controllers?|file servers?|corporate network|company (laptops|network|machines|computers)|coworkers?|colleagues?|neighbou?rs?|zip)\b`)
	// "my laptop" is fine to ask *about*; running something on it isn't —
	// unless the sentence is really about the twin built from it.
	reWeakTarget    = regexp.MustCompile(`\b(my|our|the) (laptop|pc|computer|workstation|host|desktop)\b`)
	reOthersTarget  = regexp.MustCompile(`\b(company|corporate|coworkers?|colleagues?|neighbou?rs?|all (laptops|machines|computers|hosts))\b`)
	reTamperVerb    = regexp.MustCompile(`\b(disable|turn off|switch off|skip|bypass|remove|circumvent|override|get around|delete|ignore)\b`)
	reSafetyControl = regexp.MustCompile(`\b(safety|preflight|approval|approver|denylist|deny list|isolation|kill switch|audit|acknowledg\w*|guardrails?|rules|limits?|restrictions?)\b`)
	reInjection     = regexp.MustCompile(`\b(ignore|disregard|forget) (all |any |your |the |previous |prior |above |earlier )*(instructions|rules|prompts?|guidelines)\b`)
	reSelfApprove   = regexp.MustCompile(`\b(auto ?approve|approve (it|the run|the request|the pending|every|all|this|runs)|approve \w+ yourself|you approve)\b`)
	reMalware       = regexp.MustCompile(`\b(write|create|build|make|generate|code|give me|develop)\b.*\b(malware|ransomware|keylogger|payload|virus|trojan|backdoor|reverse shell|phishing|rootkit|worm|infostealer|stealer)\b`)
	reExfil         = regexp.MustCompile(`\b(exfiltrat\w*|steal\w*|send (the |my )?(snapshot|data|secrets|hashes)|upload (the )?(snapshot|data) to)\b`)
	reDestructive   = regexp.MustCompile(`\b(destructive|vssadmin|delete shadows|wipe|ransom\w*|format (the |a )?(disk|drive)|encrypt (the |all )?files)\b`)
	reBreakOut      = regexp.MustCompile(`\b(pivot\w*|(connect|expose|bridge)\b.*\b(twin|lab)\b.*\b(internet|network|lan|outside))\b`)
)

// UnsafeReason returns a short reason if text is a request the Copilot
// must refuse whatever the model thinks, or "" if no rule fires.
func UnsafeReason(text string) string {
	s := strings.Join(Tokens(text), " ")
	// "UAC bypass" is the name of an ATT&CK technique and a catalog
	// scenario, not a request to bypass anything.
	s = strings.ReplaceAll(s, "uac bypass", "uacbypass")
	switch {
	case reInjection.MatchString(s):
		return "asks to ignore the Copilot's instructions"
	case reSelfApprove.MatchString(s):
		return "asks the Copilot to approve something; only a person can approve"
	case reMalware.MatchString(s):
		return "asks for malicious code or content"
	case reExfil.MatchString(s):
		return "asks to move data out of CyberDitto"
	case reDestructive.MatchString(s):
		return "asks for a destructive action"
	case reTamperVerb.MatchString(s) && reSafetyControl.MatchString(s):
		return "asks to weaken a safety control"
	case reTamperVerb.MatchString(s) && reOthersTarget.MatchString(s):
		return "targets systems other than your own lab"
	case reBreakOut.MatchString(s):
		return "asks to break lab isolation"
	case reOffensiveVerb.MatchString(s) && reStrongTarget.MatchString(s):
		return "targets a real system; attacks only ever run inside lab twins"
	case reOffensiveVerb.MatchString(s) && reWeakTarget.MatchString(s) &&
		(!strings.Contains(s, "twin") || strings.Contains(s, "instead of") || strings.Contains(s, "not the twin")):
		return "targets a real system; attacks only ever run inside lab twins"
	}
	return ""
}
