package fidelity

import "testing"

// A registry-read AppLocker policy has rules but no XML: unknown, never
// "0 rules". "No policy configured" is a real reading.
func TestAppLockerWithoutXML(t *testing.T) {
	d := doc(t, map[string]string{"applocker.policy": `{"configured":true,"xml":"","rule_collections":1,"rules":3,"source":"registry","service":"Running"}`})
	if _, ok := readAppLocker(d); ok {
		t.Fatal("rules without XML must be unknown")
	}
	d = doc(t, map[string]string{"applocker.policy": `{"configured":false,"xml":"","rule_collections":0,"rules":0,"source":"registry","service":"Stopped"}`})
	got, ok := readAppLocker(d)
	if !ok || got["policy"].value != "0 rules" {
		t.Fatalf("no policy = %+v %v, want 0 rules", got, ok)
	}
}
