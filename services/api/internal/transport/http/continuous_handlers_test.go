package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// A machine whose only scans are uploads gets a clear "can't scan on a
// schedule" state and its schedule is refused.
func TestScanSchedule_UploadedMachine(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	assetID, _ := createAssetWithSnapshot(t, router, cookies)

	rec := doJSON(t, router, http.MethodGet, "/api/v1/assets/"+assetID+"/scan-schedule", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var v struct {
		Schedulable bool            `json:"schedulable"`
		Reason      string          `json:"reason"`
		Schedule    json.RawMessage `json:"schedule"`
		Recent      []any           `json:"recent"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil {
		t.Fatal(err)
	}
	if v.Schedulable || v.Reason == "" || string(v.Schedule) != "null" || v.Recent == nil {
		t.Fatalf("view = %+v", v)
	}

	rec = doJSON(t, router, http.MethodPut, "/api/v1/assets/"+assetID+"/scan-schedule",
		map[string]any{"cadence": "daily", "time": "09:00", "timezone": "UTC"}, cookies)
	if rec.Code != http.StatusConflict {
		t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/assets/"+uuid.NewString()+"/scan-schedule", nil, cookies)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown machine status = %d", rec.Code)
	}
}

func TestProvenFixes_Empty(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleViewer, false)
	_ = cookies
	owner, ownerCookies := setupAs(t, iam.RoleOwner, true)
	assetID, _ := createAssetWithSnapshot(t, owner, ownerCookies)
	rec := doJSON(t, owner, http.MethodGet, "/api/v1/assets/"+assetID+"/proven-fixes", nil, ownerCookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var v struct {
		Fixes []any `json:"fixes"`
		Twins []any `json:"twins"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&v); err != nil || v.Fixes == nil || v.Twins == nil || len(v.Fixes) != 0 {
		t.Fatalf("body = %+v, %v", v, err)
	}
	// A viewer can read the list of authorisations but not sign one.
	rec = doJSON(t, router, http.MethodGet, "/api/v1/standing-authorisations", nil, cookies)
	if rec.Code != http.StatusOK {
		t.Fatalf("viewer list status = %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/standing-authorisations", map[string]any{}, cookies)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create status = %d", rec.Code)
	}
}

// Signing a standing authorisation needs the current password, and only
// proven fixes can be named.
func TestStandingAuthorisation_NeedsPasswordAndProof(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	assetID, _ := createAssetWithSnapshot(t, router, cookies)
	body := map[string]any{
		"asset_id": assetID, "twin_id": uuid.NewString(), "control_ids": []string{"CD-LSA-001"},
		"max_runs": 1, "period": "day", "expires_in_days": 30, "authorisation_acknowledged": true,
		"password": "wrong password entirely",
	}
	rec := doJSON(t, router, http.MethodPost, "/api/v1/standing-authorisations", body, cookies)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body["password"] = "correct horse battery staple"
	rec = doJSON(t, router, http.MethodPost, "/api/v1/standing-authorisations", body, cookies)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("unproven fix status = %d, body = %s", rec.Code, rec.Body.String())
	}
	body["unexpected"] = true
	rec = doJSON(t, router, http.MethodPost, "/api/v1/standing-authorisations", body, cookies)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d", rec.Code)
	}
}
