package sigma

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// search is one named detection item: alternatives (a list of maps), each
// a set of field conditions that must all hold.
type search struct {
	groups [][]*fieldMatch
}

type fieldMatch struct {
	field  string
	all    bool // every value must match (|all), not any
	values []matcher
	exists *bool // |exists: field presence only
}

// matcher tests one field value. present is false when the event has no
// such field.
type matcher interface {
	match(p *Prepared, field string) bool
	null() bool
}

// Prepared is an event with its lower-cased values cached, so many rules
// can be evaluated against it without lower-casing the same value again.
type Prepared struct {
	raw   Event
	lower map[string]string
}

// Prepare readies an event for matching.
func Prepare(ev Event) *Prepared { return &Prepared{raw: ev, lower: map[string]string{}} }

func (p *Prepared) get(field string, cased bool) (string, bool) {
	v, ok := p.raw[field]
	if !ok || cased {
		return v, ok
	}
	l, done := p.lower[field]
	if !done {
		l = strings.ToLower(v)
		p.lower[field] = l
	}
	return l, true
}

// MatchPrepared is Match for an already prepared event.
func (r *Rule) MatchPrepared(p *Prepared) bool { return r.condition.eval(r.searches, p) }

func (s *search) eval(p *Prepared) bool {
	for _, g := range s.groups {
		ok := true
		for _, m := range g {
			if !m.eval(p) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (m *fieldMatch) eval(p *Prepared) bool {
	if m.exists != nil {
		_, ok := p.raw[m.field]
		return ok == *m.exists
	}
	if m.all {
		for _, v := range m.values {
			if !v.match(p, m.field) {
				return false
			}
		}
		return true
	}
	for _, v := range m.values {
		if v.match(p, m.field) {
			return true
		}
	}
	return false
}

// possible: can this search match an event that has only these fields?
func (s *search) possible(available map[string]bool) bool {
	for _, g := range s.groups {
		ok := true
		for _, m := range g {
			if !m.possible(available) {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (m *fieldMatch) possible(available map[string]bool) bool {
	if available[m.field] {
		return true
	}
	if m.exists != nil {
		return !*m.exists
	}
	// A missing field still satisfies "is null".
	for _, v := range m.values {
		if v.null() {
			if !m.all || len(m.values) == 1 {
				return true
			}
		}
	}
	return false
}

// readSearch turns one detection item into alternatives of field specs.
func readSearch(n *yaml.Node) ([][]FieldSpec, error) {
	var groups [][]FieldSpec
	switch n.Kind {
	case yaml.MappingNode:
		g, err := readGroup(n)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	case yaml.SequenceNode:
		for _, item := range n.Content {
			switch item.Kind {
			case yaml.MappingNode:
				g, err := readGroup(item)
				if err != nil {
					return nil, err
				}
				groups = append(groups, g)
			case yaml.ScalarNode:
				return nil, unsupported("keyword search (values not tied to a field)")
			default:
				return nil, errors.New("sigma: unexpected list item in a detection")
			}
		}
		if len(groups) == 0 {
			return nil, errors.New("sigma: empty detection list")
		}
	case yaml.ScalarNode:
		return nil, unsupported("keyword search (values not tied to a field)")
	default:
		return nil, errors.New("sigma: unexpected detection value")
	}
	return groups, nil
}

func readGroup(n *yaml.Node) ([]FieldSpec, error) {
	var g []FieldSpec
	for i := 0; i+1 < len(n.Content); i += 2 {
		parts := strings.Split(n.Content[i].Value, "|")
		fs := FieldSpec{Field: parts[0], Modifiers: parts[1:]}
		if len(fs.Modifiers) == 0 {
			fs.Modifiers = nil
		}
		val := n.Content[i+1]
		var scalars []*yaml.Node
		switch val.Kind {
		case yaml.ScalarNode:
			scalars = []*yaml.Node{val}
		case yaml.SequenceNode:
			for _, c := range val.Content {
				if c.Kind != yaml.ScalarNode {
					return nil, errors.New("sigma: a field's value list holds a non-scalar")
				}
				scalars = append(scalars, c)
			}
		default:
			return nil, fmt.Errorf("sigma: field %q has a nested value", fs.Field)
		}
		for _, s := range scalars {
			if s.Tag == "!!null" {
				fs.Values = append(fs.Values, nil)
				continue
			}
			v := s.Value
			fs.Values = append(fs.Values, &v)
		}
		g = append(g, fs)
	}
	if len(g) == 0 {
		return nil, errors.New("sigma: empty detection map")
	}
	return g, nil
}

func compileSearch(groups [][]FieldSpec) (*search, error) {
	if len(groups) == 0 {
		return nil, errors.New("sigma: empty detection")
	}
	s := &search{}
	for _, g := range groups {
		if len(g) == 0 {
			return nil, errors.New("sigma: empty detection map")
		}
		var fms []*fieldMatch
		for _, fs := range g {
			fm, err := compileField(fs)
			if err != nil {
				return nil, err
			}
			fms = append(fms, fm)
		}
		s.groups = append(s.groups, fms)
	}
	return s, nil
}

type mods struct {
	kind             string // "" (equals), contains, startswith, endswith, re
	all, cased, wind bool
	exists           bool
	reI, reM, reS    bool
}

func parseMods(list []string) (mods, error) {
	var m mods
	setKind := func(k string) error {
		if m.kind != "" {
			return unsupported("modifiers %q and %q together", m.kind, k)
		}
		m.kind = k
		return nil
	}
	for _, x := range list {
		var err error
		switch x {
		case "contains", "startswith", "endswith", "re":
			err = setKind(x)
		case "all":
			m.all = true
		case "cased":
			m.cased = true
		case "windash":
			m.wind = true
		case "exists":
			m.exists = true
		case "i":
			m.reI = true
		case "m":
			m.reM = true
		case "s":
			m.reS = true
		default:
			return m, unsupported("modifier %q", x)
		}
		if err != nil {
			return m, err
		}
	}
	if (m.reI || m.reM || m.reS) && m.kind != "re" {
		return m, unsupported("regular-expression flags without |re")
	}
	if m.kind == "re" && (m.wind || m.cased) {
		return m, unsupported("|re with |windash or |cased")
	}
	if m.exists && (m.kind != "" || m.all || m.wind || m.cased) {
		return m, unsupported("|exists with other modifiers")
	}
	return m, nil
}

func compileField(fs FieldSpec) (*fieldMatch, error) {
	if fs.Field == "" {
		return nil, unsupported("a modifier without a field name (keyword search)")
	}
	md, err := parseMods(fs.Modifiers)
	if err != nil {
		return nil, err
	}
	if len(fs.Values) == 0 {
		return nil, errors.New("sigma: empty value list")
	}
	fm := &fieldMatch{field: fs.Field, all: md.all}
	if md.exists {
		if len(fs.Values) != 1 || fs.Values[0] == nil || (*fs.Values[0] != "true" && *fs.Values[0] != "false") {
			return nil, errors.New("sigma: |exists needs true or false")
		}
		b := *fs.Values[0] == "true"
		fm.exists = &b
		return fm, nil
	}
	for _, v := range fs.Values {
		mt, err := compileValue(v, md)
		if err != nil {
			return nil, err
		}
		fm.values = append(fm.values, mt)
	}
	return fm, nil
}

// nullMatcher: the field is absent or empty.
type nullMatcher struct{}

func (nullMatcher) match(p *Prepared, field string) bool {
	v, ok := p.raw[field]
	return !ok || v == ""
}
func (nullMatcher) null() bool { return true }

// plainMatcher compares without wildcards: the common, fast case.
type plainMatcher struct {
	kind  string
	s     string // lower-cased unless cased
	cased bool
}

func (m plainMatcher) match(p *Prepared, field string) bool {
	v, ok := p.get(field, m.cased)
	if !ok {
		return false
	}
	switch m.kind {
	case "contains":
		return strings.Contains(v, m.s)
	case "startswith":
		return strings.HasPrefix(v, m.s)
	case "endswith":
		return strings.HasSuffix(v, m.s)
	}
	return v == m.s
}
func (plainMatcher) null() bool { return false }

// regexMatcher: a compiled pattern (wildcards, windash or |re). Go's RE2
// engine runs in time linear in the input, so a rule can't cause runaway
// backtracking on a long script block.
type regexMatcher struct{ re *regexp.Regexp }

func (m regexMatcher) match(p *Prepared, field string) bool {
	v, ok := p.raw[field]
	return ok && m.re.MatchString(v)
}
func (regexMatcher) null() bool { return false }

const windashClass = `[-/\x{2013}\x{2014}\x{2015}]`

func isWord(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}

// piece is one element of a Sigma string: a literal rune or a wildcard.
type piece struct {
	r        rune
	wildcard bool
}

// pieces splits a Sigma string into literals and wildcards. A backslash
// escapes *, ? and itself; before anything else it is a literal backslash.
func pieces(s string) []piece {
	rs := []rune(s)
	var out []piece
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c == '\\' && i+1 < len(rs) && (rs[i+1] == '*' || rs[i+1] == '?' || rs[i+1] == '\\') {
			out = append(out, piece{r: rs[i+1]})
			i++
			continue
		}
		out = append(out, piece{r: c, wildcard: c == '*' || c == '?'})
	}
	return out
}

func compileValue(val *string, md mods) (matcher, error) {
	if val == nil {
		if md.kind != "" || md.all || md.wind {
			return nil, unsupported("null with a modifier")
		}
		return nullMatcher{}, nil
	}
	v := *val
	if md.kind == "re" {
		flags := ""
		if md.reI {
			flags += "i"
		}
		if md.reM {
			flags += "m"
		}
		if md.reS {
			flags += "s"
		}
		expr := v
		if flags != "" {
			expr = "(?" + flags + ")" + v
		}
		re, err := regexp.Compile(expr)
		if err != nil {
			return nil, unsupported("regular expression Go can't compile: %v", err)
		}
		return regexMatcher{re}, nil
	}
	ps := pieces(v)
	hasWild := false
	for _, p := range ps {
		if p.wildcard {
			hasWild = true
		}
	}
	hasDash := false
	if md.wind {
		hasDash = windashAt(ps) != nil
	}
	if !hasWild && !hasDash {
		var b strings.Builder
		for _, p := range ps {
			b.WriteRune(p.r)
		}
		s := b.String()
		if !md.cased {
			s = strings.ToLower(s)
		}
		return plainMatcher{kind: md.kind, s: s, cased: md.cased}, nil
	}
	dash := map[int]bool{}
	if md.wind {
		for _, i := range windashAt(ps) {
			dash[i] = true
		}
	}
	var b strings.Builder
	b.WriteString("(?s")
	if !md.cased {
		b.WriteString("i")
	}
	b.WriteString(")")
	if md.kind == "" || md.kind == "startswith" {
		b.WriteString(`\A`)
	}
	for i, p := range ps {
		switch {
		case p.wildcard && p.r == '*':
			b.WriteString(".*")
		case p.wildcard:
			b.WriteString(".")
		case dash[i]:
			b.WriteString(windashClass)
		default:
			b.WriteString(regexp.QuoteMeta(string(p.r)))
		}
	}
	if md.kind == "" || md.kind == "endswith" {
		b.WriteString(`\z`)
	}
	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, fmt.Errorf("sigma: value %q: %w", v, err)
	}
	return regexMatcher{re}, nil
}

// windashAt finds the dashes and slashes that windash expands: a '-' or
// '/' that starts a word-like token (not preceded by a word character,
// followed by one), as pySigma's windash modifier does.
func windashAt(ps []piece) []int {
	var at []int
	for i, p := range ps {
		if p.wildcard || (p.r != '-' && p.r != '/') {
			continue
		}
		prevWord := i > 0 && !ps[i-1].wildcard && isWord(ps[i-1].r)
		nextWord := i+1 < len(ps) && !ps[i+1].wildcard && isWord(ps[i+1].r)
		if !prevWord && nextWord {
			at = append(at, i)
		}
	}
	return at
}
