//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Migrations 0008 and 0010: a verifying run keeps before/after executions
// and its verification report, and twins carry a name.
func TestRunRepo_VerificationAndTwinNames(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)
	repo := NewRunRepo(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	user, _ := iamRepo.CreateUser(ctx, "verifier@example.com", "hash")
	a, _ := assets.CreateAsset(ctx, wsA.ID, "laptop")
	snap, _ := assets.CreateSnapshot(ctx, wsA.ID, a.ID, []byte(integrationDoc), "sha")
	tw, _ := twins.Create(ctx, wsA.ID, snap.ID, "fake")

	renamed, err := twins.Rename(ctx, wsA.ID, tw.ID, "laptop · twin 1")
	if err != nil || renamed.Name != "laptop · twin 1" {
		t.Fatalf("Rename = %+v, %v", renamed, err)
	}
	if got, _ := twins.Get(ctx, wsA.ID, tw.ID); got.Name != "laptop · twin 1" {
		t.Fatalf("Get after rename: name = %q", got.Name)
	}
	if _, err := twins.Rename(ctx, wsB.ID, tw.ID, "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Rename from workspace B = %v, want ErrNotFound", err)
	}

	run, err := repo.Create(ctx, emulation.Run{
		WorkspaceID: wsA.ID, TwinID: tw.ID, ScenarioID: "discovery", TestGUIDs: []string{"g1"},
		Status: emulation.RunRunning, VerifyFixes: true,
		CatalogSource: "atomic-red-team", CatalogCommit: "abc", Provider: "fake",
		AuthorisedBy: user.ID, AuthorisationStatement: emulation.AuthorisationStatement,
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	now := time.Now()
	for _, ph := range []emulation.Phase{emulation.PhaseBefore, emulation.PhaseAfter} {
		if err := repo.AddExecution(ctx, wsA.ID, run.ID, emulation.Execution{
			TestGUID: "g1", TechniqueID: "T1087.001", TestName: "g1", RiskTier: emulation.TierBenign,
			Outcome: emulation.OutcomeNotExecuted, Phase: ph, StartedAt: now, FinishedAt: now,
		}); err != nil {
			t.Fatalf("AddExecution(%s): %v", ph, err)
		}
	}
	before, after := 40.0, 90.0
	v := emulation.Verification{
		Status: emulation.VerifyCompleted, ScoreBefore: &before, ScoreAfter: &after,
		FixesApplied: 3, Controls: []emulation.ControlChange{}, Tests: []emulation.TestChange{},
	}
	if err := repo.SetVerification(ctx, wsA.ID, run.ID, v); err != nil {
		t.Fatalf("SetVerification: %v", err)
	}
	if err := repo.SetVerification(ctx, wsB.ID, run.ID, v); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("SetVerification from workspace B = %v, want ErrNotFound", err)
	}

	got, err := repo.Get(ctx, wsA.ID, run.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.VerifyFixes || got.Verification == nil || *got.Verification.ScoreAfter != 90 || got.Verification.FixesApplied != 3 {
		t.Fatalf("verification round trip = %+v", got.Verification)
	}
	if len(got.Executions) != 2 || got.Executions[0].Phase != emulation.PhaseBefore || got.Executions[1].Phase != emulation.PhaseAfter {
		t.Fatalf("phases = %+v", got.Executions)
	}
}
