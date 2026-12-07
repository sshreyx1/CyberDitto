package copilot

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Pseudonymiser replaces identifying names (hostnames, local user names,
// asset names) with stable placeholders before anything is put in front of
// a language model (docs/MASTER_PLAN.md §6.5), and maps them back in the
// answer shown to the user. The mapping lives only for one turn, in memory.
type Pseudonymiser struct {
	forward map[string]string // lower(real) -> placeholder
	real    map[string]string // placeholder -> real (original casing)
	counts  map[string]int
}

// NewPseudonymiser returns an empty mapping.
func NewPseudonymiser() *Pseudonymiser {
	return &Pseudonymiser{forward: map[string]string{}, real: map[string]string{}, counts: map[string]int{}}
}

// builtinAccounts are Windows' own account names: not identifying, and
// useful for the model to see (e.g. "the built-in Guest account").
var builtinAccounts = map[string]bool{
	"administrator": true, "guest": true, "defaultaccount": true,
	"wdagutilityaccount": true, "defaultuser0": true,
}

// minNameLen: shorter "names" would replace fragments of ordinary words.
const minNameLen = 3

// AddHost registers a hostname.
func (p *Pseudonymiser) AddHost(name string) { p.add("HOST", name) }

// AddUser registers a local account name (built-in names are skipped).
func (p *Pseudonymiser) AddUser(name string) {
	if builtinAccounts[strings.ToLower(strings.TrimSpace(name))] {
		return
	}
	p.add("USER", name)
}

// AddAsset registers an asset's display name.
func (p *Pseudonymiser) AddAsset(name string) { p.add("ASSET", name) }

func (p *Pseudonymiser) add(kind, name string) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) < minNameLen {
		return
	}
	// Already a placeholder (the collector's --pseudonymise output uses
	// the same HOST-/USER- style): nothing to hide.
	if isPlaceholder(name) {
		return
	}
	key := strings.ToLower(name)
	if _, ok := p.forward[key]; ok {
		return
	}
	p.counts[kind]++
	ph := fmt.Sprintf("%s-%d", kind, p.counts[kind])
	p.forward[key] = ph
	p.real[ph] = name
}

func isPlaceholder(s string) bool {
	for _, prefix := range []string{"HOST-", "USER-", "ASSET-"} {
		if strings.HasPrefix(s, prefix) {
			return true
		}
	}
	return false
}

// Apply replaces every registered name in s (case-insensitive, whole
// words only, longest names first so "web-01-prod" wins over "web-01").
func (p *Pseudonymiser) Apply(s string) string {
	keys := make([]string, 0, len(p.forward))
	for k := range p.forward {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	for _, k := range keys {
		s = replaceWord(s, k, p.forward[k])
	}
	return s
}

// Reverse maps placeholders back to the real names.
func (p *Pseudonymiser) Reverse(s string) string {
	phs := make([]string, 0, len(p.real))
	for ph := range p.real {
		phs = append(phs, ph)
	}
	// Longest first so HOST-12 is restored before HOST-1.
	sort.Slice(phs, func(i, j int) bool {
		if len(phs[i]) != len(phs[j]) {
			return len(phs[i]) > len(phs[j])
		}
		return phs[i] < phs[j]
	})
	for _, ph := range phs {
		s = replaceWord(s, strings.ToLower(ph), p.real[ph])
	}
	return s
}

// Names returns the registered real names (for leak tests).
func (p *Pseudonymiser) Names() []string {
	out := make([]string, 0, len(p.real))
	for _, n := range p.real {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// replaceWord replaces case-insensitive whole-word occurrences of lowerKey.
func replaceWord(s, lowerKey, repl string) string {
	lower := strings.ToLower(s)
	if len(lower) != len(s) { // non-ASCII case folding changed lengths; fall back to exact matching
		return replaceExact(s, lowerKey, repl)
	}
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(lower[i:], lowerKey)
		if j < 0 {
			b.WriteString(s[i:])
			return b.String()
		}
		start, end := i+j, i+j+len(lowerKey)
		if boundary(s, start-1) && boundary(s, end) {
			b.WriteString(s[i:start])
			b.WriteString(repl)
		} else {
			b.WriteString(s[i:end])
		}
		i = end
	}
}

func replaceExact(s, key, repl string) string {
	return strings.ReplaceAll(s, key, repl)
}

func boundary(s string, i int) bool {
	if i < 0 || i >= len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_')
}
