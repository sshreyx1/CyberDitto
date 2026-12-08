package http

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func scanRouter(t *testing.T, scanner ports.LocalScanner, collectorPath string) (http.Handler, []*http.Cookie) {
	t.Helper()
	deps, _ := testDepsWithIAMRepo()
	deps.LocalScan, deps.CollectorPath = scanner, collectorPath
	router := NewRouter(deps)
	if rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/setup", setupRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil); rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d", rec.Code)
	}
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", loginRequest{Email: "owner@example.com", Password: "correct horse battery staple"}, nil)
	return router, rec.Result().Cookies()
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

func TestScanLocal_StoresTheSnapshot(t *testing.T) {
	sc := &stubScanner{available: true}
	router, cookies := scanRouter(t, sc, "")
	id := newAsset(t, router, cookies)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/assets/"+id+"/scan-local", nil, cookies)
	if rec.Code != http.StatusCreated || sc.calls != 1 {
		t.Fatalf("scan = %d %s (calls %d)", rec.Code, rec.Body.String(), sc.calls)
	}
	if !strings.Contains(rec.Body.String(), `"assessment_id"`) {
		t.Fatalf("the new snapshot was not assessed automatically: %s", rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/assets/"+id+"/snapshots", nil, cookies)
	if !strings.Contains(rec.Body.String(), `"id"`) {
		t.Fatalf("snapshot not listed: %s", rec.Body.String())
	}
}

func TestScanLocal_Unavailable(t *testing.T) {
	router, cookies := scanRouter(t, &stubScanner{available: false}, "")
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

func TestScanLocal_DeclinedPromptIsAConflict(t *testing.T) {
	sc := &stubScanner{available: true, err: ports.ErrScanDeclined}
	router, cookies := scanRouter(t, sc, "")
	id := newAsset(t, router, cookies)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/assets/"+id+"/scan-local", nil, cookies)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "declined") {
		t.Fatalf("scan = %d %s", rec.Code, rec.Body.String())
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
	router, cookies := scanRouter(t, sc, exe)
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
