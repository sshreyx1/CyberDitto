package http

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

type baselineBody struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	SHA256     string `json:"sha256"`
	Source     string `json:"source"`
	Format     string `json:"format"`
	Items      []any  `json:"items"`
	NotApplied []any  `json:"not_applied"`
	Notes      []any  `json:"notes"`
}

const handlerYAML = `cyberditto_baseline: 1
name: Uploaded
settings:
  - registry: {path: 'HKLM\SYSTEM\CurrentControlSet\Control\Lsa', name: RunAsPPL, value: 1}
  - registry: {path: 'HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run', name: x, type: REG_SZ, value: calc.exe}
`

func upload(name, content string) createBaselineRequest {
	return createBaselineRequest{Source: "upload", Filename: name, ContentBase64: base64.StdEncoding.EncodeToString([]byte(content))}
}

func TestBaselines_TemplatesUploadApproveValidate(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	twinID := readyTwin(t, router, cookies)

	rec := doJSON(t, router, http.MethodGet, "/api/v1/baselines/templates", nil, cookies)
	var tpl struct {
		Fixes []struct {
			ControlID string `json:"control_id"`
		} `json:"fixes"`
		Presets []struct {
			ID         string   `json:"id"`
			ControlIDs []string `json:"control_ids"`
		} `json:"presets"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&tpl)
	if rec.Code != http.StatusOK || len(tpl.Fixes) == 0 || len(tpl.Presets) == 0 {
		t.Fatalf("templates: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/baselines", createBaselineRequest{Source: "templates", ControlIDs: tpl.Presets[0].ControlIDs}, cookies)
	var fromTemplates baselineBody
	_ = json.NewDecoder(rec.Body).Decode(&fromTemplates)
	if rec.Code != http.StatusCreated || fromTemplates.Status != "ready" || len(fromTemplates.Items) == 0 {
		t.Fatalf("templates baseline: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/baselines", upload("b.yaml", handlerYAML), cookies)
	var up baselineBody
	_ = json.NewDecoder(rec.Body).Decode(&up)
	if rec.Code != http.StatusCreated || up.Status != "pending_approval" || up.Format != "cyberditto" || len(up.Items) != 1 || len(up.NotApplied) != 1 {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}

	start := startValidationRequest{TwinID: twinID, ScenarioIDs: []string{"discovery"}, AuthorisationAcknowledged: true}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines/"+up.ID+"/validations", start, cookies); rec.Code != http.StatusConflict {
		t.Fatalf("unapproved validation: %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines/"+up.ID+"/approve", approveBaselineRequest{SHA256: strings.Repeat("0", 64)}, cookies); rec.Code != http.StatusConflict {
		t.Fatalf("approve with the wrong digest: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines/"+up.ID+"/approve", approveBaselineRequest{SHA256: up.SHA256}, cookies); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/baselines/"+up.ID+"/validations", start, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("validate: %d %s", rec.Code, rec.Body.String())
	}
	var run runBody
	_ = json.NewDecoder(rec.Body).Decode(&run)

	var got struct {
		Report struct {
			Verdict string `json:"verdict"`
			Status  string `json:"status"`
		} `json:"report"`
		Run      runBody      `json:"run"`
		Baseline baselineBody `json:"baseline"`
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		rec = doJSON(t, router, http.MethodGet, "/api/v1/baselines/validations/"+run.ID, nil, cookies)
		_ = json.NewDecoder(rec.Body).Decode(&got)
		if got.Run.Status != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// The fake lab has no machine: the answer is honestly inconclusive.
	if got.Run.Status != "completed" || got.Report.Verdict != "inconclusive" || got.Report.Status != "not_supported" || got.Baseline.ID != up.ID {
		t.Fatalf("validation = %+v", got)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/baselines/validations", nil, cookies)
	var list struct {
		Validations []struct {
			RunID        string `json:"run_id"`
			BaselineName string `json:"baseline_name"`
		} `json:"validations"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&list)
	if len(list.Validations) != 1 || list.Validations[0].BaselineName != "Uploaded" {
		t.Fatalf("validations = %+v", list)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/baselines", nil, cookies)
	var all struct {
		Baselines []baselineBody `json:"baselines"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&all)
	if len(all.Baselines) != 2 {
		t.Fatalf("baselines = %d", len(all.Baselines))
	}
}

func TestBaselines_RefusedUploads(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	for name, req := range map[string]createBaselineRequest{
		"script":   upload("harden.ps1", "Set-MpPreference -DisableRealtimeMonitoring $true"),
		"exe":      upload("b.json", "MZ\x90\x00binary"),
		"bad yaml": upload("b.yaml", "cyberditto_baseline: 1\nsettings: [\n"),
	} {
		if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", req, cookies); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", upload("b.yaml", "cyberditto_baseline: 1\nsettings:\n  - service: {name: Schedule, start: disabled}\n"), cookies)
	var empty struct {
		NotApplied []struct{ Reason string } `json:"not_applied"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&empty)
	if rec.Code != http.StatusUnprocessableEntity || len(empty.NotApplied) != 1 || !strings.Contains(empty.NotApplied[0].Reason, "protect the lab") {
		t.Fatalf("nothing applicable: %d %s", rec.Code, rec.Body.String())
	}
	big := createBaselineRequest{Source: "upload", Filename: "b.json", ContentBase64: strings.Repeat("A", 400<<10)}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", big, cookies); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("oversized: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", createBaselineRequest{Source: "script"}, cookies); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown source: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", createBaselineRequest{Source: "templates"}, cookies); rec.Code != http.StatusBadRequest {
		t.Errorf("no fixes: %d", rec.Code)
	}
}

func TestBaselines_AnalystProposesApproverApproves(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleAnalyst, false)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines", upload("b.yaml", handlerYAML), cookies)
	var up baselineBody
	_ = json.NewDecoder(rec.Body).Decode(&up)
	if rec.Code != http.StatusCreated {
		t.Fatalf("analyst upload: %d", rec.Code)
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/baselines/"+up.ID+"/approve", approveBaselineRequest{SHA256: up.SHA256}, cookies); rec.Code != http.StatusForbidden {
		t.Fatalf("a non-approver approved: %d", rec.Code)
	}
}
