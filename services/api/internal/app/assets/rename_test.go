package assets

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestRename(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	actor, ws := uuid.New(), uuid.New()
	a, _ := svc.Create(ctx, actor, ws, "old")

	got, err := svc.Rename(ctx, actor, ws, a.ID, "  Finance laptop ")
	if err != nil || got.Name != "Finance laptop" {
		t.Fatalf("Rename = %q, %v", got.Name, err)
	}
	if _, err := svc.Rename(ctx, actor, ws, a.ID, "   "); !errors.Is(err, asset.ErrInvalidName) {
		t.Errorf("blank name: err = %v, want ErrInvalidName", err)
	}
	if _, err := svc.Rename(ctx, actor, uuid.New(), a.ID, "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("other workspace: err = %v, want ErrNotFound", err)
	}
}

func TestNameFromScanOnlyReplacesTheDefault(t *testing.T) {
	svc, _ := newService()
	ctx := context.Background()
	actor, ws := uuid.New(), uuid.New()

	pc, _ := svc.Create(ctx, actor, ws, DefaultThisPCName)
	if err := svc.NameFromScan(ctx, actor, ws, pc.ID, "DESKTOP-7Q2K"); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, ws, pc.ID); got.Name != "DESKTOP-7Q2K" {
		t.Errorf("name = %q, want the hostname", got.Name)
	}

	// A name someone chose stays, even when a later scan reports another.
	if _, err := svc.Rename(ctx, actor, ws, pc.ID, "My workstation"); err != nil {
		t.Fatal(err)
	}
	if err := svc.NameFromScan(ctx, actor, ws, pc.ID, "DESKTOP-OTHER"); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, ws, pc.ID); got.Name != "My workstation" {
		t.Errorf("name = %q, want the chosen name kept", got.Name)
	}

	// No usable hostname: nothing changes.
	other, _ := svc.Create(ctx, actor, ws, DefaultThisPCName)
	if err := svc.NameFromScan(ctx, actor, ws, other.ID, "  "); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Get(ctx, ws, other.ID); got.Name != DefaultThisPCName {
		t.Errorf("name = %q, want unchanged", got.Name)
	}
}
