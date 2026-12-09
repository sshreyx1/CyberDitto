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

// The database itself allows one running run per twin (migration 0013), so
// two replicas starting runs at once cannot both win.
func TestRunRepo_OneRunningRunPerTwin(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)
	repo := NewRunRepo(appPool)

	ws, _ := iamRepo.CreateWorkspace(ctx, "A")
	user, _ := iamRepo.CreateUser(ctx, "approver@example.com", "hash")
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")
	snap, _ := assets.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
	tw, _ := twins.Create(ctx, ws.ID, snap.ID, "fake")
	other, _ := twins.Create(ctx, ws.ID, snap.ID, "fake")

	newRun := func(twinID [16]byte, status emulation.RunStatus) (emulation.Run, error) {
		return repo.Create(ctx, emulation.Run{
			WorkspaceID: ws.ID, TwinID: twinID, ScenarioID: "discovery", TestGUIDs: []string{"g1"},
			Status: status, CatalogSource: "atomic-red-team", CatalogCommit: "abc", Provider: "fake", AuthorisedBy: user.ID,
		})
	}

	first, err := newRun(tw.ID, emulation.RunRunning)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	if _, err := newRun(tw.ID, emulation.RunRunning); !errors.Is(err, ports.ErrTwinBusy) {
		t.Fatalf("second running run on the same twin: err = %v, want ErrTwinBusy", err)
	}
	if _, err := newRun(tw.ID, emulation.RunPreflightFailed); err != nil {
		t.Fatalf("a refused run is still recorded while the twin is busy: %v", err)
	}
	if _, err := newRun(other.ID, emulation.RunRunning); err != nil {
		t.Fatalf("a different twin is not blocked: %v", err)
	}
	if err := repo.Finish(ctx, ws.ID, first.ID, emulation.RunCompleted, "done", time.Now()); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if _, err := newRun(tw.ID, emulation.RunRunning); err != nil {
		t.Fatalf("run after the first finished: %v", err)
	}
}
