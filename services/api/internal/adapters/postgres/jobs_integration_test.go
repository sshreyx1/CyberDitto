//go:build integration

package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

func TestJobQueue_LeasesRecoveryAndIsolation(t *testing.T) {
	appPool, adminPool := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	q := NewJobQueue(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	subject := uuid.New()
	if err := q.Enqueue(ctx, wsA.ID, ports.JobEmulationRun, subject, nil); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	if err := q.Enqueue(ctx, wsA.ID, ports.JobEmulationRun, subject, nil); err == nil {
		t.Fatal("the same subject was queued twice")
	}

	// Another workspace cannot see or cancel it.
	if live, err := q.RequestCancel(ctx, wsB.ID, ports.JobEmulationRun, subject); err != nil || live {
		t.Fatalf("cross-workspace cancel: live=%v err=%v", live, err)
	}

	j, err := q.Claim(ctx, "w1", time.Minute)
	if err != nil || j == nil || j.SubjectID != subject || j.Recovered() {
		t.Fatalf("Claim = %+v, %v", j, err)
	}
	if again, _ := q.Claim(ctx, "w2", time.Minute); again != nil {
		t.Fatal("a job with a live lease was claimed twice")
	}
	if res, _ := q.Renew(ctx, j.ID, "w2", time.Minute); res != ports.LeaseLost {
		t.Fatalf("a non-owner renewed the lease: %s", res)
	}
	if res, _ := q.Renew(ctx, j.ID, "w1", time.Minute); res != ports.LeaseOK {
		t.Fatalf("owner renew = %s", res)
	}
	if live, err := q.RequestCancel(ctx, wsA.ID, ports.JobEmulationRun, subject); err != nil || !live {
		t.Fatalf("cancel of a held job: live=%v err=%v", live, err)
	}
	if res, _ := q.Renew(ctx, j.ID, "w1", time.Minute); res != ports.LeaseCancel {
		t.Fatalf("renew after a cancel request = %s, want cancel", res)
	}

	// The worker dies: its lease runs out and the next claim is a recovery.
	if _, err := adminPool.Exec(ctx, `UPDATE jobs SET lease_until = now() - interval '1 second' WHERE id = $1`, j.ID); err != nil {
		t.Fatal(err)
	}
	rec, err := q.Claim(ctx, "w2", time.Minute)
	if err != nil || rec == nil || rec.ID != j.ID || !rec.Recovered() {
		t.Fatalf("recovery claim = %+v, %v", rec, err)
	}
	if res, _ := q.Renew(ctx, j.ID, "w1", time.Minute); res != ports.LeaseLost {
		t.Fatalf("the dead worker kept its lease: %s", res)
	}
	if err := q.Finish(ctx, j.ID, "w2", ""); err != nil {
		t.Fatal(err)
	}
	var state string
	_ = adminPool.QueryRow(ctx, `SELECT state FROM jobs WHERE id = $1`, j.ID).Scan(&state)
	if state != "done" {
		t.Fatalf("state = %s, want done", state)
	}

	// The app role cannot claim or edit jobs directly.
	if _, err := appPool.Exec(ctx, `UPDATE jobs SET state = 'queued'`); err == nil {
		t.Fatal("the app role could set a job's state directly")
	}
}
