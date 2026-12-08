package fidelity

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

func load(t *testing.T, name string) asset.Document {
	t.Helper()
	raw, err := os.ReadFile("../compliance/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := asset.ParseDocument(raw)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// simulate applies a plan to a document the way the agent would change the
// real registry/firewall/Defender, then returns the "re-collected" document.
func simulate(t *testing.T, doc asset.Document, plan []protocol.Setting) asset.Document {
	t.Helper()
	out := asset.Document{SchemaVersion: doc.SchemaVersion, Hostname: doc.Hostname, CollectedAt: time.Now(), Fields: map[string]asset.Field{}}
	for k, v := range doc.Fields {
		out.Fields[k] = v
	}
	set := func(cat string, mutate func(raw json.RawMessage) any) {
		f := out.Fields[cat]
		f.Value, _ = json.Marshal(mutate(f.Value))
		out.Fields[cat] = f
	}
	for _, s := range plan {
		switch s.Op {
		case "registry_set", "registry_delete":
			for _, cat := range registryCategories {
				var m map[string]registryValues
				if json.Unmarshal(out.Fields[cat].Value, &m) != nil {
					continue
				}
				if _, ok := m[s.Path]; !ok {
					continue
				}
				set(cat, func(json.RawMessage) any {
					rv := m[s.Path]
					rv.Present = true
					if rv.Values == nil {
						rv.Values = map[string]string{}
					}
					if s.Op == "registry_set" {
						rv.Values[s.Name] = s.Value
					} else {
						delete(rv.Values, s.Name)
					}
					m[s.Path] = rv
					return m
				})
			}
		case "firewall_profile":
			set("firewall.profiles", func(raw json.RawMessage) any {
				var ps []firewallProfile
				_ = json.Unmarshal(raw, &ps)
				found := false
				for i := range ps {
					if ps[i].Name == s.Profile {
						found = true
						applyFW(&ps[i], s)
					}
				}
				if !found {
					p := firewallProfile{Name: s.Profile}
					applyFW(&p, s)
					ps = append(ps, p)
				}
				return ps
			})
		case "defender_set":
			field := map[string]string{"DisableRealtimeMonitoring": "RealTimeProtectionEnabled", "DisableIOAVProtection": "IoavProtectionEnabled", "DisableIntrusionPreventionSystem": "NISEnabled"}[s.Name]
			if field == "" {
				continue
			}
			set("defender.status", func(raw json.RawMessage) any {
				var m map[string]any
				_ = json.Unmarshal(raw, &m)
				m[field] = s.Value == "false"
				return m
			})
		case "defender_pref":
			set("defender.status", func(raw json.RawMessage) any {
				var m map[string]any
				_ = json.Unmarshal(raw, &m)
				m[s.Name] = s.Value == "true"
				return m
			})
		}
	}
	return out
}

func applyFW(p *firewallProfile, s protocol.Setting) {
	if s.Enabled != nil {
		p.Enabled = map[bool]int{true: 1, false: 0}[*s.Enabled]
	}
	acts := map[string]int{"Allow": 2, "Block": 4, "NotConfigured": 0}
	if s.DefaultInbound != "" {
		p.DefaultInboundAction = acts[s.DefaultInbound]
	}
	if s.DefaultOutbound != "" {
		p.DefaultOutboundAction = acts[s.DefaultOutbound]
	}
}

func TestPlanIsSignableAndConverges(t *testing.T) {
	source, baseline := load(t, "weak.json"), load(t, "hardened.json")
	plan := Plan(source, baseline)
	if len(plan) == 0 {
		t.Fatal("expected changes between a weak source and a hardened baseline")
	}
	// Every setting the plan contains must pass the agent's own validation.
	if err := (protocol.ApplyConfig{Settings: plan}).Validate(); err != nil {
		t.Fatalf("plan would be refused by the protocol: %v", err)
	}
	after := simulate(t, baseline, plan)
	r := Measure(source, after)
	extended := map[string]bool{}
	for _, f := range facets() {
		extended[f.cat] = true
	}
	for _, it := range r.Items {
		replicated := false
		for _, c := range ReplicatedCategories() {
			if it.Category == c && !extended[c] {
				replicated = true // the extended facets converge in TestFacetsConverge
			}
		}
		if replicated && it.Status == Mismatch {
			t.Errorf("replicated setting still differs after the plan: %+v", it)
		}
	}
	again := Plan(source, after)
	again = again[:len(again)-len(planExtended(source, after))]
	if len(again) != 0 {
		t.Errorf("plan is not idempotent; second pass still wants %d changes: %+v", len(again), again)
	}
}

func TestMeasure(t *testing.T) {
	weak, hardened := load(t, "weak.json"), load(t, "hardened.json")
	same := Measure(weak, weak)
	if same.Score == nil || *same.Score != 100 {
		t.Fatalf("identical snapshots: score %v", same.Score)
	}
	diff := Measure(weak, hardened)
	if diff.Score == nil || *diff.Score >= 100 || diff.Compared == 0 {
		t.Fatalf("different snapshots: %+v", diff)
	}
	if len(diff.Gaps) == 0 {
		t.Fatal("known gaps must be listed for collected but non-replicated categories")
	}
}

func TestMeasureUnknownIsNotScored(t *testing.T) {
	weak := load(t, "weak.json")
	broken := asset.Document{SchemaVersion: "1", CollectedAt: time.Now(), Fields: map[string]asset.Field{}}
	for k, f := range weak.Fields {
		broken.Fields[k] = asset.Field{Source: f.Source, CollectedAt: f.CollectedAt, Error: "access denied"}
	}
	r := Measure(weak, broken)
	if r.Score != nil || r.Compared != 0 {
		t.Fatalf("a twin snapshot with nothing readable must have no score, got %+v", r)
	}
	for _, it := range r.Items {
		if it.Status != Unknown {
			t.Fatalf("item should be unknown: %+v", it)
		}
	}
}

func TestPlanSkipsUnknownCategories(t *testing.T) {
	weak := load(t, "weak.json")
	empty := asset.Document{SchemaVersion: "1", CollectedAt: time.Now(), Fields: map[string]asset.Field{}}
	for _, s := range Plan(weak, empty) {
		if strings.HasPrefix(s.Op, "registry") {
			t.Fatalf("registry change planned without a baseline to diff against: %+v", s)
		}
	}
}
