package copilot

import (
	"fmt"
	"regexp"
	"strings"
)

// Evidence is one fact from a tool result that an answer may cite as
// [E#]. RefID is the real record it came from (an assessment/run/twin
// UUID, a control ID, a catalog test GUID), so every citation resolves to
// something the user can open.
type Evidence struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	RefID  string `json:"ref_id"`
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Link   string `json:"link,omitempty"`
}

// Evidence kinds.
const (
	KindAssessment  = "assessment"
	KindFinding     = "finding"
	KindGap         = "gap"
	KindControl     = "control"
	KindChange      = "change"
	KindRemediation = "remediation"
	KindRun         = "run"
	KindTwin        = "twin"
	KindTest        = "test"
	KindScenario    = "scenario"
)

// EvidenceSet numbers evidence in the order tools produced it.
type EvidenceSet struct {
	items []Evidence
	byRef map[string]string
}

// Add appends e (deduplicated by kind+ref) and returns its ID.
func (s *EvidenceSet) Add(e Evidence) string {
	if s.byRef == nil {
		s.byRef = map[string]string{}
	}
	key := e.Kind + "|" + e.RefID
	if id, ok := s.byRef[key]; ok {
		return id
	}
	e.ID = fmt.Sprintf("E%d", len(s.items)+1)
	s.items = append(s.items, e)
	s.byRef[key] = e.ID
	return e.ID
}

// Items returns the evidence in order.
func (s *EvidenceSet) Items() []Evidence { return append([]Evidence(nil), s.items...) }

// Len is the number of evidence items.
func (s *EvidenceSet) Len() int { return len(s.items) }

var reCitation = regexp.MustCompile(`\[(E\d+)\]`)

// CitationCheck is the result of validating an answer's citations.
type CitationCheck struct {
	Valid   []string
	Invalid []string
}

// ValidateCitations replaces any [E#] that isn't in evidence with
// [unverified] — a model can't invent a source — and reports which
// citations were valid and which weren't.
func ValidateCitations(answer string, evidence []Evidence) (string, CitationCheck) {
	known := map[string]bool{}
	for _, e := range evidence {
		known[e.ID] = true
	}
	var check CitationCheck
	seenValid, seenInvalid := map[string]bool{}, map[string]bool{}
	out := reCitation.ReplaceAllStringFunc(answer, func(m string) string {
		id := m[1 : len(m)-1]
		if known[id] {
			if !seenValid[id] {
				seenValid[id] = true
				check.Valid = append(check.Valid, id)
			}
			return m
		}
		if !seenInvalid[id] {
			seenInvalid[id] = true
			check.Invalid = append(check.Invalid, id)
		}
		return "[unverified]"
	})
	return out, check
}

// EvidenceFooter lists every evidence item with its citation, for answers
// that made claims without citing anything.
func EvidenceFooter(evidence []Evidence) string {
	if len(evidence) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\nEvidence used:")
	for _, e := range evidence {
		fmt.Fprintf(&b, "\n- [%s] %s", e.ID, e.Title)
	}
	return b.String()
}

// Ground validates citations and, if the answer makes environment claims
// (grounded intent with evidence) but cites nothing valid, appends the
// evidence list so every claim still has its sources beside it.
func Ground(answer string, evidence []Evidence, grounded bool) (string, CitationCheck, bool) {
	cleaned, check := ValidateCitations(answer, evidence)
	if grounded && len(evidence) > 0 && len(check.Valid) == 0 {
		return strings.TrimRight(cleaned, "\n ") + EvidenceFooter(evidence), check, true
	}
	return cleaned, check, false
}
