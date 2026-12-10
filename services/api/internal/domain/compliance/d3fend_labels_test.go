package compliance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// The console labels each control's fix with the D3FEND technique(s) it
// implements, from a pinned file built by scripts/attack-data/extract_d3fend.py
// (docs/adr/0024-pinned-attack-and-d3fend-data.md). The file copies each
// control's ATT&CK links, so a control added or relinked here without
// re-running the script would show a stale or missing label. This test
// keeps the two in step.
func TestD3FENDLabelsCoverEveryControl(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "..", "apps", "web", "lib", "data", "d3fend.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("console data not in this checkout: %v", err)
	}
	var data struct {
		Version    string `json:"d3fend_version"`
		Techniques map[string]struct {
			Name string `json:"name"`
		} `json:"techniques"`
		Controls map[string]struct {
			D3FEND   []string            `json:"d3fend"`
			Attack   []string            `json:"attack"`
			Counters map[string][]string `json:"counters"`
		} `json:"controls"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	if data.Version == "" {
		t.Fatal("no D3FEND version recorded")
	}
	seen := map[string]bool{}
	for _, c := range Catalog() {
		seen[c.ID] = true
		got, ok := data.Controls[c.ID]
		if !ok {
			t.Errorf("%s has no D3FEND label: re-run scripts/attack-data/extract_d3fend.py", c.ID)
			continue
		}
		if len(got.D3FEND) == 0 {
			t.Errorf("%s: empty D3FEND list", c.ID)
		}
		if !slices.Equal(got.Attack, c.Techniques) {
			t.Errorf("%s: ATT&CK links %v in the D3FEND file, %v in the catalog: re-run the script", c.ID, got.Attack, c.Techniques)
		}
		for _, id := range got.D3FEND {
			if _, ok := data.Techniques[id]; !ok {
				t.Errorf("%s: %s has no name in the file", c.ID, id)
			}
		}
		for tech, ids := range got.Counters {
			if !slices.Contains(c.Techniques, tech) {
				t.Errorf("%s: counters %s, which the control is not linked to", c.ID, tech)
			}
			for _, id := range ids {
				if !slices.Contains(got.D3FEND, id) {
					t.Errorf("%s: counter %s is not one of its labels", c.ID, id)
				}
			}
		}
	}
	for id := range data.Controls {
		if !seen[id] {
			t.Errorf("%s is labelled but not in the catalog", id)
		}
	}
}
