package http

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

func TestRunDetections(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleViewer, false)
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/runs/"+uuid.NewString()+"/detections", nil, cookies); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown run: status %d, want 404", rec.Code)
	}

	router, cookies = setupAs(t, iam.RoleOwner, true)
	twinID := readyTwin(t, router, cookies)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/runs", startRunRequest{TwinID: twinID, ScenarioID: "discovery", AuthorisationAcknowledged: true}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	var run runBody
	_ = json.NewDecoder(rec.Body).Decode(&run)
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline) && run.Status == "running"; time.Sleep(10 * time.Millisecond) {
		rec = doJSON(t, router, http.MethodGet, "/api/v1/runs/"+run.ID, nil, cookies)
		_ = json.NewDecoder(rec.Body).Decode(&run)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/runs/"+run.ID+"/detections", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("detections: %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		RunID   string `json:"run_id"`
		RuleSet struct {
			Loaded     int    `json:"loaded"`
			Release    string `json:"release"`
			License    string `json:"license"`
			LicenseURL string `json:"license_url"`
			Error      string `json:"error"`
		} `json:"rule_set"`
		Executions []struct {
			Ran     bool  `json:"ran"`
			Matches []any `json:"matches"`
			Gaps    []any `json:"gaps"`
		} `json:"executions"`
		Summaries []struct {
			Phase string `json:"phase"`
			Ran   int    `json:"ran"`
		} `json:"summaries"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.RunID != run.ID || body.RuleSet.Loaded < 1000 || body.RuleSet.Error != "" || body.RuleSet.License != "DRL-1.1" || body.RuleSet.LicenseURL == "" {
		t.Fatalf("rule set %+v", body.RuleSet)
	}
	// The fake provider executes nothing: nothing to replay, and the
	// report must not pretend otherwise.
	if len(body.Executions) != len(run.Executions) {
		t.Fatalf("%d executions, want %d", len(body.Executions), len(run.Executions))
	}
	for _, x := range body.Executions {
		if x.Ran || len(x.Matches) != 0 || len(x.Gaps) != 0 || x.Matches == nil {
			t.Fatalf("execution %+v", x)
		}
	}
	if len(body.Summaries) != 1 || body.Summaries[0].Phase != "before" || body.Summaries[0].Ran != 0 {
		t.Fatalf("summaries %+v", body.Summaries)
	}
}
