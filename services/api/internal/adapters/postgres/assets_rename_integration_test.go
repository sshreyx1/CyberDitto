//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestAssetRepo_Rename(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	repo := NewAssetRepo(appPool)
	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")

	a, err := repo.CreateAsset(ctx, wsA.ID, "This PC")
	if err != nil {
		t.Fatal(err)
	}

	// Conditional: only while the name is still the given one.
	got, renamed, err := repo.RenameAsset(ctx, wsA.ID, a.ID, "DESKTOP-1", "This PC")
	if err != nil || !renamed || got.Name != "DESKTOP-1" {
		t.Fatalf("conditional rename = %q %v %v", got.Name, renamed, err)
	}
	got, renamed, err = repo.RenameAsset(ctx, wsA.ID, a.ID, "DESKTOP-2", "This PC")
	if err != nil || renamed || got.Name != "DESKTOP-1" {
		t.Fatalf("second conditional rename = %q %v %v, want unchanged", got.Name, renamed, err)
	}

	// Unconditional.
	got, renamed, err = repo.RenameAsset(ctx, wsA.ID, a.ID, "Finance laptop", "")
	if err != nil || !renamed || got.Name != "Finance laptop" {
		t.Fatalf("rename = %q %v %v", got.Name, renamed, err)
	}

	// Row-level security: another workspace can't see or rename it.
	if _, _, err := repo.RenameAsset(ctx, wsB.ID, a.ID, "stolen", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("rename from another workspace: err = %v, want ErrNotFound", err)
	}
	if _, _, err := repo.RenameAsset(ctx, wsA.ID, uuid.New(), "x", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown asset: err = %v, want ErrNotFound", err)
	}
	if again, _ := repo.GetAsset(ctx, wsA.ID, a.ID); again.Name != "Finance laptop" {
		t.Errorf("name after the refused rename = %q", again.Name)
	}
}
