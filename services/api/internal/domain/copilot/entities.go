package copilot

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// PageContext is what the console sends with a message: the page the user
// is on and the entity it shows, so "explain this finding" resolves
// without the user pasting IDs. It is a hint, never an authorisation:
// every ID is looked up again in the caller's workspace.
type PageContext struct {
	Page       string `json:"page,omitempty"`
	EntityType string `json:"entity_type,omitempty"` // assessment | finding | run | twin | asset | technique
	EntityID   string `json:"entity_id,omitempty"`
	// ControlID narrows an assessment page to one finding.
	ControlID string `json:"control_id,omitempty"`
}

// Entities are the identifiers found in a message and its page context.
type Entities struct {
	UUIDs      []uuid.UUID
	Controls   []string // CD-XXX-000, upper-cased
	Techniques []string // T1234 or T1234.001, upper-cased
	Context    PageContext
}

var (
	reUUIDText      = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)
	reControlText   = regexp.MustCompile(`(?i)\bcd-[a-z]+-\d{3}\b`)
	reTechniqueText = regexp.MustCompile(`(?i)\bt\d{4}(\.\d{3})?\b`)
	reControlID     = regexp.MustCompile(`^CD-[A-Z]+-\d{3}$`)
	reTechniqueID   = regexp.MustCompile(`^T\d{4}(\.\d{3})?$`)
)

// Extract finds identifiers in text and merges in the page context.
func Extract(text string, ctx PageContext) Entities {
	e := Entities{Context: ctx}
	seen := map[string]bool{}
	for _, m := range reUUIDText.FindAllString(text, -1) {
		if id, err := uuid.Parse(m); err == nil && !seen[id.String()] {
			seen[id.String()] = true
			e.UUIDs = append(e.UUIDs, id)
		}
	}
	for _, m := range reControlText.FindAllString(text, -1) {
		if u := strings.ToUpper(m); !seen[u] {
			seen[u] = true
			e.Controls = append(e.Controls, u)
		}
	}
	if c := strings.ToUpper(strings.TrimSpace(ctx.ControlID)); reControlID.MatchString(c) && !seen[c] {
		e.Controls = append(e.Controls, c)
	}
	for _, m := range reTechniqueText.FindAllString(text, -1) {
		if u := strings.ToUpper(m); !seen[u] {
			seen[u] = true
			e.Techniques = append(e.Techniques, u)
		}
	}
	if ctx.EntityType == "technique" {
		if t := strings.ToUpper(strings.TrimSpace(ctx.EntityID)); reTechniqueID.MatchString(t) && !seen[t] {
			e.Techniques = append(e.Techniques, t)
		}
	}
	return e
}

// ContextID returns the page entity's UUID if it is of the given type.
func (e Entities) ContextID(entityType string) (uuid.UUID, bool) {
	if e.Context.EntityType != entityType {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(e.Context.EntityID)
	return id, err == nil
}

// Keywords returns the lower-cased content words of text, for catalog
// search: stop-words and very short words removed.
func Keywords(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-')
	}) {
		w = strings.Trim(w, ".-")
		if len(w) < 3 || stopWords[w] || seen[w] {
			continue
		}
		seen[w] = true
		out = append(out, w)
	}
	return out
}

var stopWords = map[string]bool{
	"the": true, "and": true, "for": true, "with": true, "what": true, "which": true, "tests": true,
	"test": true, "show": true, "find": true, "search": true, "catalog": true, "any": true, "are": true,
	"there": true, "list": true, "about": true, "that": true, "this": true, "have": true, "you": true,
	"me": true, "can": true, "run": true, "twin": true, "my": true, "on": true, "lab": true, "please": true,
	"scenario": true, "scenarios": true, "against": true, "start": true, "launch": true, "emulate": true,
	"emulation": true, "propose": true, "available": true, "exist": true, "does": true, "cover": true,
	"tell": true, "give": true, "look": true, "for.": true, "all": true, "into": true, "from": true,
	"using": true, "use": true, "how": true, "attack": true, "attacks": true, "technique": true, "techniques": true,
}
