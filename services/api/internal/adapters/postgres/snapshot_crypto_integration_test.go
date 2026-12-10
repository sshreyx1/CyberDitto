//go:build integration

package postgres

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sshreyx1/cyberditto/services/api/internal/adapters/envelope"
)

// newTestKey returns a random "id:base64" key entry, made fresh per run.
func newTestKey(t *testing.T, id string) string {
	t.Helper()
	b := make([]byte, envelope.KeySize)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return id + ":" + base64.StdEncoding.EncodeToString(b)
}

func keyring(t *testing.T, spec string) *envelope.Keyring {
	t.Helper()
	k, err := envelope.ParseKeys(spec)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// cleanWorkspaces deletes everything at the end, so no sealed row is left
// behind to block migrating down past 0017.
func cleanWorkspaces(t *testing.T, admin *pgxpool.Pool) {
	t.Cleanup(func() {
		if _, err := admin.Exec(context.Background(), "DELETE FROM workspaces"); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
}

type rawSnapshot struct {
	data, ciphertext, nonce, wrapped, wrapNonce []byte
	keyID                                       *string
}

func readRaw(t *testing.T, admin *pgxpool.Pool, id uuid.UUID) rawSnapshot {
	t.Helper()
	var r rawSnapshot
	if err := admin.QueryRow(context.Background(),
		`SELECT data::text::bytea, data_ciphertext, data_nonce, dek_wrapped, dek_nonce, key_id FROM snapshots WHERE id = $1`, id).
		Scan(&r.data, &r.ciphertext, &r.nonce, &r.wrapped, &r.wrapNonce, &r.keyID); err != nil {
		t.Fatalf("read raw snapshot: %v", err)
	}
	return r
}

func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("unmarshal %q: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("unmarshal %q: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

func TestSnapshots_StoredEncryptedAndReadTransparently(t *testing.T) {
	appPool, admin := testPools(t)
	cleanWorkspaces(t, admin)
	ctx := context.Background()
	keys := keyring(t, newTestKey(t, "k1"))
	repo := NewAssetRepo(appPool).WithSnapshotKeys(keys)

	ws, _ := NewIAMRepo(appPool).CreateWorkspace(ctx, "enc")
	a, err := repo.CreateAsset(ctx, ws.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	s1, err := repo.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha-1")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	s2, err := repo.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha-2")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if s1.Version != 1 || s2.Version != 2 || string(s1.Data) != integrationDoc {
		t.Fatalf("created = v%d/v%d, data %q", s1.Version, s2.Version, s1.Data)
	}

	// At rest: no plaintext column, a ciphertext that is not the document.
	raw := readRaw(t, admin, s1.ID)
	if raw.data != nil || raw.keyID == nil || *raw.keyID != "k1" {
		t.Fatalf("raw row: data=%q key=%v; want NULL data and key k1", raw.data, raw.keyID)
	}
	if bytes.Contains(raw.ciphertext, []byte("hostname")) || json.Valid(raw.ciphertext) {
		t.Fatal("data_ciphertext holds the plaintext document")
	}
	if len(raw.nonce) != 12 || len(raw.wrapNonce) != 12 || len(raw.wrapped) != envelope.KeySize+16 {
		t.Fatalf("nonce %d, wrap nonce %d, wrapped DEK %d bytes", len(raw.nonce), len(raw.wrapNonce), len(raw.wrapped))
	}

	// Read back: exactly the uploaded bytes, sha256 unchanged.
	got, err := repo.GetSnapshot(ctx, ws.ID, s1.ID)
	if err != nil || string(got.Data) != integrationDoc || got.SHA256 != "sha-1" {
		t.Fatalf("GetSnapshot = %q sha %q, %v", got.Data, got.SHA256, err)
	}
	if list, err := repo.ListSnapshots(ctx, ws.ID, a.ID); err != nil || len(list) != 2 {
		t.Fatalf("ListSnapshots = %d, %v", len(list), err)
	}

	// Without the key, a sealed row is an error, never empty data.
	if _, err := NewAssetRepo(appPool).GetSnapshot(ctx, ws.ID, s1.ID); !errors.Is(err, ErrSnapshotKeyMissing) {
		t.Fatalf("GetSnapshot without keys = %v, want ErrSnapshotKeyMissing", err)
	}
	// With the wrong key, it fails to open.
	wrong := NewAssetRepo(appPool).WithSnapshotKeys(keyring(t, newTestKey(t, "k1")))
	if _, err := wrong.GetSnapshot(ctx, ws.ID, s1.ID); !errors.Is(err, envelope.ErrOpen) {
		t.Fatalf("GetSnapshot with wrong key = %v, want ErrOpen", err)
	}

	// A sealed document copied onto another row does not open there.
	if _, err := admin.Exec(ctx,
		`UPDATE snapshots d SET data_ciphertext = s.data_ciphertext, data_nonce = s.data_nonce,
		        dek_wrapped = s.dek_wrapped, dek_nonce = s.dek_nonce
		   FROM snapshots s WHERE s.id = $1 AND d.id = $2`, s1.ID, s2.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.GetSnapshot(ctx, ws.ID, s2.ID); !errors.Is(err, envelope.ErrOpen) {
		t.Fatalf("GetSnapshot of a row holding another row's ciphertext = %v, want ErrOpen", err)
	}

	// The table refuses a row that is both plaintext and sealed.
	if _, err := admin.Exec(ctx, `UPDATE snapshots SET data = '{}'::jsonb WHERE id = $1`, s1.ID); err == nil {
		t.Fatal("a row with both data and data_ciphertext was accepted")
	}
	// The app role still cannot rewrite a snapshot.
	if _, err := appPool.Exec(ctx, `UPDATE snapshots SET key_id = 'x' WHERE id = $1`, s1.ID); err == nil {
		t.Fatal("cyberditto_app could UPDATE snapshots")
	}
}

func TestSnapshots_EncryptRewrapDecryptCommands(t *testing.T) {
	appPool, admin := testPools(t)
	cleanWorkspaces(t, admin)
	ctx := context.Background()

	// Rows written before any key existed are plaintext.
	plainRepo := NewAssetRepo(appPool)
	ws, _ := NewIAMRepo(appPool).CreateWorkspace(ctx, "legacy")
	a, _ := plainRepo.CreateAsset(ctx, ws.ID, "pc")
	var ids []uuid.UUID
	for i := 0; i < 5; i++ {
		s, err := plainRepo.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, s.ID)
	}
	if raw := readRaw(t, admin, ids[0]); raw.data == nil || raw.keyID != nil {
		t.Fatal("snapshot written without keys is not plaintext")
	}

	k1 := newTestKey(t, "k1")
	keysV1 := keyring(t, k1)
	n, err := EncryptSnapshots(ctx, admin, keysV1, 2) // several batches
	if err != nil || n != 5 {
		t.Fatalf("EncryptSnapshots = %d, %v; want 5", n, err)
	}
	if n, err := EncryptSnapshots(ctx, admin, keysV1, 2); err != nil || n != 0 {
		t.Fatalf("second EncryptSnapshots = %d, %v; want 0 (idempotent)", n, err)
	}
	repoV1 := NewAssetRepo(appPool).WithSnapshotKeys(keysV1)
	for _, id := range ids {
		raw := readRaw(t, admin, id)
		if raw.data != nil || raw.keyID == nil || *raw.keyID != "k1" {
			t.Fatalf("snapshot %s not sealed under k1", id)
		}
		got, err := repoV1.GetSnapshot(ctx, ws.ID, id)
		if err != nil || !sameJSON(t, got.Data, []byte(integrationDoc)) {
			t.Fatalf("GetSnapshot after encrypt = %q, %v", got.Data, err)
		}
	}

	// Rotation: k2 becomes primary, k1 stays for reading.
	k2 := newTestKey(t, "k2")
	keysV2 := keyring(t, k2+","+k1)
	repoV2 := NewAssetRepo(appPool).WithSnapshotKeys(keysV2)
	fresh, err := repoV2.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "sha")
	if err != nil {
		t.Fatal(err)
	}
	if raw := readRaw(t, admin, fresh.ID); *raw.keyID != "k2" {
		t.Fatalf("new snapshot after rotation sealed under %q, want k2", *raw.keyID)
	}
	if _, err := repoV2.GetSnapshot(ctx, ws.ID, ids[0]); err != nil {
		t.Fatalf("old row with rotated keyring: %v", err)
	}
	before := readRaw(t, admin, ids[0])
	if n, err := RewrapSnapshots(ctx, admin, keysV2, 2); err != nil || n != 5 {
		t.Fatalf("RewrapSnapshots = %d, %v; want 5", n, err)
	}
	if n, err := RewrapSnapshots(ctx, admin, keysV2, 2); err != nil || n != 0 {
		t.Fatalf("second RewrapSnapshots = %d, %v; want 0", n, err)
	}
	after := readRaw(t, admin, ids[0])
	if !bytes.Equal(before.ciphertext, after.ciphertext) || bytes.Equal(before.wrapped, after.wrapped) {
		t.Fatal("rewrap must change only the wrapped DEK")
	}

	// After re-wrapping, k1 can be dropped.
	onlyK2 := keyring(t, k2)
	repoK2 := NewAssetRepo(appPool).WithSnapshotKeys(onlyK2)
	for _, id := range append(ids, fresh.ID) {
		if _, err := repoK2.GetSnapshot(ctx, ws.ID, id); err != nil {
			t.Fatalf("GetSnapshot %s with only k2: %v", id, err)
		}
	}
	// Rewrap with a keyring that cannot open a row stops with an error.
	if _, err := RewrapSnapshots(ctx, admin, keyring(t, newTestKey(t, "k3")), 0); !errors.Is(err, envelope.ErrNoKey) {
		t.Fatalf("RewrapSnapshots without the old key = %v, want ErrNoKey", err)
	}

	// decrypt-snapshots (for migrating down) restores plaintext rows.
	if n, err := DecryptSnapshots(ctx, admin, onlyK2, 0); err != nil || n != 6 {
		t.Fatalf("DecryptSnapshots = %d, %v; want 6", n, err)
	}
	for _, id := range append(ids, fresh.ID) {
		raw := readRaw(t, admin, id)
		if raw.data == nil || raw.keyID != nil || !sameJSON(t, raw.data, []byte(integrationDoc)) {
			t.Fatalf("snapshot %s after decrypt: data=%q key=%v", id, raw.data, raw.keyID)
		}
	}
	if got, err := plainRepo.GetSnapshot(ctx, ws.ID, ids[0]); err != nil || !sameJSON(t, got.Data, []byte(integrationDoc)) {
		t.Fatalf("GetSnapshot after decrypt = %q, %v", got.Data, err)
	}
}
