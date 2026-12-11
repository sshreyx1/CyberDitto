package emulation

import "testing"

func TestDeferredIsolationIsPendingAndDoesNotBlockStart(t *testing.T) {
	checks, ok := Preflight(PreflightInput{
		TwinState: "ready", IsolationDeferred: true, CatalogVerified: true,
		Tests:    []Test{{GUID: "g", TechniqueID: "T1082", Name: "n", Command: "whoami", RiskTier: TierBenign, Origin: OriginCatalog}},
		Approver: true, Acknowledged: true,
	})
	if !ok {
		t.Fatalf("a pending isolation check should not refuse the run: %+v", checks)
	}
	if !IsolationPending(checks) {
		t.Fatal("isolation check not pending")
	}
}

func TestDeferredIsolationDoesNotHideOtherFailures(t *testing.T) {
	_, ok := Preflight(PreflightInput{TwinState: "ready", IsolationDeferred: true, CatalogVerified: true, Approver: true, Acknowledged: false})
	if ok {
		t.Fatal("a missing acknowledgement must still refuse the run")
	}
}

func TestSettleIsolation(t *testing.T) {
	checks, _ := Preflight(PreflightInput{
		TwinState: "ready", IsolationDeferred: true, CatalogVerified: true,
		Tests:    []Test{{GUID: "g", TechniqueID: "T1082", Name: "n", Command: "whoami", RiskTier: TierBenign, Origin: OriginCatalog}},
		Approver: true, Acknowledged: true,
	})
	if got, ok := SettleIsolation(checks, IsolationReport{Verified: false, Detail: "reached 8.8.8.8"}); ok || IsolationPending(got) {
		t.Fatalf("failed isolation: ok=%v pending=%v", ok, IsolationPending(got))
	}
	got, ok := SettleIsolation(checks, IsolationReport{Verified: true, Detail: "sealed"})
	if !ok || IsolationPending(got) {
		t.Fatalf("passed isolation: ok=%v %+v", ok, got)
	}
	if !IsolationPending(checks) {
		t.Fatal("SettleIsolation modified its input")
	}
}
