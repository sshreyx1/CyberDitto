package copilot

import (
	"strings"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/copilot"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestFmtScore(t *testing.T) {
	for in, want := range map[float64]string{70.09: "70.1", 85: "85", 100: "100", 0: "0", 66.666: "66.7", 99.96: "100"} {
		if got := fmtScore(in); got != want {
			t.Errorf("fmtScore(%v) = %q, want %q", in, got, want)
		}
	}
}

func TestReadableObserved(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{map[string]any{"rule": "not configured"}, "rule not configured"},
		{map[string]any{"enabled": false, "mode": 0}, "enabled: no, mode: 0"},
		{map[string]any{"off_for": []string{"Public", "Private"}}, "off for: Public, Private"},
		{"plain", "plain"},
		{nil, ""},
	}
	for _, c := range cases {
		if got := readable(c.in); got != c.want {
			t.Errorf("readable(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestComposeLeadsWithSummaryAndCitesEveryItem(t *testing.T) {
	ev := []copilot.Evidence{
		{ID: "E1", Title: "Assessment 1", Detail: "score 70.1/100"},
		{ID: "E2", Title: "CD-ASR-001 Defender blocks credential theft", Detail: "fail"},
		{ID: "E3", Title: "Uncarded", Detail: "plain"},
	}
	cards := map[string]card{
		"E1": {Lead: true, Heading: "Score 70.1/100", Summary: "· 13 failing, 22 passing", Meta: []string{"twin abc"}},
		"E2": {Heading: "Defender blocks credential theft", Tag: "medium", Why: "Nothing stops LSASS reads.", Meta: []string{"CD-ASR-001", "ATT&CK T1003.001"}},
	}
	got := compose("posture_summary", ev, cards, "")
	want := "**Score 70.1/100** · 13 failing, 22 passing [E1]\ntwin abc\n\n" +
		"### Failing controls, most severe first\n" +
		"- **Defender blocks credential theft** `medium` [E2]\n  Nothing stops LSASS reads.\n  CD-ASR-001 · ATT&CK T1003.001\n" +
		"- Uncarded: plain [E3]"
	if got != want {
		t.Fatalf("compose =\n%s\nwant\n%s", got, want)
	}
	if _, check := copilot.ValidateCitations(got, ev); len(check.Valid) != 3 || len(check.Invalid) != 0 {
		t.Fatalf("citations = %+v", check)
	}
	// Intents without a layout keep the domain template.
	if got := compose("twin_status", ev, cards, ""); got != copilot.Template("twin_status", ev, "") {
		t.Fatalf("twin_status not templated: %q", got)
	}
}

// TestEval_RewriteThatDropsCitationsGetsThemBack: the model keeps one
// citation and drops the rest; the rest are listed after its answer.
func TestEval_RewriteThatDropsCitationsGetsThemBack(t *testing.T) {
	h := newHarness(t, Config{}, true)
	h.llm.Reply = func(ports.ChatRequest) string { return "Your posture needs work [E1]." }
	done, _ := h.ask(t, h.thread(t), "summarise my posture", copilot.PageContext{})
	m := done.Message
	if m.Meta.Narrator != "llm" || len(m.Evidence) < 2 {
		t.Fatalf("narrator %q, %d evidence", m.Meta.Narrator, len(m.Evidence))
	}
	if !strings.HasPrefix(m.Content, "Your posture needs work [E1].") || !strings.Contains(m.Content, "Also from your records:") {
		t.Fatalf("content = %q", m.Content)
	}
	for _, e := range m.Evidence {
		if !strings.Contains(m.Content, "["+e.ID+"]") {
			t.Errorf("%s dropped from %q", e.ID, m.Content)
		}
	}
	if !m.Meta.AppendedEvidence {
		t.Error("restored citations not recorded")
	}
}
