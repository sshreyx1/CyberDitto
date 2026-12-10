package sigma

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// node is a parsed condition expression.
type node interface {
	eval(s map[string]*search, p *Prepared) bool
	possible(s map[string]*search, available map[string]bool) bool
}

type identNode struct{ name string }
type notNode struct{ x node }
type andNode struct{ a, b node }
type orNode struct{ a, b node }

// ofNode is "1 of x*" (any) or "all of x*"; names are resolved at parse
// time.
type ofNode struct {
	all   bool
	names []string
}

func (n identNode) eval(s map[string]*search, p *Prepared) bool { return s[n.name].eval(p) }
func (n notNode) eval(s map[string]*search, p *Prepared) bool   { return !n.x.eval(s, p) }
func (n andNode) eval(s map[string]*search, p *Prepared) bool {
	return n.a.eval(s, p) && n.b.eval(s, p)
}
func (n orNode) eval(s map[string]*search, p *Prepared) bool { return n.a.eval(s, p) || n.b.eval(s, p) }
func (n ofNode) eval(s map[string]*search, p *Prepared) bool {
	for _, name := range n.names {
		m := s[name].eval(p)
		if n.all && !m {
			return false
		}
		if !n.all && m {
			return true
		}
	}
	return n.all
}

func (n identNode) possible(s map[string]*search, a map[string]bool) bool {
	return s[n.name].possible(a)
}

// A negation can always come out true (on an event where the negated part
// doesn't match), so it never makes a rule impossible.
func (n notNode) possible(map[string]*search, map[string]bool) bool { return true }
func (n andNode) possible(s map[string]*search, a map[string]bool) bool {
	return n.a.possible(s, a) && n.b.possible(s, a)
}
func (n orNode) possible(s map[string]*search, a map[string]bool) bool {
	return n.a.possible(s, a) || n.b.possible(s, a)
}
func (n ofNode) possible(s map[string]*search, a map[string]bool) bool {
	for _, name := range n.names {
		m := s[name].possible(a)
		if n.all && !m {
			return false
		}
		if !n.all && m {
			return true
		}
	}
	return n.all
}

func tokenize(c string) ([]string, error) {
	var toks []string
	i := 0
	for i < len(c) {
		ch := c[i]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r':
			i++
		case ch == '(' || ch == ')':
			toks = append(toks, string(ch))
			i++
		case ch == '|':
			return nil, unsupported("aggregation in the condition")
		default:
			j := i
			for j < len(c) && !strings.ContainsRune(" \t\r\n()|", rune(c[j])) {
				j++
			}
			toks = append(toks, c[i:j])
			i = j
		}
	}
	return toks, nil
}

type condParser struct {
	toks     []string
	pos      int
	searches map[string]*search
}

func parseCondition(c string, searches map[string]*search) (node, error) {
	toks, err := tokenize(c)
	if err != nil {
		return nil, err
	}
	if len(toks) == 0 {
		return nil, fmt.Errorf("sigma: empty condition")
	}
	p := &condParser{toks: toks, searches: searches}
	n, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.toks) {
		return nil, fmt.Errorf("sigma: condition %q: unexpected %q", c, p.toks[p.pos])
	}
	return n, nil
}

func (p *condParser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

func (p *condParser) next() string {
	t := p.peek()
	p.pos++
	return t
}

// Precedence, lowest first: or, and, not.
func (p *condParser) or() (node, error) {
	l, err := p.and()
	if err != nil {
		return nil, err
	}
	for strings.EqualFold(p.peek(), "or") {
		p.next()
		r, err := p.and()
		if err != nil {
			return nil, err
		}
		l = orNode{l, r}
	}
	return l, nil
}

func (p *condParser) and() (node, error) {
	l, err := p.not()
	if err != nil {
		return nil, err
	}
	for strings.EqualFold(p.peek(), "and") {
		p.next()
		r, err := p.not()
		if err != nil {
			return nil, err
		}
		l = andNode{l, r}
	}
	return l, nil
}

func (p *condParser) not() (node, error) {
	if strings.EqualFold(p.peek(), "not") {
		p.next()
		x, err := p.not()
		if err != nil {
			return nil, err
		}
		return notNode{x}, nil
	}
	return p.primary()
}

func (p *condParser) primary() (node, error) {
	t := p.next()
	switch {
	case t == "":
		return nil, fmt.Errorf("sigma: condition ends early")
	case t == "(":
		n, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.next() != ")" {
			return nil, fmt.Errorf("sigma: unbalanced parentheses in condition")
		}
		return n, nil
	case t == ")":
		return nil, fmt.Errorf("sigma: unexpected ) in condition")
	case t == "1" || strings.EqualFold(t, "all"):
		if !strings.EqualFold(p.next(), "of") {
			return nil, fmt.Errorf("sigma: expected \"of\" after %q", t)
		}
		target := p.next()
		if target == "" || target == "(" || target == ")" {
			return nil, fmt.Errorf("sigma: \"%s of\" needs a target", t)
		}
		names := p.resolve(target)
		if len(names) == 0 {
			return nil, fmt.Errorf("sigma: %q matches no detection", target)
		}
		return ofNode{all: strings.EqualFold(t, "all"), names: names}, nil
	case isCount(t):
		return nil, unsupported("\"%s of\" (only 1 of and all of are supported)", t)
	case strings.EqualFold(t, "and") || strings.EqualFold(t, "or") || strings.EqualFold(t, "of"):
		return nil, fmt.Errorf("sigma: unexpected %q in condition", t)
	}
	if strings.ContainsAny(t, "*?") {
		return nil, fmt.Errorf("sigma: wildcard %q outside \"of\"", t)
	}
	if _, ok := p.searches[t]; !ok {
		return nil, fmt.Errorf("sigma: condition names %q, which is not defined", t)
	}
	return identNode{t}, nil
}

func isCount(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// resolve expands "them" (every detection not starting with "_") or a
// glob over the detection names.
func (p *condParser) resolve(target string) []string {
	var out []string
	for name := range p.searches {
		if target == "them" {
			if !strings.HasPrefix(name, "_") {
				out = append(out, name)
			}
			continue
		}
		if ok, _ := path.Match(target, name); ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}
