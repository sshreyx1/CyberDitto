package copilot

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
)

// card is how one evidence item reads in a composed answer: a scannable
// line (bold heading, a tag, the citation), one plain sentence on why it
// matters, and muted reference detail. A lead card is the answer's
// opening summary rather than a list item.
//
// Cards are built from the same records as the evidence, so they add no
// facts; they only decide what a security person sees first.
type card struct {
	Lead    bool
	Heading string
	// Tag is a short status or severity word ("high", "regressed",
	// "missed"); the console colours it.
	Tag string
	// Summary follows the heading on the same line (lead cards).
	Summary string
	Why     string
	Meta    []string
}

// apply runs f over every text field: pseudonymisation and its reverse.
func (c card) apply(f func(string) string) card {
	c.Heading, c.Summary, c.Why = f(c.Heading), f(c.Summary), f(c.Why)
	meta := make([]string, len(c.Meta))
	for i, m := range c.Meta {
		meta[i] = f(m)
	}
	c.Meta = meta
	return c
}

// listHeadings introduces the list of cards for an intent.
var listHeadings = map[string]string{
	"posture_summary":     "Failing controls, most severe first",
	"top_gaps":            "Fix these first",
	"explain_finding":     "What it checks and what was found",
	"explain_score":       "How the score is worked out",
	"compare_assessments": "What changed",
	"run_status":          "Tests in this run",
}

var composedOutros = map[string]string{
	"top_gaps":      "Priority weighs severity, whether a twin showed the attack working, how common it is and exposure; untested gaps count less.",
	"run_status":    "An outcome counts as blocked, detected or logged only when Defender or the twin's own logs show it; otherwise it is missed.",
	"explain_score": "Unknown and not-applicable controls don't count either way, so the score reflects only what was measured.",
}

// compose builds the deterministic answer. For the intents above, when
// the tools attached cards, it lays them out for scanning; otherwise it is
// the domain template. Every evidence item is cited either way.
func compose(intent string, evidence []copilot.Evidence, cards map[string]card, empty string) string {
	heading, laidOut := listHeadings[intent]
	if empty != "" || len(cards) == 0 || !laidOut {
		return copilot.Template(intent, evidence, empty)
	}
	var b strings.Builder
	var leads, items []string
	for _, e := range evidence {
		c, ok := cards[e.ID]
		switch {
		case ok && c.Lead:
			leads = append(leads, leadText(c, e.ID))
		case ok:
			items = append(items, itemText(c, e.ID))
		default:
			line := e.Title
			if e.Detail != "" {
				line += ": " + e.Detail
			}
			items = append(items, fmt.Sprintf("- %s [%s]", line, e.ID))
		}
	}
	b.WriteString(strings.Join(leads, "\n\n"))
	if len(items) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "### %s\n", heading)
		b.WriteString(strings.Join(items, "\n"))
	}
	if outro, ok := composedOutros[intent]; ok {
		b.WriteString("\n\n")
		b.WriteString(outro)
	}
	return b.String()
}

func leadText(c card, id string) string {
	line := "**" + c.Heading + "**"
	if c.Summary != "" {
		line += " " + c.Summary
	}
	line += " [" + id + "]"
	if len(c.Meta) > 0 {
		line += "\n" + strings.Join(c.Meta, " · ")
	}
	return line
}

func itemText(c card, id string) string {
	line := "- **" + c.Heading + "**"
	if c.Tag != "" {
		line += " `" + c.Tag + "`"
	}
	line += " [" + id + "]"
	if c.Why != "" {
		line += "\n  " + c.Why
	}
	if len(c.Meta) > 0 {
		line += "\n  " + strings.Join(c.Meta, " · ")
	}
	return line
}

// reCite matches one citation in a draft.
var reCite = regexp.MustCompile(`\[E\d+\]`)

// missingCitations lists the draft's citations that are not among an
// answer's valid ones.
func missingCitations(draft string, valid []string) []string {
	have := map[string]bool{}
	for _, id := range valid {
		have[id] = true
	}
	var missing []string
	seen := map[string]bool{}
	for _, m := range reCite.FindAllString(draft, -1) {
		id := m[1 : len(m)-1]
		if !have[id] && !seen[id] {
			seen[id] = true
			missing = append(missing, id)
		}
	}
	return missing
}

// restoreCitations appends the evidence a rewrite left out, so the
// polished answer still points at every record the draft did.
func restoreCitations(answer string, evidence []copilot.Evidence, cards map[string]card, missing []string) string {
	if len(missing) == 0 {
		return answer
	}
	byID := map[string]copilot.Evidence{}
	for _, e := range evidence {
		byID[e.ID] = e
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(answer, "\n "))
	b.WriteString("\n\nAlso from your records:")
	for _, id := range missing {
		title := byID[id].Title
		if c, ok := cards[id]; ok && c.Heading != "" {
			title = c.Heading
			if c.Tag != "" {
				title += " `" + c.Tag + "`"
			}
		}
		fmt.Fprintf(&b, "\n- %s [%s]", title, id)
	}
	return b.String()
}

// --- formatting helpers -------------------------------------------------------

// fmtScore rounds a 0-100 score to one decimal place and drops a trailing
// ".0": 70.09 → "70.1", 85.0 → "85".
func fmtScore(s float64) string {
	return strconv.FormatFloat(roundTo(s, 1), 'f', -1, 64)
}

func roundTo(f float64, places int) float64 {
	p, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'f', places, 64), 64)
	return p
}

// sentence capitalises the first letter and ends with a full stop.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	s = string(r)
	if !strings.HasSuffix(s, ".") && !strings.HasSuffix(s, "!") && !strings.HasSuffix(s, "?") {
		s += "."
	}
	return s
}

// readable renders an observed value as text instead of raw JSON:
// {"rule":"not configured"} → "rule not configured",
// {"enabled":false,"mode":0} → "enabled: no, mode: 0".
func readable(v any) string {
	if v == nil {
		return ""
	}
	// Normalise structs and typed maps through JSON.
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	var g any
	if err := json.Unmarshal(raw, &g); err != nil {
		return string(raw)
	}
	return readableValue(g, 0)
}

func readableValue(v any, depth int) string {
	switch t := v.(type) {
	case nil:
		return "nothing"
	case bool:
		if t {
			return "yes"
		}
		return "no"
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case string:
		if t == "" {
			return "empty"
		}
		return t
	case []any:
		if len(t) == 0 {
			return "none"
		}
		parts := make([]string, len(t))
		for i, x := range t {
			parts[i] = readableValue(x, depth+1)
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		if len(t) == 0 || depth > 1 {
			b, _ := json.Marshal(t)
			return string(b)
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) == 1 {
			if s, ok := t[keys[0]].(string); ok {
				return strings.ReplaceAll(keys[0], "_", " ") + " " + readableValue(s, depth+1)
			}
		}
		parts := make([]string, len(keys))
		for i, k := range keys {
			parts[i] = strings.ReplaceAll(k, "_", " ") + ": " + readableValue(t[k], depth+1)
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprint(t)
	}
}
