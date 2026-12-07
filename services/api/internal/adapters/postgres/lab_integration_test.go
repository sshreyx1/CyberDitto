//go:build integration

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Real-lab data (migration 0006): measured fidelity reports and execution
// evidence round-trip and stay inside their workspace.
func TestLabEvidenceAndFidelityPersistAndAreIsolated(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)
	runs := NewRunRepo(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	a, _ := assets.CreateAsset(ctx, wsA.ID, "laptop")
	snap, _ := assets.CreateSnapshot(ctx, wsA.ID, a.ID, []byte(integrationDoc), "sha")
	user, _ := iamRepo.CreateUser(ctx, "lab-approver@example.com", "hash")
	tw, err := twins.Create(ctx, wsA.ID, snap.ID, "qemu")
	if err != nil {
		t.Fatal(err)
	}

	score := 87.5
	report := json.RawMessage(`{"score":87.5,"matched":7,"compared":8}`)
	got, err := twins.UpdateFidelity(ctx, wsA.ID, tw.ID, &score, report)
	if err != nil || got.FidelityScore == nil || *got.FidelityScore != 87.5 {
		t.Fatalf("UpdateFidelity = %+v, %v", got, err)
	}
	var back map[string]any
	if err := json.Unmarshal(got.FidelityReport, &back); err != nil || back["matched"] != float64(7) {
		t.Fatalf("report round-trip = %s, %v", got.FidelityReport, err)
	}
	if _, err := twins.UpdateFidelity(ctx, wsB.ID, tw.ID, &score, report); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("UpdateFidelity from workspace B = %v, want ErrNotFound", err)
	}

	run, err := runs.Create(ctx, emulation.Run{WorkspaceID: wsA.ID, TwinID: tw.ID, ScenarioID: "x", TestGUIDs: []string{"g1"},
		Status: emulation.RunRunning, CatalogSource: "atomic", CatalogCommit: "c", Provider: "qemu", AuthorisedBy: user.ID})
	if err != nil {
		t.Fatal(err)
	}
	ev := json.RawMessage(`{"exit_code":0,"rule":"missed"}`)
	now := time.Now()
	if err := runs.AddExecution(ctx, wsA.ID, run.ID, emulation.Execution{TestGUID: "g1", TechniqueID: "T1082", TestName: "n",
		RiskTier: emulation.TierBenign, Outcome: emulation.OutcomeMissed, Detail: "missed", Evidence: ev, StartedAt: now, FinishedAt: now}); err != nil {
		t.Fatal(err)
	}
	stored, err := runs.Get(ctx, wsA.ID, run.ID)
	if err != nil || len(stored.Executions) != 1 {
		t.Fatalf("Get = %+v, %v", stored, err)
	}
	var e map[string]any
	if err := json.Unmarshal(stored.Executions[0].Evidence, &e); err != nil || e["rule"] != "missed" {
		t.Fatalf("evidence round-trip = %s, %v", stored.Executions[0].Evidence, err)
	}
}
