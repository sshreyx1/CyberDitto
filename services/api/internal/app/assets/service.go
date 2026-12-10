// Package assets implements asset registration and snapshot upload
// (docs/MASTER_PLAN.md §4.2 step 2, §6.3 file-upload rules).
package assets

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// ErrDigestMismatch means the uploader declared a SHA-256 for the body
// (the digest the collector prints) and the received bytes don't match it:
// the snapshot was altered or truncated in transit.
var ErrDigestMismatch = errors.New("assets: snapshot digest does not match the declared sha256")

type Service struct {
	repo       ports.AssetRepository
	audit      ports.AuditRepository
	signatures ports.SnapshotSignatureRepository // nil: no key pinning (signatures.go)
}

func NewService(repo ports.AssetRepository, audit ports.AuditRepository) *Service {
	return &Service{repo: repo, audit: audit}
}

func (s *Service) Create(ctx context.Context, actorID, workspaceID uuid.UUID, name string) (asset.Asset, error) {
	name, err := asset.ValidateName(name)
	if err != nil {
		return asset.Asset{}, err
	}
	a, err := s.repo.CreateAsset(ctx, workspaceID, name)
	if err != nil {
		return asset.Asset{}, fmt.Errorf("assets: create: %w", err)
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "asset.create", "asset", a.ID.String(), map[string]any{"name": name}); err != nil {
		return asset.Asset{}, err
	}
	return a, nil
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID) ([]asset.Asset, error) {
	return s.repo.ListAssets(ctx, workspaceID)
}

func (s *Service) Get(ctx context.Context, workspaceID, id uuid.UUID) (asset.Asset, error) {
	return s.repo.GetAsset(ctx, workspaceID, id)
}

// UploadSnapshot validates a collector document and stores it as the next
// immutable version for the asset. declaredSHA256, if non-empty, must match
// the body's digest — this is an integrity check (corruption/truncation in
// transit). Authenticity is the collector's embedded signature: one that
// does not verify is refused (asset.ErrBadSignature); a valid one is
// pinned per asset or flagged when the key changed (signatures.go).
func (s *Service) UploadSnapshot(ctx context.Context, actorID, workspaceID, assetID uuid.UUID, body []byte, declaredSHA256 string) (asset.Snapshot, error) {
	if _, err := s.repo.GetAsset(ctx, workspaceID, assetID); err != nil {
		return asset.Snapshot{}, err
	}
	if _, err := asset.ParseDocument(body); err != nil {
		return asset.Snapshot{}, err
	}

	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	if declaredSHA256 != "" && !strings.EqualFold(declaredSHA256, digest) {
		return asset.Snapshot{}, ErrDigestMismatch
	}
	signer, err := verifySignature(body)
	if err != nil {
		return asset.Snapshot{}, err
	}

	snap, err := s.repo.CreateSnapshot(ctx, workspaceID, assetID, body, digest)
	if err != nil {
		return asset.Snapshot{}, fmt.Errorf("assets: store snapshot: %w", err)
	}
	if snap.Signature, err = s.recordSignature(ctx, workspaceID, assetID, snap.ID, signer); err != nil {
		return asset.Snapshot{}, err
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "snapshot.upload", "snapshot", snap.ID.String(),
		map[string]any{"asset_id": assetID.String(), "version": snap.Version, "sha256": digest, "signature": snap.Signature}); err != nil {
		return asset.Snapshot{}, err
	}
	return snap, nil
}

func (s *Service) ListSnapshots(ctx context.Context, workspaceID, assetID uuid.UUID) ([]asset.Snapshot, error) {
	if _, err := s.repo.GetAsset(ctx, workspaceID, assetID); err != nil {
		return nil, err
	}
	snaps, err := s.repo.ListSnapshots(ctx, workspaceID, assetID)
	if err != nil {
		return nil, err
	}
	return snaps, s.withSignatureStatus(ctx, workspaceID, snaps)
}

func (s *Service) GetSnapshot(ctx context.Context, workspaceID, id uuid.UUID) (asset.Snapshot, error) {
	snap, err := s.repo.GetSnapshot(ctx, workspaceID, id)
	if err != nil {
		return asset.Snapshot{}, err
	}
	one := []asset.Snapshot{snap}
	if err := s.withSignatureStatus(ctx, workspaceID, one); err != nil {
		return asset.Snapshot{}, err
	}
	return one[0], nil
}

// DefaultThisPCName is what "Scan this PC" calls a new machine until its
// first scan says what the computer is called.
const DefaultThisPCName = "This PC"

// Rename gives a machine a new name.
func (s *Service) Rename(ctx context.Context, actorID, workspaceID, id uuid.UUID, name string) (asset.Asset, error) {
	name, err := asset.ValidateName(name)
	if err != nil {
		return asset.Asset{}, err
	}
	before, err := s.repo.GetAsset(ctx, workspaceID, id)
	if err != nil {
		return asset.Asset{}, err
	}
	a, _, err := s.repo.RenameAsset(ctx, workspaceID, id, name, "")
	if err != nil {
		return asset.Asset{}, err
	}
	if before.Name != a.Name {
		if _, err := s.audit.Record(ctx, workspaceID, &actorID, "asset.rename", "asset", id.String(),
			map[string]any{"from": before.Name, "to": a.Name}); err != nil {
			return asset.Asset{}, err
		}
	}
	return a, nil
}

// NameFromScan renames a machine still called DefaultThisPCName after the
// computer name in its snapshot. A name someone chose is never replaced.
func (s *Service) NameFromScan(ctx context.Context, actorID, workspaceID, id uuid.UUID, hostname string) error {
	name, err := asset.ValidateName(hostname)
	if err != nil || name == DefaultThisPCName {
		return nil
	}
	a, renamed, err := s.repo.RenameAsset(ctx, workspaceID, id, name, DefaultThisPCName)
	if err != nil || !renamed {
		return err
	}
	_, err = s.audit.Record(ctx, workspaceID, &actorID, "asset.rename", "asset", id.String(),
		map[string]any{"from": DefaultThisPCName, "to": a.Name, "source": "scan"})
	return err
}

// Delete removes a machine with its snapshots and assessments. It refuses
// while any of its twins still exists (ports.ErrAssetHasTwins).
func (s *Service) Delete(ctx context.Context, actorID, workspaceID, id uuid.UUID) error {
	a, err := s.repo.GetAsset(ctx, workspaceID, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteAsset(ctx, workspaceID, id); err != nil {
		return err
	}
	_, err = s.audit.Record(ctx, workspaceID, &actorID, "asset.delete", "asset", id.String(), map[string]any{"name": a.Name})
	return err
}
