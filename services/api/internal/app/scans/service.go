// Package scans runs "Scan this PC" as background work. A click queues a
// request; a scanner claims it, scans after the person at the PC approves
// Windows' prompt, and the snapshot is stored and assessed exactly as an
// upload would be. Two kinds of scanner exist:
//
//   - the API itself, when it runs on Windows (RunLocal);
//   - the CyberDitto helper (cmd/scan-helper), a small program on the PC
//     that asks the API for work, for when the API runs in a container or
//     VM and cannot open a prompt on the desktop.
//
// Either way the scan continues when the page that started it closes.
package scans

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	appassessments "github.com/sshreyx1/cyberditto/services/api/internal/app/assessments"
	appassets "github.com/sshreyx1/cyberditto/services/api/internal/app/assets"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

// HelperFresh is how recently the helper must have asked for work for the
// console to offer a one-click scan.
const HelperFresh = 30 * time.Second

// Lease covers the elevation prompt (a person deciding) and the scan.
const Lease = 12 * time.Minute

// ErrUnavailable: nothing can scan this PC right now.
var ErrUnavailable = errors.New("scans: nothing can scan this PC right now")

type Service struct {
	Queue       ports.ScanQueue
	Assets      *appassets.Service
	Assessments *appassessments.Service // nil: snapshots are stored but not assessed
	// Local scans the API's own machine; nil or unavailable when the API
	// is not on Windows.
	Local ports.LocalScanner
	// HelperEnabled: a helper key is configured, so a helper may serve.
	HelperEnabled bool
	Logger        *slog.Logger
	now           func() time.Time
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Status says whether a scan can start now and, if not, why.
func (s *Service) Status(ctx context.Context) (bool, string) {
	localReason := "scanning this machine is not configured"
	if s.Local != nil {
		ok, reason := s.Local.Available()
		if ok {
			return true, ""
		}
		localReason = reason
	}
	if s.HelperEnabled {
		seen, err := s.Queue.HelperSeen(ctx)
		if err == nil && !seen.IsZero() && s.clock().Sub(seen) < HelperFresh {
			return true, ""
		}
		return false, "the CyberDitto helper on this PC isn't running (scripts/k8s-local.sh up starts it)"
	}
	return false, localReason
}

// Request queues a scan of the asset (or joins the one already open).
func (s *Service) Request(ctx context.Context, actorID, workspaceID, assetID uuid.UUID) (ports.ScanRequest, error) {
	if _, err := s.Assets.Get(ctx, workspaceID, assetID); err != nil {
		return ports.ScanRequest{}, err
	}
	if ok, _ := s.Status(ctx); !ok {
		return ports.ScanRequest{}, ErrUnavailable
	}
	return s.Queue.Request(ctx, workspaceID, assetID, actorID)
}

// Claim hands the oldest queued request to a scanner, with a random owner
// token it must present to finish it.
func (s *Service) Claim(ctx context.Context) (*ports.ScanClaim, string, error) {
	owner, err := randomOwner()
	if err != nil {
		return nil, "", err
	}
	c, err := s.Queue.Claim(ctx, owner, Lease)
	if err != nil || c == nil {
		return nil, "", err
	}
	return c, owner, nil
}

// Complete stores a scanner's snapshot for the claimed request, assesses
// it and finishes the request.
func (s *Service) Complete(ctx context.Context, c ports.ScanClaim, owner string, data []byte) (ports.ScanResult, error) {
	sum := sha256.Sum256(data)
	snap, err := s.Assets.UploadSnapshot(ctx, c.RequestedBy, c.WorkspaceID, c.AssetID, data, hex.EncodeToString(sum[:]))
	if err != nil {
		res := ports.ScanResult{Error: "the scan finished but could not be stored: " + err.Error()}
		_, ferr := s.Queue.Finish(ctx, c.ID, owner, res)
		return res, errors.Join(err, ferr)
	}
	sid := snap.ID
	res := ports.ScanResult{SnapshotID: &sid}
	// A machine "Scan this PC" created is named after the computer.
	if doc, err := asset.ParseDocument(data); err == nil {
		if err := s.Assets.NameFromScan(ctx, c.RequestedBy, c.WorkspaceID, c.AssetID, doc.Hostname); err != nil {
			s.log().Warn("naming the machine after its scan failed", "asset", c.AssetID, "error", err)
		}
	}
	if s.Assessments != nil {
		if a, err := s.Assessments.Run(ctx, c.RequestedBy, c.WorkspaceID, appassessments.Target{SnapshotID: &sid}); err != nil {
			s.log().Warn("automatic assessment failed", "snapshot", sid, "error", err)
		} else {
			aid := a.ID
			res.AssessmentID, res.Score = &aid, a.Score
		}
	}
	if _, err := s.Queue.Finish(ctx, c.ID, owner, res); err != nil {
		return res, err
	}
	return res, nil
}

// Fail finishes the claimed request with the scanner's reason.
func (s *Service) Fail(ctx context.Context, id uuid.UUID, owner, reason string) error {
	if reason == "" {
		reason = "the scan did not complete"
	}
	_, err := s.Queue.Finish(ctx, id, owner, ports.ScanResult{Error: reason})
	return err
}

// RunLocal serves requests with the API's own scanner until stop ends.
// It does nothing when the local scanner is unavailable.
func (s *Service) RunLocal(stop context.Context) {
	if s.Local == nil {
		return
	}
	if ok, _ := s.Local.Available(); !ok {
		return
	}
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-stop.Done():
			return
		case <-t.C:
		}
		if _, err := s.ServeOne(stop); err != nil {
			s.log().Warn("serving a scan failed", "error", err)
		}
	}
}

// ServeOne claims one queued request and scans it with the local scanner,
// reporting whether there was one.
func (s *Service) ServeOne(stop context.Context) (bool, error) {
	c, owner, err := s.Claim(stop)
	if err != nil || c == nil {
		return false, err
	}
	s.runOne(stop, *c, owner)
	return true, nil
}

func (s *Service) runOne(stop context.Context, c ports.ScanClaim, owner string) {
	// The scan finishes even while the process is asked to stop; the
	// person may be looking at the prompt.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(stop), Lease)
	defer cancel()
	data, err := s.Local.Scan(ctx)
	if err != nil {
		if ferr := s.Fail(ctx, c.ID, owner, err.Error()); ferr != nil {
			s.log().Warn("recording a failed scan failed", "error", ferr)
		}
		return
	}
	if _, err := s.Complete(ctx, c, owner, data); err != nil {
		s.log().Warn("storing a scan failed", "error", err)
	}
}

func (s *Service) log() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

func randomOwner() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("scans: owner token: %w", err)
	}
	return hex.EncodeToString(b), nil
}
