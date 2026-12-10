//go:build integration

package postgres

import (
	"context"
	"crypto/ed25519"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// The first signed snapshot pins the asset's key; a later one by another
// key is flagged; pins are per asset; other workspaces see nothing; and
// deleting the asset removes its pin and results.
func TestSignatureRepo_TrustOnFirstUse(t *testing.T) {
	appPool, adminPool := testPools(t)
	ctx := context.Background()
	iamRepo := NewIAMRepo(appPool)
	assets := NewAssetRepo(appPool)
	sigs := NewSignatureRepo(appPool)

	wsA, _ := iamRepo.CreateWorkspace(ctx, "A")
	wsB, _ := iamRepo.CreateWorkspace(ctx, "B")
	a, err := assets.CreateAsset(ctx, wsA.ID, "laptop")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := assets.CreateAsset(ctx, wsA.ID, "desktop")
	keyA, _, _ := ed25519.GenerateKey(nil)
	keyB, _, _ := ed25519.GenerateKey(nil)

	snap := func(assetID uuid.UUID) uuid.UUID {
		t.Helper()
		s, err := assets.CreateSnapshot(ctx, wsA.ID, assetID, []byte(integrationDoc), "x")
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	record := func(assetID, snapID uuid.UUID, pub ed25519.PublicKey) string {
		t.Helper()
		st, err := sigs.RecordSignature(ctx, wsA.ID, assetID, snapID, pub)
		if err != nil {
			t.Fatalf("RecordSignature: %v", err)
		}
		return st
	}

	unsigned := snap(a.ID)
	s1, s2, s3, s4 := snap(a.ID), snap(a.ID), snap(a.ID), snap(b.ID)
	if st := record(a.ID, s1, keyA); st != asset.SignatureVerified {
		t.Fatalf("first signed = %q", st)
	}
	if st := record(a.ID, s2, keyA); st != asset.SignatureVerified {
		t.Fatalf("same key = %q", st)
	}
	if st := record(a.ID, s3, keyB); st != asset.SignatureKeyChanged {
		t.Fatalf("other key = %q", st)
	}
	if st := record(b.ID, s4, keyB); st != asset.SignatureVerified {
		t.Fatalf("other asset's first = %q", st)
	}

	got, err := sigs.SignatureStatuses(ctx, wsA.ID, []uuid.UUID{unsigned, s1, s2, s3, s4})
	if err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]string{s1: "verified", s2: "verified", s3: "key_changed", s4: "verified"}
	if len(got) != len(want) {
		t.Fatalf("statuses = %v", got)
	}
	for id, st := range want {
		if got[id] != st {
			t.Errorf("%s = %q, want %q", id, got[id], st)
		}
	}

	// RLS: another workspace sees no results and cannot pin into this one.
	if other, err := sigs.SignatureStatuses(ctx, wsB.ID, []uuid.UUID{s1, s3}); err != nil || len(other) != 0 {
		t.Fatalf("workspace B sees %v, %v", other, err)
	}
	if _, err := sigs.RecordSignature(ctx, wsB.ID, a.ID, s1, keyB); err == nil {
		t.Fatal("recording into another workspace's asset must fail under RLS")
	}

	// The pin is never rewritten by an upload (only TrustSnapshotKey,
	// below, changes it).
	var pinned []byte
	if err := adminPool.QueryRow(ctx, `SELECT public_key FROM asset_signing_keys WHERE asset_id = $1`, a.ID).Scan(&pinned); err != nil {
		t.Fatal(err)
	}
	if !ed25519.PublicKey(pinned).Equal(keyA) {
		t.Fatal("the pinned key must stay the first one")
	}

	// Trusting the new key: s3 then reads verified, the old key's results
	// stand, the actor is recorded, trusting twice is refused, and
	// another workspace cannot trust anything here.
	actor, err := iamRepo.CreateUser(ctx, "trust@example.test", "x")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sigs.TrustSnapshotKey(ctx, wsB.ID, actor.ID, a.ID, s3); err == nil {
		t.Fatal("another workspace must not trust a key here")
	}
	before, after, err := sigs.TrustSnapshotKey(ctx, wsA.ID, actor.ID, a.ID, s3)
	if err != nil || !before.Equal(keyA) || !after.Equal(keyB) {
		t.Fatalf("TrustSnapshotKey = %x, %x, %v", before, after, err)
	}
	if _, _, err := sigs.TrustSnapshotKey(ctx, wsA.ID, actor.ID, a.ID, s3); !errors.Is(err, ports.ErrNothingToTrust) {
		t.Fatalf("trust twice: %v", err)
	}
	got, _ = sigs.SignatureStatuses(ctx, wsA.ID, []uuid.UUID{s1, s3})
	if got[s1] != "verified" || got[s3] != "verified" {
		t.Fatalf("after trust: %v", got)
	}
	var by uuid.UUID
	if err := adminPool.QueryRow(ctx, `SELECT trusted_by FROM asset_signing_keys WHERE asset_id = $1`, a.ID).Scan(&by); err != nil || by != actor.ID {
		t.Fatalf("trusted_by = %v, %v", by, err)
	}

	if err := assets.DeleteAsset(ctx, wsA.ID, a.ID); err != nil {
		t.Fatalf("DeleteAsset: %v", err)
	}
	var n int
	if err := adminPool.QueryRow(ctx, `SELECT (SELECT count(*) FROM asset_signing_keys WHERE asset_id = $1) + (SELECT count(*) FROM snapshot_signatures WHERE asset_id = $1)`, a.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows left after delete: %d %v", n, err)
	}
}

// Two first uploads at once: exactly one key is pinned, and the loser is
// flagged rather than pinning its own.
func TestSignatureRepo_ConcurrentFirstUploads(t *testing.T) {
	appPool, _ := testPools(t)
	ctx := context.Background()
	ws, _ := NewIAMRepo(appPool).CreateWorkspace(ctx, "A")
	assets := NewAssetRepo(appPool)
	sigs := NewSignatureRepo(appPool)
	a, _ := assets.CreateAsset(ctx, ws.ID, "laptop")

	const n = 6
	statuses := make(chan string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		pub, _, _ := ed25519.GenerateKey(nil)
		s, err := assets.CreateSnapshot(ctx, ws.ID, a.ID, []byte(integrationDoc), "x")
		if err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, err := sigs.RecordSignature(ctx, ws.ID, a.ID, s.ID, pub)
			if err != nil {
				t.Errorf("RecordSignature: %v", err)
			}
			statuses <- st
		}()
	}
	wg.Wait()
	close(statuses)
	verified := 0
	for st := range statuses {
		if st == asset.SignatureVerified {
			verified++
		}
	}
	if verified != 1 {
		t.Fatalf("verified = %d, want exactly 1 (one pin)", verified)
	}
}
