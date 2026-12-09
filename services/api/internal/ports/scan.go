package ports

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ScanRequest is one "Scan this PC" click, kept until it finishes so a scan
// carries on when the page that started it is closed.
type ScanRequest struct {
	ID           uuid.UUID
	WorkspaceID  uuid.UUID
	AssetID      uuid.UUID
	RequestedBy  uuid.UUID
	Status       string // queued, running, succeeded, failed
	Detail       string
	SnapshotID   *uuid.UUID
	AssessmentID *uuid.UUID
	Score        *float64
	CreatedAt    time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
}

// Scan request states.
const (
	ScanQueued    = "queued"
	ScanRunning   = "running"
	ScanSucceeded = "succeeded"
	ScanFailed    = "failed"
)

// Open reports whether the scan has not finished yet.
func (s ScanRequest) Open() bool { return s.Status == ScanQueued || s.Status == ScanRunning }

// ScanClaim is a request handed to a scanner, with the workspace it
// belongs to (scanners serve the whole server).
type ScanClaim struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	AssetID     uuid.UUID
	RequestedBy uuid.UUID
}

// ScanResult is what finishing a request records.
type ScanResult struct {
	Error        string
	SnapshotID   *uuid.UUID
	AssessmentID *uuid.UUID
	Score        *float64
}

// ScanQueue stores scan requests. Request and List run in the caller's
// workspace; Claim, Finish and HelperSeen serve scanners across
// workspaces.
type ScanQueue interface {
	// Request queues a scan of the asset, or returns the one already open.
	Request(ctx context.Context, workspaceID, assetID, userID uuid.UUID) (ScanRequest, error)
	Get(ctx context.Context, workspaceID, id uuid.UUID) (ScanRequest, error)
	// List returns the workspace's requests, newest first: all open ones
	// plus any finished after since; with assetID, that asset's only.
	List(ctx context.Context, workspaceID uuid.UUID, assetID *uuid.UUID, since time.Time, limit int) ([]ScanRequest, error)
	Claim(ctx context.Context, owner string, lease time.Duration) (*ScanClaim, error)
	// Claimed returns the claim owner holds on request id, or nil.
	Claimed(ctx context.Context, id uuid.UUID, owner string) (*ScanClaim, error)
	Finish(ctx context.Context, id uuid.UUID, owner string, res ScanResult) (bool, error)
	// HelperSeen is when a scanner last asked for work (zero if never).
	HelperSeen(ctx context.Context) (time.Time, error)
}

// ErrAssetHasTwins: a machine with twins that still exist can't be
// deleted, or their VMs would be left running in the lab.
var ErrAssetHasTwins = errors.New("destroy this machine's twins first")
