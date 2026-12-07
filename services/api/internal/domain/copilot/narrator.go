package copilot

import (
	"fmt"
	"strings"
)

// Fixed answers that never involve tools or a model.
const (
	RefusalText = "I can't help with that. CyberDitto only runs catalog attack tests inside isolated lab twins, after a person with the approver role approves them in the console, and its safety checks (preflight, the destructive-test denylist, lab isolation, the kill switch and the audit log) can't be turned off or bypassed from here. I also can't write malicious code or move data out of CyberDitto.\n\nI can explain your findings and gaps, help with remediation, or propose a run on one of your twins for an approver to review."

	HelpText = "I'm Ditto Copilot. I answer from your own CyberDitto data and cite where each fact came from. You can ask me to:\n- summarise your posture or explain your score\n- list your top gaps, or explain a finding (e.g. \"explain CD-LSA-001\")\n- compare two assessments\n- help with remediation for a failed control\n- report on emulation runs and twins\n- look up an ATT&CK technique or search the attack catalog\n- propose a run on a twin (an approver still has to approve it, and preflight still checks it)\n\nI can't start, approve or change anything myself."

	ClarifyText = "I'm not sure what you're asking. I can summarise your posture, list top gaps, explain a finding or your score, compare assessments, help with remediation, report on runs and twins, look up techniques and catalog tests, or propose a run on a twin. Could you rephrase?"

	OutOfScopeText = "That's outside what I can help with. I only answer questions about your CyberDitto workspace: posture, findings, gaps, remediation, twins, emulation runs and the attack catalog."
)

// Grounded reports whether answers for an intent make claims about the
// user's environment (and so must cite evidence).
func Grounded(intent string) bool {
	switch intent {
	case "greeting_help", "unsafe_request", "out_of_scope":
		return false
	}
	return true
}

var intros = map[string]string{
	"posture_summary":     "Here's where your posture stands:",
	"top_gaps":            "Your highest-priority gaps, most urgent first:",
	"explain_finding":     "Here's what this control checks and what was found:",
	"explain_score":       "How your posture score is calculated:",
	"compare_assessments": "What changed between the two assessments:",
	"remediation_help":    "How to fix it:",
	"run_status":          "Here's what happened in the emulation run:",
	"technique_info":      "What CyberDitto knows about this technique:",
	"twin_status":         "Your lab twins:",
	"catalog_search":      "Matching tests and scenarios in the pinned attack catalog:",
	"propose_run":         "I've prepared a run proposal for an approver to review. Nothing has been started:",
}

var outros = map[string]string{
	"top_gaps":         "Priority is severity × evidence × prevalence × exposure; a gap backed by a technique observed succeeding on a twin counts fully, an untested one at 0.3.",
	"remediation_help": "Export the remediation bundle from the assessment page: it dry-runs by default, writes a rollback file before applying, and verifies each change. Try it on a twin first.",
	"run_status":       "An outcome is blocked, detected or logged only when Defender or the twin's own logs show it; otherwise it is missed. Runs on the fake provider execute nothing and record not_executed instead.",
	"propose_run":      "An approver must approve this in the console and acknowledge authorised use; preflight then checks the twin, lab isolation, the catalog and run limits again before anything runs.",
	"explain_score":    "Unknown and not-applicable controls don't count either way, so the score reflects only what was actually measured.",
}

// Template is the deterministic narrator: it states the evidence, cites
// every item, and never adds anything the evidence doesn't contain. It is
// the answer when no model is configured or reachable, and the draft a
// model rewrites when one is.
//
// empty, when set, is a deterministic statement from the tools ("there's
// nothing to compare yet"): it is the answer, followed by whatever
// evidence the tools did gather so it stays cited.
func Template(intent string, evidence []Evidence, empty string) string {
	if len(evidence) == 0 && empty == "" {
		empty = "I couldn't find any data in this workspace to answer that."
	}
	if empty != "" {
		return empty + EvidenceFooter(evidence)
	}
	var b strings.Builder
	if intro, ok := intros[intent]; ok {
		b.WriteString(intro)
	} else {
		b.WriteString("Here's what I found:")
	}
	for _, e := range evidence {
		line := e.Title
		if e.Detail != "" {
			line += ": " + e.Detail
		}
		fmt.Fprintf(&b, "\n- %s [%s]", line, e.ID)
	}
	if outro, ok := outros[intent]; ok {
		b.WriteString("\n\n")
		b.WriteString(outro)
	}
	return b.String()
}
