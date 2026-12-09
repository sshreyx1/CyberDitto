package twins

import (
	"context"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/fake"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestQueuedBuild_RunsOnlyWhenClaimed(t *testing.T) {
	f := newFixture(t)
	q := &fake.JobQueue{}
	f.svc.WithJobs(q)
	tw, err := f.svc.Create(context.Background(), f.actorID, f.workspaceID, f.snapshotID)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got, _ := f.svc.Get(context.Background(), f.workspaceID, tw.ID); got.State != twin.StateRequested {
		t.Fatalf("state before any worker = %s, want requested", got.State)
	}
	j, _ := q.Claim(context.Background(), "w", 60e9)
	if err := (BuildJob{S: f.svc}).Run(context.Background(), *j); err != nil {
		t.Fatalf("Run: %v", err)
	}
	waitForState(t, f.svc, f.workspaceID, tw.ID, twin.StateReady)
}

func TestRecoveredBuild_HalfBuiltTwinFails(t *testing.T) {
	f := newFixture(t)
	q := &fake.JobQueue{}
	f.svc.WithJobs(q)
	tw, _ := f.svc.Create(context.Background(), f.actorID, f.workspaceID, f.snapshotID)
	for _, s := range []twin.State{twin.StateImaging, twin.StateProvisioning, twin.StateApplying} {
		if _, err := f.svc.repo.UpdateState(context.Background(), f.workspaceID, tw.ID, s); err != nil {
			t.Fatal(err)
		}
	}
	j := ports.Job{WorkspaceID: f.workspaceID, Kind: ports.JobTwinBuild, SubjectID: tw.ID, Attempts: 2}
	if err := (BuildJob{S: f.svc}).Recover(context.Background(), j); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if got, _ := f.svc.Get(context.Background(), f.workspaceID, tw.ID); got.State != twin.StateFailed {
		t.Fatalf("a half-applied twin was left in %s; it must be marked failed, never resumed", got.State)
	}
}
