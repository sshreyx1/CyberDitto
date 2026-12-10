//go:build integration

package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/continuous"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// Schedules, scheduled scans and standing authorisations stay in their
// workspace, are claimed by one scheduler at a time, and an
// authorisation's run limit and revocation hold under the lock.
func TestContinuousRepo(t *testing.T) {
	appPool, adminPool := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)
	scans := NewScanQueue(appPool)
	repo := NewContinuousRepo(appPool)

	ws, _ := iamRepo.CreateWorkspace(ctx, "A")
	other, _ := iamRepo.CreateWorkspace(ctx, "B")
	user, _ := iamRepo.CreateUser(ctx, "approver@example.com", "hash")
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")
	snap, err := assets.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
	if err != nil {
		t.Fatal(err)
	}
	tw, err := twins.Create(ctx, ws.ID, snap.ID, "fake")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = twins.UpdateState(ctx, ws.ID, tw.ID, twin.StateReady)

	// ---- schedule ----
	mon := time.Monday
	now := time.Now().UTC().Truncate(time.Microsecond)
	s, err := repo.PutSchedule(ctx, continuous.ScanSchedule{
		WorkspaceID: ws.ID, AssetID: a.ID, Cadence: continuous.Weekly, Weekday: &mon, MinuteOfDay: 90,
		Timezone: "Europe/London", Enabled: true, NextRunAt: now.Add(-time.Minute), CreatedBy: user.ID, UpdatedBy: user.ID,
	})
	if err != nil || s.Weekday == nil || *s.Weekday != time.Monday || s.MinuteOfDay != 90 {
		t.Fatalf("PutSchedule = %+v, %v", s, err)
	}
	again, err := repo.PutSchedule(ctx, continuous.ScanSchedule{
		WorkspaceID: ws.ID, AssetID: a.ID, Cadence: continuous.Daily, MinuteOfDay: 60, Timezone: "UTC",
		Enabled: true, NextRunAt: now.Add(-time.Minute), CreatedBy: user.ID, UpdatedBy: user.ID,
	})
	if err != nil || again.ID != s.ID || again.Weekday != nil {
		t.Fatalf("replacing the schedule = %+v, %v", again, err)
	}
	if _, err := repo.GetSchedule(ctx, other.ID, a.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("another workspace sees the schedule: %v", err)
	}
	due, err := repo.ClaimDueSchedules(ctx, time.Minute, 10)
	if err != nil || len(due) != 1 || due[0].ID != s.ID || due[0].WorkspaceID != ws.ID {
		t.Fatalf("ClaimDueSchedules = %+v, %v", due, err)
	}
	if more, _ := repo.ClaimDueSchedules(ctx, time.Minute, 10); len(more) != 0 {
		t.Fatal("a claimed schedule was claimed twice")
	}
	if err := repo.ScheduleRan(ctx, ws.ID, s.ID, now, now.Add(24*time.Hour), "queued"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.GetSchedule(ctx, ws.ID, a.ID)
	if got.LastResult != "queued" || got.LastRunAt == nil || !got.NextRunAt.After(now) {
		t.Fatalf("after ScheduleRan = %+v", got)
	}

	// ---- scheduled scan ----
	req, _ := scans.Request(ctx, ws.ID, a.ID, user.ID)
	if err := repo.RecordScheduledScan(ctx, ports.ScheduledScan{ScanRequestID: req.ID, WorkspaceID: ws.ID, ScheduleID: &s.ID, AssetID: a.ID}); err != nil {
		t.Fatal(err)
	}
	if fin, _ := repo.ClaimFinishedScheduledScans(ctx, time.Minute, 10); len(fin) != 0 {
		t.Fatal("an unfinished scan was claimed for checking")
	}
	c, _ := scans.Claim(ctx, "scanner", time.Minute)
	if ok, err := scans.Finish(ctx, c.ID, "scanner", ports.ScanResult{SnapshotID: &snap.ID}); !ok || err != nil {
		t.Fatalf("finish scan: %v %v", ok, err)
	}
	fin, err := repo.ClaimFinishedScheduledScans(ctx, time.Minute, 10)
	if err != nil || len(fin) != 1 || fin[0].ID != req.ID {
		t.Fatalf("ClaimFinishedScheduledScans = %+v, %v", fin, err)
	}
	if err := repo.CheckScheduledScan(ctx, ports.ScheduledScan{ScanRequestID: req.ID, WorkspaceID: ws.ID, Outcome: ports.CheckUndoneAlert, Detail: "d", UndoneControls: []string{"CD-A"}}); err != nil {
		t.Fatal(err)
	}
	list, _ := repo.ListScheduledScans(ctx, ws.ID, a.ID, 10)
	if len(list) != 1 || list[0].Outcome != ports.CheckUndoneAlert || list[0].CheckedAt == nil || len(list[0].UndoneControls) != 1 {
		t.Fatalf("ListScheduledScans = %+v", list)
	}

	// A scheduled scan nothing picked up is failed by the worker's own
	// claim, without anyone reading the scan queue, so it still concludes.
	stale, _ := scans.Request(ctx, ws.ID, a.ID, user.ID)
	if err := repo.RecordScheduledScan(ctx, ports.ScheduledScan{ScanRequestID: stale.ID, WorkspaceID: ws.ID, ScheduleID: &s.ID, AssetID: a.ID}); err != nil {
		t.Fatal(err)
	}
	repo.ScanQueuedTimeout = time.Second // the shortest the queue allows
	time.Sleep(1100 * time.Millisecond)
	fin, err = repo.ClaimFinishedScheduledScans(ctx, time.Minute, 10)
	repo.ScanQueuedTimeout = 2 * time.Minute
	if err != nil || len(fin) != 1 || fin[0].ID != stale.ID {
		t.Fatalf("stale scan: ClaimFinishedScheduledScans = %+v, %v", fin, err)
	}
	if r, _ := scans.Get(ctx, ws.ID, stale.ID); r.Status != "failed" {
		t.Fatalf("stale scan status = %q, want failed", r.Status)
	}

	// ---- standing authorisation ----
	day := continuous.PerDay
	past := now.Add(-time.Minute)
	auth := continuous.Authorisation{
		WorkspaceID: ws.ID, AssetID: a.ID, TwinID: tw.ID, ControlIDs: []string{"CD-A"}, TestGUIDs: []string{"g1"},
		MaxRuns: 1, Period: continuous.PerDay, ValidateEvery: &day, NextValidationAt: &past,
		Statement: continuous.StandingStatement, CreatedBy: user.ID, ExpiresAt: now.Add(30 * 24 * time.Hour),
	}
	stored, err := repo.CreateAuthorisation(ctx, auth, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateAuthorisation(ctx, auth, now); !errors.Is(err, ports.ErrActiveAuthorisationExists) {
		t.Fatalf("second active authorisation: %v", err)
	}
	// More than 90 days is refused by the database too.
	long := auth
	long.ExpiresAt = now.Add(91 * 24 * time.Hour)
	if _, err := adminPool.Exec(ctx, `INSERT INTO standing_authorisations (workspace_id, asset_id, twin_id, control_ids, test_guids, max_runs, period, statement, created_by, created_at, expires_at)
		VALUES ($1, $2, $3, '{CD-A}', '{g1}', 1, 'day', 's', $4, $5, $6)`, ws.ID, a.ID, tw.ID, user.ID, now, long.ExpiresAt); err == nil {
		t.Fatal("a 91-day authorisation was stored")
	}
	if _, err := repo.GetAuthorisation(ctx, other.ID, stored.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("another workspace sees the authorisation: %v", err)
	}
	// The scope can't be widened by the app role once signed.
	if _, err := appPool.Exec(ctx, `UPDATE standing_authorisations SET test_guids = '{g1,g2}'`); err == nil {
		t.Fatal("the app role could change an authorisation's tests")
	}

	vals, err := repo.ClaimDueValidations(ctx, 10)
	if err != nil || len(vals) != 1 || vals[0].ID != stored.ID {
		t.Fatalf("ClaimDueValidations = %+v, %v", vals, err)
	}
	if again, _ := repo.ClaimDueValidations(ctx, 10); len(again) != 0 {
		t.Fatal("a validation was claimed twice in one interval")
	}

	sr, err := repo.ReserveRun(ctx, ws.ID, stored.ID, continuous.ReasonRegression, []string{"CD-A"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.ReserveRun(ctx, ws.ID, stored.ID, continuous.ReasonRegression, nil, now); !errors.Is(err, ports.ErrRunLimitReached) {
		t.Fatalf("limit not enforced: %v", err)
	}
	if err := repo.AttachRun(ctx, ws.ID, sr.ID, nil, "twin busy"); err != nil {
		t.Fatal(err)
	}
	runs, _ := repo.ListStandingRuns(ctx, ws.ID, stored.ID, 10)
	if len(runs) != 1 || runs[0].Detail != "twin busy" || runs[0].Reason != continuous.ReasonRegression {
		t.Fatalf("ListStandingRuns = %+v", runs)
	}
	revoked, err := repo.RevokeAuthorisation(ctx, ws.ID, stored.ID, user.ID, now)
	if err != nil || revoked.RevokedAt == nil {
		t.Fatalf("revoke = %+v, %v", revoked, err)
	}
	if _, err := repo.ReserveRun(ctx, ws.ID, stored.ID, continuous.ReasonKeepValidating, nil, now.Add(48*time.Hour)); !errors.Is(err, ports.ErrAuthorisationInactive) {
		t.Fatalf("revoked authorisation reserved a run: %v", err)
	}
	if _, err := repo.CreateAuthorisation(ctx, auth, now); err != nil {
		t.Fatalf("a new authorisation after revoking: %v", err)
	}
	if err := repo.DeleteSchedule(ctx, ws.ID, a.ID); err != nil {
		t.Fatal(err)
	}
}
