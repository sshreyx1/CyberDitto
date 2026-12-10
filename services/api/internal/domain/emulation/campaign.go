package emulation

import (
	"fmt"
	"regexp"
	"strings"
)

// A kill-chain campaign is an ordered chain of curated catalog tests, each
// step a pinned Atomic Red Team test (never free text). A step declares the
// typed facts it needs (produced by an earlier step) and the facts it
// produces. Facts are extracted from a step's own output and evidence by a
// declared regexp, validated against a strict type pattern, and passed only
// as a named input argument of the next curated test — never spliced into a
// command string (docs/adr/0027). Caldera-style: a step runs only once the
// facts it needs exist and no earlier step was blocked.
//
// This file is pure (no I/O). The execution loop and twin revert live in the
// app layer; the safety invariants (§6.4) are unchanged: every step is a
// catalog test, run through the same preflight and provider as any other.

// FactType is the kind of value a fact carries. Each type has a strict
// pattern: a value that does not match is rejected, so a fact can never
// carry a space or a shell metacharacter into the next step's input.
type FactType string

const (
	FactPath     FactType = "path"     // a Windows file or registry path, incl. %env% and $env:
	FactAccount  FactType = "account"  // a local or domain account name (DOMAIN\user allowed)
	FactTask     FactType = "task"     // a scheduled-task name
	FactService  FactType = "service"  // a Windows service name
	FactHostname FactType = "hostname" // a computer name
)

// factTypePattern is the strict validator for each fact type. It is anchored
// and allows no whitespace and none of the shell metacharacters
// (& | ; < > " ' ` ( ) spaces) that would let a value break out of an input
// argument. Paths allow the Windows path alphabet plus %…% and $env: forms.
var factTypePattern = map[FactType]*regexp.Regexp{
	FactPath:     regexp.MustCompile(`^[A-Za-z0-9%$:_.\\/{}+-]{1,260}$`),
	FactAccount:  regexp.MustCompile(`^[A-Za-z0-9._\\-]{1,64}$`),
	FactTask:     regexp.MustCompile(`^[A-Za-z0-9._\\-]{1,96}$`),
	FactService:  regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`),
	FactHostname: regexp.MustCompile(`^[A-Za-z0-9.-]{1,64}$`),
}

// ValidFactType reports whether ft is a known fact type.
func ValidFactType(ft FactType) bool {
	_, ok := factTypePattern[ft]
	return ok
}

// ValidateFactValue reports whether value is a legal value for the type: it
// must match the type's strict pattern exactly.
func ValidateFactValue(ft FactType, value string) bool {
	re, ok := factTypePattern[ft]
	return ok && re.MatchString(value)
}

// FactSpec declares one fact a step produces: a name, a type, and the regexp
// (with exactly one capture group) that lifts the value out of the step's
// output and evidence.
type FactSpec struct {
	Name    string   `json:"name"`
	Type    FactType `json:"type"`
	Pattern string   `json:"pattern"`
}

// FactBinding wires a fact produced earlier into a named input argument of
// this step's test. The value only ever reaches the command through the
// test's own #{input} placeholder (ResolveCommand), so it is substituted,
// not concatenated.
type FactBinding struct {
	Fact  string `json:"fact"`  // a fact name produced by an earlier step
	Input string `json:"input"` // the input_argument of this step's test it fills
}

// CampaignStep is one link in the chain: a curated test, its ATT&CK tactic
// label, the facts it needs (as input bindings) and the facts it produces.
type CampaignStep struct {
	TestGUID string        `json:"test_guid"`
	Tactic   string        `json:"tactic"`
	Needs    []FactBinding `json:"needs,omitempty"`
	Produces []FactSpec    `json:"produces,omitempty"`
}

// Campaign is a named, ordered chain, pinned in the reviewed catalog.
type Campaign struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Steps       []CampaignStep `json:"steps"`
}

// TestGUIDs is the chain's tests in order (duplicates kept: a step is a step).
func (c Campaign) TestGUIDs() []string {
	out := make([]string, 0, len(c.Steps))
	for _, s := range c.Steps {
		out = append(out, s.TestGUID)
	}
	return out
}

// CompileCampaign validates a campaign against the catalog: every step test
// exists and is a catalog test, every produce pattern compiles with exactly
// one capture group and a known type, and every needed fact is produced by an
// earlier step and bound to an input the step's test actually has. It is the
// gate the importer and the catalog loader run, so an invalid chain can never
// reach execution.
func CompileCampaign(c Campaign, lookup func(guid string) (Test, bool)) error {
	if c.ID == "" || c.Name == "" {
		return fmt.Errorf("campaign %q: id and name are required", c.ID)
	}
	if len(c.Steps) < 2 {
		return fmt.Errorf("campaign %q: a chain needs at least two steps", c.ID)
	}
	produced := map[string]FactType{} // fact name -> type, as of the previous steps
	for i, step := range c.Steps {
		test, ok := lookup(step.TestGUID)
		if !ok {
			return fmt.Errorf("campaign %q step %d: test %s is not in the catalog", c.ID, i+1, step.TestGUID)
		}
		if test.Origin != OriginCatalog {
			return fmt.Errorf("campaign %q step %d: test %s is not a catalog test", c.ID, i+1, step.TestGUID)
		}
		if step.Tactic == "" {
			return fmt.Errorf("campaign %q step %d: a tactic label is required", c.ID, i+1)
		}
		for _, b := range step.Needs {
			ft, ok := produced[b.Fact]
			if !ok {
				return fmt.Errorf("campaign %q step %d: needs fact %q, which no earlier step produces", c.ID, i+1, b.Fact)
			}
			if _, ok := test.Inputs[b.Input]; !ok {
				return fmt.Errorf("campaign %q step %d: test %s has no input %q to bind fact %q to", c.ID, i+1, step.TestGUID, b.Input, b.Fact)
			}
			if !strings.Contains(test.Command+test.Cleanup, "#{"+b.Input+"}") {
				return fmt.Errorf("campaign %q step %d: input %q is never used in the command, so binding %q is dead", c.ID, i+1, b.Input, b.Fact)
			}
			_ = ft
		}
		for _, p := range step.Produces {
			if p.Name == "" {
				return fmt.Errorf("campaign %q step %d: a produced fact needs a name", c.ID, i+1)
			}
			if !ValidFactType(p.Type) {
				return fmt.Errorf("campaign %q step %d: fact %q has unknown type %q", c.ID, i+1, p.Name, p.Type)
			}
			re, err := regexp.Compile(p.Pattern)
			if err != nil {
				return fmt.Errorf("campaign %q step %d: fact %q pattern does not compile: %w", c.ID, i+1, p.Name, err)
			}
			if re.NumSubexp() != 1 {
				return fmt.Errorf("campaign %q step %d: fact %q pattern must have exactly one capture group, has %d", c.ID, i+1, p.Name, re.NumSubexp())
			}
			produced[p.Name] = p.Type
		}
	}
	return nil
}

// Fact is a typed value produced by a step and available to later steps.
type Fact struct {
	Name  string   `json:"name"`
	Type  FactType `json:"type"`
	Value string   `json:"value"`
}

// ExtractFact applies a fact spec's pattern to text (a step's combined
// output and evidence) and returns the captured, type-validated value. A
// value that does not match the type's strict pattern is rejected: the fact
// is not produced, which stops any later step that needs it.
func ExtractFact(spec FactSpec, text string) (Fact, bool) {
	re, err := regexp.Compile(spec.Pattern)
	if err != nil || re.NumSubexp() != 1 {
		return Fact{}, false
	}
	m := re.FindStringSubmatch(text)
	if m == nil {
		return Fact{}, false
	}
	v := strings.TrimSpace(m[1])
	if !ValidateFactValue(spec.Type, v) {
		return Fact{}, false
	}
	return Fact{Name: spec.Name, Type: spec.Type, Value: v}, true
}

// BuildStepTest clones a catalog test and fills its bound inputs from the
// facts map, re-validating each value against its fact type. It never changes
// anything else: the command, cleanup, executor, risk tier and origin are the
// catalog's. The bound values reach the command only through the test's own
// #{input} placeholders, so there is no way to inject free text (defence in
// depth over the importer's CompileCampaign check).
func BuildStepTest(base Test, needs []FactBinding, facts map[string]Fact) (Test, error) {
	clone := base
	clone.Inputs = make(map[string]Input, len(base.Inputs))
	for k, v := range base.Inputs {
		clone.Inputs[k] = v
	}
	for _, b := range needs {
		f, ok := facts[b.Fact]
		if !ok {
			return Test{}, fmt.Errorf("step needs fact %q, which was not produced", b.Fact)
		}
		if !ValidateFactValue(f.Type, f.Value) {
			return Test{}, fmt.Errorf("fact %q value %q is not a valid %s", b.Fact, f.Value, f.Type)
		}
		in, ok := clone.Inputs[b.Input]
		if !ok {
			return Test{}, fmt.Errorf("test %s has no input %q", base.GUID, b.Input)
		}
		in.Default = f.Value
		clone.Inputs[b.Input] = in
	}
	return clone, nil
}
