// Package sigma evaluates a subset of Sigma detection rules
// (https://github.com/SigmaHQ/sigma-specification) against single events,
// with no network and no code from the rules ever executed.
//
// The subset is what the pinned SigmaHQ rules for Windows process creation,
// PowerShell script blocks and Microsoft Defender use: field|modifier
// selections (contains, startswith, endswith, all, re with i/m/s, cased,
// windash, exists), value lists, null, and condition expressions with
// and/or/not, parentheses, "1 of x*", "all of x*" and "them". A rule that
// needs anything else (aggregations, keyword searches, base64 or numeric
// modifiers, a regular expression Go's RE2 engine can't compile) fails to
// parse with an *UnsupportedError: it is skipped and counted, never
// approximated, so a match always means the rule as written would fire.
//
// Matching follows the specification: plain values are case-insensitive
// and support the * and ? wildcards (a backslash escapes *, ? and itself);
// regular expressions are case-sensitive unless |i is given and match
// anywhere in the value.
package sigma

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// LogSource is the rule's logsource block.
type LogSource struct {
	Product  string `yaml:"product" json:"product,omitempty"`
	Category string `yaml:"category" json:"category,omitempty"`
	Service  string `yaml:"service" json:"service,omitempty"`
}

// Meta is a rule's descriptive fields.
type Meta struct {
	ID             string    `yaml:"id" json:"id"`
	Title          string    `yaml:"title" json:"title"`
	Status         string    `yaml:"status" json:"status,omitempty"`
	Level          string    `yaml:"level" json:"level,omitempty"`
	Author         string    `yaml:"author" json:"author,omitempty"`
	Description    string    `yaml:"description" json:"description,omitempty"`
	References     []string  `yaml:"references" json:"-"`
	Tags           []string  `yaml:"tags" json:"tags,omitempty"`
	FalsePositives []string  `yaml:"falsepositives" json:"-"`
	LogSource      LogSource `yaml:"logsource" json:"logsource"`
}

// Spec is a rule's detection logic, read from YAML but not yet compiled.
// It is plain data, so a rule set can be stored already read (YAML
// parsing is slow) and compiled quickly with Compile.
type Spec struct {
	// Searches maps each detection name to its alternatives, each a list
	// of field conditions that must all hold.
	Searches   map[string][][]FieldSpec `json:"searches"`
	Conditions []string                 `json:"conditions"`
}

// FieldSpec is one "Field|modifiers: values" entry. A nil value is null.
type FieldSpec struct {
	Field     string    `json:"field"`
	Modifiers []string  `json:"modifiers,omitempty"`
	Values    []*string `json:"values"`
}

// Rule is one parsed, evaluable Sigma rule.
type Rule struct {
	Meta
	// Text is the rule exactly as published, for display and copying.
	Text string

	searches  map[string]*search
	condition node
}

// UnsupportedError says why a rule can't be evaluated faithfully.
type UnsupportedError struct{ Reason string }

func (e *UnsupportedError) Error() string { return "sigma: unsupported: " + e.Reason }

func unsupported(format string, a ...any) error {
	return &UnsupportedError{Reason: fmt.Sprintf(format, a...)}
}

// IsUnsupported reports whether err is an *UnsupportedError.
func IsUnsupported(err error) bool {
	var u *UnsupportedError
	return errors.As(err, &u)
}

// UnsupportedReason returns the reason of an *UnsupportedError, or "".
func UnsupportedReason(err error) string {
	var u *UnsupportedError
	if errors.As(err, &u) {
		return u.Reason
	}
	return ""
}

type rawRule struct {
	Meta      `yaml:",inline"`
	Detection yaml.Node `yaml:"detection"`
}

// maxRuleBytes bounds what Parse will read: the largest SigmaHQ rule is
// well under this.
const maxRuleBytes = 256 << 10

// Parse reads and compiles one Sigma rule. Rules using features outside
// the supported subset return an *UnsupportedError; malformed rules return
// another error.
func Parse(text string) (*Rule, error) {
	meta, spec, err := Read(text)
	if err != nil {
		return nil, err
	}
	return Compile(meta, spec, text)
}

// Read parses a rule's YAML into its metadata and detection spec, without
// compiling it.
func Read(text string) (Meta, Spec, error) {
	if len(text) > maxRuleBytes {
		return Meta{}, Spec{}, errors.New("sigma: rule too large")
	}
	var raw rawRule
	if err := yaml.Unmarshal([]byte(text), &raw); err != nil {
		return Meta{}, Spec{}, fmt.Errorf("sigma: %w", err)
	}
	meta := raw.Meta
	meta.Description = strings.TrimSpace(meta.Description)
	if meta.Title == "" || meta.ID == "" {
		return meta, Spec{}, errors.New("sigma: rule has no title or id")
	}
	spec := Spec{Searches: map[string][][]FieldSpec{}}
	det := &raw.Detection
	if det.Kind != yaml.MappingNode {
		return meta, spec, errors.New("sigma: detection is not a mapping")
	}
	for i := 0; i+1 < len(det.Content); i += 2 {
		key, val := det.Content[i].Value, det.Content[i+1]
		switch key {
		case "condition":
			switch val.Kind {
			case yaml.ScalarNode:
				spec.Conditions = append(spec.Conditions, val.Value)
			case yaml.SequenceNode:
				for _, c := range val.Content {
					if c.Kind != yaml.ScalarNode {
						return meta, spec, errors.New("sigma: condition list holds a non-string")
					}
					spec.Conditions = append(spec.Conditions, c.Value)
				}
			default:
				return meta, spec, errors.New("sigma: condition is not a string")
			}
		case "timeframe":
			return meta, spec, unsupported("timeframe (correlation over time)")
		default:
			groups, err := readSearch(val)
			if err != nil {
				return meta, spec, fmt.Errorf("%w (in %q)", err, key)
			}
			spec.Searches[key] = groups
		}
	}
	return meta, spec, nil
}

// Compile turns a spec into an evaluable rule; text is kept for display.
func Compile(meta Meta, spec Spec, text string) (*Rule, error) {
	r := &Rule{Meta: meta, Text: text, searches: map[string]*search{}}
	for name, groups := range spec.Searches {
		s, err := compileSearch(groups)
		if err != nil {
			return nil, fmt.Errorf("%w (in %q)", err, name)
		}
		r.searches[name] = s
	}
	if len(spec.Conditions) == 0 {
		return nil, errors.New("sigma: rule has no condition")
	}
	// Several conditions are alternatives.
	var cond node
	for _, c := range spec.Conditions {
		n, err := parseCondition(c, r.searches)
		if err != nil {
			return nil, err
		}
		if cond == nil {
			cond = n
		} else {
			cond = orNode{cond, n}
		}
	}
	r.condition = cond
	return r, nil
}

// Event is one log event as Sigma field names and string values. A field
// that is absent from the map was not recorded.
type Event map[string]string

// Match reports whether the rule fires on ev.
func (r *Rule) Match(ev Event) bool { return r.condition.eval(r.searches, Prepare(ev)) }

// Fields lists every field the rule's detection refers to, sorted.
func (r *Rule) Fields() []string {
	set := map[string]bool{}
	for _, s := range r.searches {
		for _, g := range s.groups {
			for _, m := range g {
				set[m.field] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// CanMatchWith reports whether the rule could fire at all on events that
// carry only the given fields. A selection that needs a value in a field
// that is never recorded can't match, so a rule whose condition depends on
// one can't fire however suspicious the activity: the honest answer is that
// the evidence it needs wasn't captured, not that it stayed quiet.
func (r *Rule) CanMatchWith(available map[string]bool) bool {
	return r.condition.possible(r.searches, available)
}
