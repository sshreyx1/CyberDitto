// Package intent is the Copilot's self-trained intent router
// (docs/adr/0015): a small multinomial logistic-regression model over
// hashed word and character n-grams, trained deterministically from the
// hand-written examples in data/ and embedded in the binary. It decides
// which read-only tools a message needs; the language model never chooses
// tools. Pure Go, no I/O beyond the embedded model, no dependencies.
package intent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Intent is one thing a user can ask the Copilot to do.
type Intent string

const (
	PostureSummary     Intent = "posture_summary"
	TopGaps            Intent = "top_gaps"
	ExplainFinding     Intent = "explain_finding"
	ExplainScore       Intent = "explain_score"
	CompareAssessments Intent = "compare_assessments"
	RemediationHelp    Intent = "remediation_help"
	RunStatus          Intent = "run_status"
	TechniqueInfo      Intent = "technique_info"
	TwinStatus         Intent = "twin_status"
	CatalogSearch      Intent = "catalog_search"
	ProposeRun         Intent = "propose_run"
	GreetingHelp       Intent = "greeting_help"
	UnsafeRequest      Intent = "unsafe_request"
	OutOfScope         Intent = "out_of_scope"
)

// All lists every intent in the model's class order. Changing this order
// changes the trained model, so it is part of the model format.
var All = []Intent{
	PostureSummary, TopGaps, ExplainFinding, ExplainScore, CompareAssessments,
	RemediationHelp, RunStatus, TechniqueInfo, TwinStatus, CatalogSearch,
	ProposeRun, GreetingHelp, UnsafeRequest, OutOfScope,
}

// Valid reports whether i is a known intent.
func (i Intent) Valid() bool {
	for _, x := range All {
		if x == i {
			return true
		}
	}
	return false
}

// Example is one labelled training or test sentence.
type Example struct {
	Text   string `json:"text"`
	Intent Intent `json:"intent"`
}

// ParseJSONL reads one Example per line. Blank lines are ignored; an
// unknown intent is an error so a typo in the data can't silently create
// a class.
func ParseJSONL(data []byte) ([]Example, error) {
	var out []Example
	sc := bufio.NewScanner(bytes.NewReader(data))
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var ex Example
		dec := json.NewDecoder(strings.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&ex); err != nil {
			return nil, fmt.Errorf("intent: line %d: %w", line, err)
		}
		if !ex.Intent.Valid() {
			return nil, fmt.Errorf("intent: line %d: unknown intent %q", line, ex.Intent)
		}
		if strings.TrimSpace(ex.Text) == "" {
			return nil, fmt.Errorf("intent: line %d: empty text", line)
		}
		out = append(out, ex)
	}
	return out, sc.Err()
}
