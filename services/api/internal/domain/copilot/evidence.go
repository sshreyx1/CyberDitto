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

// reGroup matches a citation group a model may write instead of single
// citations: a range [E2-E7] (also with an en dash, or [E2-7]) or a list
// [E2, E5; E9].
var reGroup = regexp.MustCompile(`\[\s*E\d+(?:\s*[-–—,;]\s*E?\d+)+\s*\]`)
var reGroupPart = regexp.MustCompile(`([-–—,;]?)\s*E?(\d+)`)

// maxRange caps how many citations one range may expand to, so a typo
// like [E1-E9999] can't flood an answer.
const maxRange = 20

// expandCitations rewrites citation groups as single citations,
// [E2-E4] → [E2][E3][E4], so each one is checked on its own. A range
// that runs backwards or is too long becomes [unverified].
func expandCitations(answer string) string {
	return reGroup.ReplaceAllStringFunc(answer, func(m string) string {
		var ids []int
		for _, p := range reGroupPart.FindAllStringSubmatch(m, -1) {
			var n int
			fmt.Sscanf(p[2], "%d", &n)
			if p[1] == "-" || p[1] == "–" || p[1] == "—" {
				if len(ids) == 0 {
					return "[unverified]"
				}
				from := ids[len(ids)-1]
				if n < from || n-from > maxRange {
					return "[unverified]"
				}
				for i := from + 1; i <= n; i++ {
					ids = append(ids, i)
				}
				continue
			}
			ids = append(ids, n)
		}
		if len(ids) > maxRange {
			return "[unverified]"
		}
		var b strings.Builder
		for _, id := range ids {
			fmt.Fprintf(&b, "[E%d]", id)
		}
		return b.String()
	})
}

// ValidateCitations replaces any [E#] that isn't in evidence with
// [unverified] — a model can't invent a source — and reports which
// citations were valid and which weren't. Ranges and lists ([E2-E7],
// [E2, E5]) are expanded first, so each cited item is checked.
func ValidateCitations(answer string, evidence []Evidence) (string, CitationCheck) {
	answer = expandCitations(answer)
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
