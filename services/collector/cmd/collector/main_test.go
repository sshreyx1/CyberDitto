package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// These exercise the --dry-run and missing-consent paths only: both return
// before collect.Run is ever called, so they don't depend on a live
// Windows registry or PowerShell — unlike an actual collection run, which
// this package deliberately leaves to manual/host verification rather than
// faking out collect.All()'s real adapters in a unit test.

func TestRun_DryRunPrintsManifestAndExitsZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--dry-run"}, &stdout, &stderr)

	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stdout.String(), "os.version") {
		t.Errorf("dry-run output missing a known category id; got:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "never reads") {
		t.Errorf("dry-run output missing the never-collects disclosure; got:\n%s", stdout.String())
	}
}

func TestRun_WithoutConsentRefusesAndExitsNonZero(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{}, &stdout, &stderr)

	if code == 0 {
		t.Fatal("running with neither --dry-run nor --consent must not exit 0")
	}
	if !strings.Contains(stderr.String(), "refusing to run without --consent") {
		t.Errorf("missing the consent-refusal message; stderr:\n%s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "os.version") {
		t.Errorf("consent refusal must still show the manifest; stderr:\n%s", stderr.String())
	}
}

func TestRun_DryRunTakesPrecedenceOverMissingConsent(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"--dry-run"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (dry-run must not require --consent)", code)
	}
}

func TestUpload_SendsSnapshotWithDigestAndToken(t *testing.T) {
	var got *http.Request
	var body []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"11111111-2222-3333-4444-555555555555"}`))
	}))
	defer srv.Close()
	asset := "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	id, err := upload(context.Background(), srv.Client(), srv.URL+"/", asset, "cdt_x", []byte(`{"a":1}`), "abc")
	if err != nil || id != "11111111-2222-3333-4444-555555555555" {
		t.Fatalf("id %q err %v", id, err)
	}
	if got.URL.Path != "/api/v1/assets/"+asset+"/snapshots" || got.Header.Get("Authorization") != "Bearer cdt_x" ||
		got.Header.Get("X-Snapshot-SHA256") != "abc" || string(body) != `{"a":1}` {
		t.Fatalf("request %s %v body %s", got.URL.Path, got.Header, body)
	}
}

func TestUpload_ReportsServerRefusal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"title":"forbidden","detail":"token expired"}`))
	}))
	defer srv.Close()
	if _, err := upload(context.Background(), srv.Client(), srv.URL, "a", "cdt_x", nil, ""); err == nil || !strings.Contains(err.Error(), "token expired") {
		t.Fatalf("err = %v", err)
	}
}

func TestRun_UploadNeedsAssetAndToken(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--consent", "--upload", "https://x.example"}, &out, &errb); code != 2 || !strings.Contains(errb.String(), "--asset") {
		t.Fatalf("code %d: %s", code, errb.String())
	}
	if code := run([]string{"--consent", "--upload", "file:///etc", "--asset", "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", "--token", "cdt_x"}, &out, &errb); code != 2 {
		t.Fatalf("non-http upload URL accepted: %d", code)
	}
}
