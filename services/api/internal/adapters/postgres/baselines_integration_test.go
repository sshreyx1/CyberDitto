//go:build integration

package postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/baseline"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
	"github.com/sshreyx1/cyberditto/services/lab/protocol"
)

func TestBaselineRepo_LifecycleAndIsolation(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	twins := NewTwinRepo(appPool)
	runs := NewRunRepo(appPool)
	repo := NewBaselineRepo(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	user, _ := iamRepo.CreateUser(ctx, "approver@example.com", "hash")
	sha := strings.Repeat("ab", 32)

	plan := baseline.Plan{Format: baseline.FormatCyberDitto, Items: []baseline.Item{{
		Setting: protocol.Setting{Op: protocol.OpRegistrySet, Path: `HKLM\SYSTEM\CurrentControlSet\Control\Lsa`, Name: "RunAsPPL", Type: "REG_DWORD", Value: "0x1"},
		Label:   "x", Origin: "settings[0]", Controls: []string{"CD-LSA-001"},
	}}, NotApplied: []baseline.Skipped{}, Notes: []baseline.Note{}}
	b, err := repo.Create(ctx, baseline.Baseline{WorkspaceID: wsA.ID, Name: "upload", Source: baseline.SourceUpload, Filename: "b.yaml", SHA256: sha, Plan: plan, Status: baseline.StatusPendingApproval, CreatedBy: user.ID})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := repo.Get(ctx, wsA.ID, b.ID)
	if err != nil || got.Plan.Items[0].Setting.Name != "RunAsPPL" || got.Status != baseline.StatusPendingApproval || got.ApprovedBy != nil {
		t.Fatalf("Get = %+v, %v", got, err)
	}
	// Another workspace sees nothing, under RLS as well as the WHERE.
	if _, err := repo.Get(ctx, wsB.ID, b.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-workspace Get: %v", err)
	}
	if l, _ := repo.List(ctx, wsB.ID, 10); len(l) != 0 {
		t.Fatalf("cross-workspace List = %d", len(l))
	}
	if _, err := repo.Approve(ctx, wsB.ID, b.ID, user.ID, sha, time.Now()); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-workspace Approve: %v", err)
	}
	if _, err := repo.Approve(ctx, wsA.ID, b.ID, user.ID, strings.Repeat("cd", 32), time.Now()); !errors.Is(err, ports.ErrBaselineChanged) {
		t.Fatalf("wrong digest: %v", err)
	}
	ok, err := repo.Approve(ctx, wsA.ID, b.ID, user.ID, sha, time.Now())
	if err != nil || ok.Status != baseline.StatusApproved || ok.ApprovedBy == nil || *ok.ApprovedBy != user.ID {
		t.Fatalf("Approve = %+v, %v", ok, err)
	}
	if _, err := repo.Approve(ctx, wsA.ID, b.ID, user.ID, sha, time.Now()); !errors.Is(err, ports.ErrBaselineNotPending) {
		t.Fatalf("second Approve: %v", err)
	}
	// A template baseline can't be stored as anything but ready.
	if _, err := repo.Create(ctx, baseline.Baseline{WorkspaceID: wsA.ID, Name: "t", Source: baseline.SourceTemplates, SHA256: sha, Plan: plan, Status: baseline.StatusPendingApproval, CreatedBy: user.ID}); err == nil {
		t.Fatal("a template baseline was stored as pending approval")
	}

	a, _ := assets.CreateAsset(ctx, wsA.ID, "laptop")
	snap, _ := assets.CreateSnapshot(ctx, wsA.ID, a.ID, []byte(integrationDoc), "sha")
	tw, _ := twins.Create(ctx, wsA.ID, snap.ID, "fake")
	run, err := runs.Create(ctx, emulation.Run{WorkspaceID: wsA.ID, TwinID: tw.ID, ScenarioID: "baseline", TestGUIDs: []string{}, Status: emulation.RunRunning,
		Preflight: []emulation.Check{}, Provider: "fake", AuthorisedBy: user.ID, VerifyFixes: true})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	pending := baseline.Pending(plan, nil, []string{"g1"}, nil)
	if err := repo.CreateValidation(ctx, ports.BaselineValidation{RunID: run.ID, WorkspaceID: wsA.ID, BaselineID: b.ID, Report: pending}); err != nil {
		t.Fatalf("CreateValidation: %v", err)
	}
	if err := repo.CreateValidation(ctx, ports.BaselineValidation{RunID: run.ID, WorkspaceID: wsB.ID, BaselineID: b.ID, Report: pending}); err == nil {
		t.Fatal("a validation was recorded in another workspace")
	}
	final := pending
	final.Verdict, final.Summary = baseline.VerdictNoGo, "no"
	if err := repo.SetValidationReport(ctx, wsA.ID, run.ID, final); err != nil {
		t.Fatalf("SetValidationReport: %v", err)
	}
	if err := repo.SetValidationReport(ctx, wsB.ID, run.ID, final); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-workspace SetValidationReport: %v", err)
	}
	v, err := repo.GetValidation(ctx, wsA.ID, run.ID)
	if err != nil || v.Report.Verdict != baseline.VerdictNoGo || v.BaselineID != b.ID || len(v.Report.RegressionTests) != 1 {
		t.Fatalf("GetValidation = %+v, %v", v, err)
	}
	if _, err := repo.GetValidation(ctx, wsB.ID, run.ID); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("cross-workspace GetValidation: %v", err)
	}
	if l, err := repo.ListValidations(ctx, wsA.ID, 10); err != nil || len(l) != 1 {
		t.Fatalf("ListValidations = %d, %v", len(l), err)
	}
	if l, _ := repo.ListValidations(ctx, wsB.ID, 10); len(l) != 0 {
		t.Fatalf("cross-workspace ListValidations = %d", len(l))
	}
}
