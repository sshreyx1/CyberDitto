//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// A scan request goes queued → running (claimed across workspaces by the
// helper) → succeeded, stays in its own workspace, and only the owner
// that claimed it can finish it.
func TestScanQueue_Lifecycle(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	q := NewScanQueue(appPool)

	ws, _ := iamRepo.CreateWorkspace(ctx, "A")
	other, _ := iamRepo.CreateWorkspace(ctx, "B")
	user, _ := iamRepo.CreateUser(ctx, "owner@example.com", "hash")
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")

	req, err := q.Request(ctx, ws.ID, a.ID, user.ID)
	if err != nil || req.Status != ports.ScanQueued {
		t.Fatalf("Request = %+v, %v", req, err)
	}
	again, err := q.Request(ctx, ws.ID, a.ID, user.ID)
	if err != nil || again.ID != req.ID {
		t.Fatalf("a second request did not join the open one: %+v, %v", again, err)
	}
	if _, err := q.Get(ctx, other.ID, req.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("another workspace can see the scan: %v", err)
	}

	c, err := q.Claim(ctx, "owner-1", time.Minute)
	if err != nil || c == nil || c.ID != req.ID || c.WorkspaceID != ws.ID || c.RequestedBy != user.ID {
		t.Fatalf("Claim = %+v, %v", c, err)
	}
	if seen, err := q.HelperSeen(ctx); err != nil || time.Since(seen) > time.Minute {
		t.Fatalf("HelperSeen = %v, %v", seen, err)
	}
	if none, _ := q.Claim(ctx, "owner-2", time.Minute); none != nil {
		t.Fatalf("a running scan was claimed twice")
	}
	if got, _ := q.Claimed(ctx, req.ID, "someone-else"); got != nil {
		t.Fatal("Claimed answered for the wrong owner")
	}
	if ok, _ := q.Finish(ctx, req.ID, "someone-else", ports.ScanResult{}); ok {
		t.Fatal("the wrong owner finished the scan")
	}
	snap, _ := assets.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
	score := 72.5
	if ok, err := q.Finish(ctx, req.ID, "owner-1", ports.ScanResult{SnapshotID: &snap.ID, Score: &score}); !ok || err != nil {
		t.Fatalf("Finish = %v, %v", ok, err)
	}
	got, err := q.Get(ctx, ws.ID, req.ID)
	if err != nil || got.Status != ports.ScanSucceeded || got.SnapshotID == nil || got.Score == nil || *got.Score != score {
		t.Fatalf("finished = %+v, %v", got, err)
	}
	list, err := q.List(ctx, ws.ID, &a.ID, time.Now().Add(-time.Hour), 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("List = %d, %v", len(list), err)
	}
	if list, _ := q.List(ctx, other.ID, nil, time.Now().Add(-time.Hour), 10); len(list) != 0 {
		t.Fatalf("another workspace lists the scan")
	}
}

// A scan nothing picks up fails instead of waiting forever.
func TestScanQueue_UnclaimedScanExpires(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	q := NewScanQueue(appPool)
	q.QueuedTimeout = time.Second

	ws, _ := iamRepo.CreateWorkspace(ctx, "A")
	user, _ := iamRepo.CreateUser(ctx, "owner@example.com", "hash")
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")
	req, _ := q.Request(ctx, ws.ID, a.ID, user.ID)
	time.Sleep(1500 * time.Millisecond)
	got, err := q.Get(ctx, ws.ID, req.ID)
	if err != nil || got.Status != ports.ScanFailed || got.Detail == "" {
		t.Fatalf("expired = %+v, %v", got, err)
	}
}

// A machine with a twin that still exists can't be deleted; once the twin
// is destroyed, the machine goes with its snapshots.
func TestAssetRepo_DeleteRefusesLiveTwins(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)

	ws, _ := iamRepo.CreateWorkspace(ctx, "A")
	other, _ := iamRepo.CreateWorkspace(ctx, "B")
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")
	snap, _ := assets.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
	tw, _ := twins.Create(ctx, ws.ID, snap.ID, "fake")

	if err := assets.DeleteAsset(ctx, other.ID, a.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("delete from another workspace: %v", err)
	}
	if err := assets.DeleteAsset(ctx, ws.ID, a.ID); !errors.Is(err, ports.ErrAssetHasTwins) {
		t.Fatalf("delete with a live twin: %v", err)
	}
	if _, err := twins.UpdateState(ctx, ws.ID, tw.ID, twin.StateDestroyed); err != nil {
		t.Fatalf("destroy twin: %v", err)
	}
	if err := assets.DeleteAsset(ctx, ws.ID, a.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := assets.GetSnapshot(ctx, ws.ID, snap.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("snapshot survived its machine: %v", err)
	}
}
