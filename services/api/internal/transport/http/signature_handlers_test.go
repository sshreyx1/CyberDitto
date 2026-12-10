package http

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/sshreyx1/cyberditto/services/api/internal/domain/iam"
)

// sortedSnapshotDoc is already in the signature's canonical form (members
// sorted, no whitespace), so signing it here needs no canonicaliser.
const sortedSnapshotDoc = `{"collected_at":"2026-11-23T06:00:00Z","elevated":true,"fields":{"os.version":{"collected_at":"2026-11-23T06:00:00Z","source":"os.version","value":{"current_build":"26200","product_name":"Windows 11 Pro"}}},"hostname":"HOST-test","schema_version":"1"}`

// signedDoc embeds key's signature the way the collector does
// (docs/adr/0023): Ed25519 over "cyberditto.snapshot.v1:" || SHA-256 of
// the canonical document without its signature member.
func signedDoc(doc string, key ed25519.PrivateKey) []byte {
	sum := sha256.Sum256([]byte(doc))
	sig := ed25519.Sign(key, append([]byte("cyberditto.snapshot.v1:"), sum[:]...))
	member, _ := json.Marshal(map[string]string{
		"alg":        "ed25519",
		"public_key": base64.StdEncoding.EncodeToString(key.Public().(ed25519.PublicKey)),
		"signature":  base64.StdEncoding.EncodeToString(sig),
	})
	return []byte(strings.TrimSuffix(doc, "}") + `,"signature":` + string(member) + "}")
}

func newSignedTestAsset(t *testing.T, router http.Handler, cookies []*http.Cookie, name string) string {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/assets", createAssetRequest{Name: name}, cookies)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset: %d %s", rec.Code, rec.Body.String())
	}
	var a struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&a)
	return a.ID
}

// upload returns the status code and, on success, the summary's
// signature state and snapshot id.
func uploadDoc(t *testing.T, router http.Handler, cookies []*http.Cookie, assetID string, doc []byte) (int, string, string) {
	t.Helper()
	rec := doRaw(t, router, http.MethodPost, "/api/v1/assets/"+assetID+"/snapshots", doc, nil, cookies)
	var out struct {
		ID        string `json:"id"`
		Signature string `json:"signature"`
		Title     string `json:"title"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&out)
	if rec.Code != http.StatusCreated {
		return rec.Code, out.Title, ""
	}
	return rec.Code, out.Signature, out.ID
}

func TestSnapshotSignatures_VerifyPinAndFlag(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	machineA := newSignedTestAsset(t, router, cookies, "laptop-a")
	machineB := newSignedTestAsset(t, router, cookies, "laptop-b")
	_, keyA, _ := ed25519.GenerateKey(nil)
	_, keyB, _ := ed25519.GenerateKey(nil)

	steps := []struct {
		name   string
		asset  string
		doc    []byte
		code   int
		status string
	}{
		{"unsigned upload still works", machineA, []byte(testSnapshotDoc), http.StatusCreated, "unsigned"},
		{"first signed upload pins the key", machineA, signedDoc(sortedSnapshotDoc, keyA), http.StatusCreated, "verified"},
		{"same key again", machineA, signedDoc(sortedSnapshotDoc, keyA), http.StatusCreated, "verified"},
		{"another key is accepted but flagged", machineA, signedDoc(sortedSnapshotDoc, keyB), http.StatusCreated, "key_changed"},
		{"pins are per asset", machineB, signedDoc(sortedSnapshotDoc, keyB), http.StatusCreated, "verified"},
		{"tampered after signing", machineA,
			[]byte(strings.Replace(string(signedDoc(sortedSnapshotDoc, keyA)), "Windows 11 Pro", "Windows 11 Home", 1)),
			http.StatusUnprocessableEntity, "snapshot signature does not verify"},
	}
	for _, s := range steps {
		code, status, _ := uploadDoc(t, router, cookies, s.asset, s.doc)
		if code != s.code || status != s.status {
			t.Fatalf("%s: got %d %q, want %d %q", s.name, code, status, s.code, s.status)
		}
	}

	// The list and the single-snapshot view carry the same states; the
	// rejected upload was not stored.
	rec := doJSON(t, router, http.MethodGet, "/api/v1/assets/"+machineA+"/snapshots", nil, cookies)
	var list struct {
		Snapshots []struct {
			ID        string `json:"id"`
			Version   int    `json:"version"`
			Signature string `json:"signature"`
		} `json:"snapshots"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	got := map[int]string{}
	for _, s := range list.Snapshots {
		got[s.Version] = s.Signature
	}
	want := map[int]string{1: "unsigned", 2: "verified", 3: "verified", 4: "key_changed"}
	if len(got) != len(want) {
		t.Fatalf("snapshots = %v, want %v", got, want)
	}
	for v, st := range want {
		if got[v] != st {
			t.Errorf("v%d signature = %q, want %q", v, got[v], st)
		}
	}
	var changedID string
	for _, s := range list.Snapshots {
		if s.Version == 4 {
			changedID = s.ID
		}
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/snapshots/"+changedID, nil, cookies)
	var one struct {
		Signature string `json:"signature"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&one)
	if one.Signature != "key_changed" {
		t.Fatalf("GET snapshot signature = %q", one.Signature)
	}
}

func TestSnapshotSignatures_MalformedSignatureIs422(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	id := newSignedTestAsset(t, router, cookies, "laptop")
	doc := strings.TrimSuffix(sortedSnapshotDoc, "}") + `,"signature":{"alg":"ed25519","public_key":"AAAA","signature":"AAAA"}}`
	if code, title, _ := uploadDoc(t, router, cookies, id, []byte(doc)); code != http.StatusUnprocessableEntity {
		t.Fatalf("got %d %q, want 422", code, title)
	}
}

// After a reinstall the machine signs with a new key. An owner trusts it
// from one flagged snapshot: that key's snapshots then read as verified,
// later uploads with it are verified, the old key is now the flagged one,
// and trusting twice, or from another machine's snapshot, is refused.
func TestSnapshotSignatures_TrustNewKey(t *testing.T) {
	router, cookies := setupAs(t, iam.RoleOwner, true)
	machine := newSignedTestAsset(t, router, cookies, "laptop")
	other := newSignedTestAsset(t, router, cookies, "desktop")
	_, oldKey, _ := ed25519.GenerateKey(nil)
	_, newKey, _ := ed25519.GenerateKey(nil)

	uploadDoc(t, router, cookies, machine, signedDoc(sortedSnapshotDoc, oldKey))
	_, st, flagged := uploadDoc(t, router, cookies, machine, signedDoc(sortedSnapshotDoc, newKey))
	if st != "key_changed" {
		t.Fatalf("new key = %q", st)
	}
	_, _, otherSnap := uploadDoc(t, router, cookies, other, signedDoc(sortedSnapshotDoc, newKey))

	trust := func(asset, snap string) int {
		return doRaw(t, router, http.MethodPost, "/api/v1/assets/"+asset+"/snapshots/"+snap+"/trust-key", nil, nil, cookies).Code
	}
	if code := trust(machine, otherSnap); code != http.StatusNotFound {
		t.Fatalf("another machine's snapshot: %d, want 404", code)
	}
	if code := trust(machine, flagged); code != http.StatusNoContent {
		t.Fatalf("trust: %d, want 204", code)
	}
	if code := trust(machine, flagged); code != http.StatusConflict {
		t.Fatalf("trust again: %d, want 409", code)
	}

	rec := doJSON(t, router, http.MethodGet, "/api/v1/snapshots/"+flagged, nil, cookies)
	var one struct {
		Signature string `json:"signature"`
	}
	_ = json.NewDecoder(rec.Body).Decode(&one)
	if one.Signature != "verified" {
		t.Fatalf("trusted snapshot = %q, want verified", one.Signature)
	}
	if _, st, _ := uploadDoc(t, router, cookies, machine, signedDoc(sortedSnapshotDoc, newKey)); st != "verified" {
		t.Fatalf("upload with the trusted key = %q", st)
	}
	if _, st, _ := uploadDoc(t, router, cookies, machine, signedDoc(sortedSnapshotDoc, oldKey)); st != "key_changed" {
		t.Fatalf("upload with the old key = %q, want key_changed", st)
	}

	analyst, aCookies := setupAs(t, iam.RoleAnalyst, true)
	if code := doRaw(t, analyst, http.MethodPost, "/api/v1/assets/"+machine+"/snapshots/"+flagged+"/trust-key", nil, nil, aCookies).Code; code != http.StatusForbidden {
		t.Fatalf("analyst: %d, want 403", code)
	}
}
