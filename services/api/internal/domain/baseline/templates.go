package baseline

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
)

// ErrNoTemplates: the selection named no automated fix.
var ErrNoTemplates = errors.New("baseline: choose at least one CyberDitto fix")

// TemplateFix is one reviewed fix that can go into a baseline.
type TemplateFix struct {
	ControlID string `json:"control_id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Severity  string `json:"severity"`
	Summary   string `json:"summary"`
	Risk      string `json:"risk,omitempty"`
	Settings  int    `json:"settings"`
	Reboot    bool   `json:"reboot_required"`
}

// Preset is a named selection of fixes.
type Preset struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	ControlIDs  []string `json:"control_ids"`
}

// TemplateFixes lists every reviewed fix that has a twin form, ordered by
// severity then ID.
func TemplateFixes() []TemplateFix {
	controls := map[string]compliance.Control{}
	for _, c := range compliance.Catalog() {
		controls[c.ID] = c
	}
	var out []TemplateFix
	for id, tpl := range remediation.Templates() {
		n := len(tpl.TwinSettings())
		if n == 0 {
			continue
		}
		c := controls[id]
		out = append(out, TemplateFix{
			ControlID: id, Title: c.Title, Category: c.Category, Severity: string(c.Severity),
			Summary: tpl.Summary, Risk: tpl.Risk, Settings: n, Reboot: tpl.RebootRequired,
		})
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.Slice(out, func(i, j int) bool {
		if rank[out[i].Severity] != rank[out[j].Severity] {
			return rank[out[i].Severity] < rank[out[j].Severity]
		}
		return out[i].ControlID < out[j].ControlID
	})
	return out
}

// Presets are the ready-made selections offered first.
func Presets() []Preset {
	var all, high, logging, endpoint []string
	for _, f := range TemplateFixes() {
		all = append(all, f.ControlID)
		if f.Severity == "high" {
			high = append(high, f.ControlID)
		}
		if f.Category == "Logging" || strings.HasPrefix(f.ControlID, "CD-AUD-") || strings.HasPrefix(f.ControlID, "CD-LOG-") {
			logging = append(logging, f.ControlID)
		}
		if f.Category == "Endpoint protection" {
			endpoint = append(endpoint, f.ControlID)
		}
	}
	return []Preset{
		{ID: "high", Name: "All high-severity automated fixes", Description: "Every reviewed fix for a high-severity check.", ControlIDs: high},
		{ID: "logging", Name: "Logging and auditing", Description: "The fixes that make attacks leave a record: process creation auditing, command lines, script block logging.", ControlIDs: logging},
		{ID: "endpoint", Name: "Endpoint protection", Description: "Defender protections and attack surface reduction rules.", ControlIDs: endpoint},
		{ID: "all", Name: "Every automated fix", Description: "All of CyberDitto's reviewed fixes that can be applied in a twin.", ControlIDs: all},
	}
}

// FromTemplates builds a plan from a selection of reviewed fixes. Unknown
// IDs and fixes with no twin form are listed as not applied.
func FromTemplates(controlIDs []string) (Plan, string, error) {
	templates := remediation.Templates()
	ids := append([]string(nil), controlIDs...)
	sort.Strings(ids)
	ids = dedupe(ids)
	b := newBuilder(FormatTemplates, false)
	picked := 0
	for _, id := range ids {
		if len(id) > 40 {
			return Plan{}, "", fmt.Errorf("baseline: control id %q is too long", clip(id, 40))
		}
		tpl, ok := templates[id]
		settings := tpl.TwinSettings()
		switch {
		case !ok:
			b.skip(id, id, "CyberDitto has no automated fix for this check")
			continue
		case len(settings) == 0:
			b.skip(id, tpl.Summary, "this fix can't be applied in a twin; it stays a manual step")
			continue
		}
		picked++
		for _, s := range settings {
			b.admit(candidate{setting: s, label: describe(s), origin: id})
		}
	}
	if picked == 0 {
		return Plan{}, "", ErrNoTemplates
	}
	sum := sha256.Sum256([]byte("templates:" + strings.Join(ids, ",")))
	return b.finish(), hex.EncodeToString(sum[:]), nil
}
