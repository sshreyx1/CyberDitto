package http

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appscans "github.com/sshreyx1/cyberditto/services/api/internal/app/scans"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type stubScanner struct {
	available bool
	err       error
	calls     int
}

func (s *stubScanner) Available() (bool, string) {
	if !s.available {
		return false, "not on Windows"
	}
	return true, ""
}

func (s *stubScanner) Scan(context.Context) ([]byte, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	return []byte(testSnapshotDoc), nil
}

func scanRouter(t *testing.T, scanner ports.LocalScanner, collectorPath string) (http.Handler, []*http.Cookie, *appscans.Service) {
	return scanRouterWithHelper(t, scanner, collectorPath, "")
}

func scanRouterWithHelper(t *testing.T, scanner ports.LocalScanner, collectorPath, helperKey string) (http.Handler, []*http.Cookie, *appscans.Service) {
	t.Helper()
	deps, _ := testDepsWithIAMRepo()
	deps.Scans.Local, deps.Scans.HelperEnabled, deps.ScanHelperKey = scanner, helperKey != "", helperKey
	deps.CollectorPath = collectorPath
	router := NewRouter(deps)
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/setup", setupRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil); rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", loginRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil)
	return router, rec.Result().Cookies(), deps.Scans
}

func newAsset(t *testing.T, router http.Handler, cookies []*http.Cookie) string {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/assets", createAssetRequest{Name: "this-pc"}, cookies)
	var a struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&a)
	return a.ID
}

type scanBody struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	Detail       string  `json:"detail"`
	SnapshotID   *string `json:"snapshot_id"`
	AssessmentID *string `json:"assessment_id"`
}

func startScan(t *testing.T, router http.Handler, cookies []*http.Cookie, assetID string) scanBody {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/assets/"+assetID+"/scan-local", nil, cookies)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("scan = %d %s", rec.Code, rec.Body.String())
	}
	var s scanBody
	_ = json.NewDecoder(rec.Body).Decode(&s)
	return s
}

func getScan(t *testing.T, router http.Handler, cookies []*http.Cookie, id string) scanBody {
	t.Helper()
	rec := doJSON(t, router, http.MethodGet, "/api/v1/scans/"+id, nil, cookies)
	var s scanBody
	_ = json.NewDecoder(rec.Body).Decode(&s)
	return s
}

// A click queues the scan and returns at once; the scan runs in the
// background and the stored snapshot is assessed.
func TestScanLocal_RunsInTheBackground(t *testing.T) {
	sc := &stubScanner{available: true}
	router, cookies, svc := scanRouter(t, sc, "")
	id := newAsset(t, router, cookies)
	s := startScan(t, router, cookies, id)
	if s.Status != "queued" || sc.calls != 0 {
		t.Fatalf("scan = %+v (calls %d), want queued and not yet run", s, sc.calls)
	}
	// A second click joins the open scan.
	if again := startScan(t, router, cookies, id); again.ID != s.ID {
		t.Fatalf("second click started another scan")
	}
	if served, err := svc.ServeOne(context.Background()); !served || err != nil {
		t.Fatalf("ServeOne = %v %v", served, err)
	}
	got := getScan(t, router, cookies, s.ID)
	if got.Status != "succeeded" || got.SnapshotID == nil || got.AssessmentID == nil {
		t.Fatalf("finished scan = %+v", got)
	}
	rec := doJSON(t, router, http.MethodGet, "/api/v1/scans?asset_id="+id, nil, cookies)
	if !strings.Contains(rec.Body.String(), s.ID) {
		t.Fatalf("scan not listed: %s", rec.Body.String())
	}
}

func TestScanLocal_Unavailable(t *testing.T) {
	router, cookies, _ := scanRouter(t, &stubScanner{available: false}, "")
	id := newAsset(t, router, cookies)
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/assets/"+id+"/scan-local", nil, cookies); rec.Code != http.StatusConflict {
		t.Fatalf("scan = %d", rec.Code)
	}
	rec := doJSON(t, router, http.MethodGet, "/api/v1/scan/status", nil, cookies)
	var st struct {
		LocalScan bool   `json:"local_scan"`
		Reason    string `json:"local_scan_reason"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&st)
	if st.LocalScan || st.Reason == "" {
		t.Fatalf("status = %+v", st)
	}
}

func TestScanLocal_DeclinedPromptFailsTheScan(t *testing.T) {
	sc := &stubScanner{available: true, err: ports.ErrScanDeclined}
	router, cookies, svc := scanRouter(t, sc, "")
	id := newAsset(t, router, cookies)
	s := startScan(t, router, cookies, id)
	_, _ = svc.ServeOne(context.Background())
	if got := getScan(t, router, cookies, s.ID); got.Status != "failed" || !strings.Contains(got.Detail, "declined") {
		t.Fatalf("scan = %+v", got)
	}
}

// The helper on the PC claims scans with its key, and finishes only the
// scans it holds.
func TestScanHelper_ClaimsAndFinishes(t *testing.T) {
	const key = "0123456789abcdef0123456789abcdef"
	router, cookies, _ := scanRouterWithHelper(t, &stubScanner{available: false}, "", key)
	id := newAsset(t, router, cookies)

	// Not offered until the helper has checked in.
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/assets/"+id+"/scan-local", nil, cookies); rec.Code != http.StatusConflict {
		t.Fatalf("scan with no helper = %d", rec.Code)
	}
	wrong := map[string]string{scanHelperKeyHeader: "nope"}
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/claim", nil, wrong, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("claim with a wrong key = %d", rec.Code)
	}
	helper := map[string]string{scanHelperKeyHeader: key}
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/claim", nil, helper, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("empty claim = %d", rec.Code)
	}
	s := startScan(t, router, cookies, id)

	rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/claim", nil, helper, nil)
	var c struct {
		ID    string `json:"id"`
		Owner string `json:"owner"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&c)
	if rec.Code != http.StatusOK || c.ID != s.ID || c.Owner == "" {
		t.Fatalf("claim = %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "workspace") {
		t.Fatalf("the claim leaked tenant details: %s", rec.Body.String())
	}
	if got := getScan(t, router, cookies, s.ID); got.Status != "running" {
		t.Fatalf("claimed scan = %+v", got)
	}

	stranger := map[string]string{scanHelperKeyHeader: key, scanHelperOwnerHeader: "someone-else"}
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/scans/"+c.ID+"/result", []byte(testSnapshotDoc), stranger, nil); rec.Code != http.StatusConflict {
		t.Fatalf("result from another owner = %d", rec.Code)
	}
	owner := map[string]string{scanHelperKeyHeader: key, scanHelperOwnerHeader: c.Owner}
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/scans/"+c.ID+"/result", []byte(testSnapshotDoc), owner, nil); rec.Code != http.StatusOK {
		t.Fatalf("result = %d %s", rec.Code, rec.Body.String())
	}
	if got := getScan(t, router, cookies, s.ID); got.Status != "succeeded" || got.AssessmentID == nil {
		t.Fatalf("finished scan = %+v", got)
	}

	// A declined prompt is recorded as a failure with the helper's reason.
	s2 := startScan(t, router, cookies, id)
	rec = doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/claim", nil, helper, nil)
	_ = json.NewDecoder(rec.Body).Decode(&c)
	owner[scanHelperOwnerHeader] = c.Owner
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/scans/"+c.ID+"/fail", []byte(`{"error":"the administrator prompt was declined"}`), owner, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("fail = %d", rec.Code)
	}
	if got := getScan(t, router, cookies, s2.ID); got.Status != "failed" || !strings.Contains(got.Detail, "declined") {
		t.Fatalf("failed scan = %+v", got)
	}
}

func TestScanHelper_RoutesNeedAConfiguredKey(t *testing.T) {
	router, _, _ := scanRouter(t, &stubScanner{available: false}, "")
	if rec := doRaw(t, router, http.MethodPost, "/api/v1/scan-helper/claim", nil, map[string]string{scanHelperKeyHeader: ""}, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("claim without a configured key = %d", rec.Code)
	}
}

func TestDeleteAsset(t *testing.T) {
	router, cookies, _ := scanRouter(t, &stubScanner{available: true}, "")
	id := newAsset(t, router, cookies)
	if rec := doJSON(t, router, http.MethodDelete, "/api/v1/assets/"+id, nil, cookies); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doJSON(t, router, http.MethodGet, "/api/v1/assets/"+id, nil, cookies); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d", rec.Code)
	}
}

// An upload token can send a snapshot and fetch the collector, and do
// nothing else: not start a local scan, not read assets.
func TestUploadToken_OnlyUploads(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "collector.exe")
	if err := os.WriteFile(exe, []byte("MZ-binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	sc := &stubScanner{available: true}
	router, cookies, _ := scanRouter(t, sc, exe)
	id := newAsset(t, router, cookies)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/tokens", map[string]any{"name": "laptop", "scope": "upload"}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create token = %d %s", rec.Code, rec.Body.String())
	}
	var tok struct {
		Token string `json:"token"`
		Scope string `json:"scope"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&tok)
	if tok.Scope != "upload" {
		t.Fatalf("scope = %q", tok.Scope)
	}
	bearer := map[string]string{"Authorization": "Bearer " + tok.Token}

	if rec := doRaw(t, router, http.MethodPost, "/api/v1/assets/"+id+"/snapshots", []byte(testSnapshotDoc), bearer, nil); rec.Code != http.StatusCreated {
		t.Fatalf("upload with token = %d %s", rec.Code, rec.Body.String())
	}
	if rec := doRaw(t, router, http.MethodGet, "/api/v1/collector/download", nil, bearer, nil); rec.Code != http.StatusOK || rec.Body.String() != "MZ-binary" {
		t.Fatalf("download = %d", rec.Code)
	}
	for _, c := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/assets"},
		{http.MethodGet, "/api/v1/assets/" + id + "/snapshots"},
		{http.MethodPost, "/api/v1/assets/" + id + "/scan-local"},
		{http.MethodGet, "/api/v1/scans"},
		{http.MethodDelete, "/api/v1/assets/" + id},
		{http.MethodPost, "/api/v1/assets"},
	} {
		if rec := doRaw(t, router, c.method, c.path, []byte(`{}`), bearer, nil); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s with an upload token = %d, want 403", c.method, c.path, rec.Code)
		}
	}
	if sc.calls != 0 {
		t.Fatal("an upload token started a local scan")
	}
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/tokens", map[string]any{"name": "x", "scope": "admin"}, cookies); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown scope = %d", rec.Code)
	}
}
