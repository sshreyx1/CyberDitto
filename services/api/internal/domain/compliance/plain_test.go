package compliance

import "testing"

func TestEveryControlHasPlainLanguage(t *testing.T) {
	for _, c := range Catalog() {
		p, ok := PlainLanguage(c.ID)
		if !ok || p.Problem == "" || p.Risk == "" {
			t.Errorf("%s has no plain-language problem and risk", c.ID)
		}
	}
	if len(plain) != len(Catalog()) {
		t.Errorf("plain has %d entries, catalog has %d controls", len(plain), len(Catalog()))
	}
}
