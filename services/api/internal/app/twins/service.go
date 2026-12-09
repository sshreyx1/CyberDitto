// Package twins implements the twin lifecycle use cases: create (which
// kicks off an async build), start/stop/destroy, and the event feed the
// transport layer streams to the browser over SSE
// (docs/MASTER_PLAN.md §5.3 "app" layer, §5.7).
package twins

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/asset"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/twin"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

var (
	ErrInvalidTransition = errors.New("twins: invalid state transition")
	// ErrSnapshotNotFound means the snapshot a twin should be built from
	// doesn't exist in the caller's workspace.
	ErrSnapshotNotFound = errors.New("twins: snapshot not found")
)

type Service struct {
	repo      ports.TwinRepository
	snapshots ports.AssetRepository
	provider  ports.LabProvider
	audit     ports.AuditRepository
	// providerName is recorded on each twin so a stored twin always says
	// which adapter built it.
	providerName string

	// jobs, when set, makes builds durable queue jobs that any worker can
	// pick up (docs/adr/0019); without it a build runs in this process.
	jobs ports.JobQueue

	mu   sync.Mutex
	subs map[uuid.UUID]map[chan twin.Event]struct{} // twinID -> live SSE subscribers
}

// WithJobs sends builds through q instead of running them in-process.
func (s *Service) WithJobs(q ports.JobQueue) *Service {
	s.jobs = q
	return s
}

func NewService(repo ports.TwinRepository, snapshots ports.AssetRepository, provider ports.LabProvider, providerName string, audit ports.AuditRepository) *Service {
	return &Service{
		repo: repo, snapshots: snapshots, provider: provider, providerName: providerName, audit: audit,
		subs: map[uuid.UUID]map[chan twin.Event]struct{}{},
	}
}

// Create records a new twin for an existing snapshot and starts its build
// in the background, returning as soon as the Requested record exists.
func (s *Service) Create(ctx context.Context, actorID, workspaceID, snapshotID uuid.UUID) (twin.Twin, error) {
	snap, err := s.snapshots.GetSnapshot(ctx, workspaceID, snapshotID)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return twin.Twin{}, ErrSnapshotNotFound
		}
		return twin.Twin{}, fmt.Errorf("twins: look up snapshot: %w", err)
	}

	t, err := s.repo.Create(ctx, workspaceID, snapshotID, s.providerName)
	if err != nil {
		return twin.Twin{}, fmt.Errorf("twins: create: %w", err)
	}
	if named, err := s.repo.Rename(ctx, workspaceID, t.ID, s.defaultName(ctx, workspaceID, snap.AssetID)); err == nil {
		t = named
	}

	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "twin.create", "twin", t.ID.String(),
		map[string]any{"snapshot_id": snapshotID.String(), "provider": s.providerName}); err != nil {
		return twin.Twin{}, fmt.Errorf("twins: audit create: %w", err)
	}

	if s.jobs != nil {
		if err := s.jobs.Enqueue(ctx, workspaceID, ports.JobTwinBuild, t.ID, &actorID); err != nil {
			if _, uerr := s.repo.UpdateState(ctx, workspaceID, t.ID, twin.StateFailed); uerr == nil {
				s.recordEvent(ctx, workspaceID, t.ID, twin.StateFailed, "the build could not be queued")
			}
			return twin.Twin{}, fmt.Errorf("twins: queue build: %w", err)
		}
		return t, nil
	}

	// No queue: the build must still outlive this request, so detach from
	// the request's context (cancelled the moment the handler returns)
	// but keep its values.
	go s.runBuild(context.WithoutCancel(ctx), t)

	return t, nil
}

// defaultName is "<asset> · twin N", N one more than the asset's twins.
func (s *Service) defaultName(ctx context.Context, workspaceID, assetID uuid.UUID) string {
	a, err := s.snapshots.GetAsset(ctx, workspaceID, assetID)
	if err != nil {
		return twin.DefaultName("", 1)
	}
	n := 1
	if all, err := s.repo.List(ctx, workspaceID); err == nil {
		prefix := twin.DefaultName(a.Name, 0)
		prefix = prefix[:len(prefix)-1] // "<asset> · twin "
		for _, t := range all {
			if strings.HasPrefix(t.Name, prefix) {
				n++
			}
		}
	}
	return twin.DefaultName(a.Name, n)
}

// Rename gives a twin a new name.
func (s *Service) Rename(ctx context.Context, actorID, workspaceID, id uuid.UUID, name string) (twin.Twin, error) {
	name, err := twin.NormaliseName(name)
	if err != nil {
		return twin.Twin{}, err
	}
	t, err := s.repo.Rename(ctx, workspaceID, id, name)
	if err != nil {
		return twin.Twin{}, err
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "twin.rename", "twin", id.String(), map[string]any{"name": name}); err != nil {
		return twin.Twin{}, err
	}
	return t, nil
}

func (s *Service) runBuild(ctx context.Context, t twin.Twin) {
	current := t.State
	step := func(ctx context.Context, to twin.State, message string) error {
		if !twin.CanTransition(current, to) {
			return fmt.Errorf("twins: provider requested invalid transition %s -> %s", current, to)
		}
		updated, err := s.repo.UpdateState(ctx, t.WorkspaceID, t.ID, to)
		if err != nil {
			return err
		}
		current = updated.State
		s.recordEvent(ctx, t.WorkspaceID, t.ID, to, message)
		return nil
	}

	spec := ports.BuildSpec{
		TwinID: t.ID,
		ReportFidelity: func(ctx context.Context, score *float64, report json.RawMessage) error {
			_, err := s.repo.UpdateFidelity(ctx, t.WorkspaceID, t.ID, score, report)
			return err
		},
	}
	if snap, err := s.snapshots.GetSnapshot(ctx, t.WorkspaceID, t.SnapshotID); err == nil {
		if doc, err := asset.ParseDocument(snap.Data); err == nil {
			spec.Snapshot = doc
		}
	}
	s.provider.Build(ctx, spec, step)

	// A build that didn't reach Ready must not sit in a half-built state
	// forever; mark it Failed. There is no "resume" edge out of Failed
	// (internal/domain/twin), so the way forward is a new twin.
	if current != twin.StateReady && twin.CanTransition(current, twin.StateFailed) {
		if _, err := s.repo.UpdateState(ctx, t.WorkspaceID, t.ID, twin.StateFailed); err == nil {
			s.recordEvent(ctx, t.WorkspaceID, t.ID, twin.StateFailed, "build did not complete")
		}
	}
}

// BuildJob is the jobs.Handler for ports.JobTwinBuild.
type BuildJob struct{ S *Service }

// Run builds the twin unless it has already moved past Requested.
func (b BuildJob) Run(ctx context.Context, j ports.Job) error {
	t, err := b.S.repo.Get(ctx, j.WorkspaceID, j.SubjectID)
	if err != nil {
		return fmt.Errorf("twins: load twin for build: %w", err)
	}
	if t.State != twin.StateRequested {
		return nil
	}
	b.S.runBuild(ctx, t)
	return nil
}

// Recover handles a build whose worker stopped. A twin still at Requested
// never started, so it is built now; one stopped half-way is marked
// Failed, because a half-applied configuration must not be resumed (see
// internal/domain/twin).
func (b BuildJob) Recover(ctx context.Context, j ports.Job) error {
	t, err := b.S.repo.Get(ctx, j.WorkspaceID, j.SubjectID)
	if err != nil {
		return fmt.Errorf("twins: load twin to recover: %w", err)
	}
	switch t.State {
	case twin.StateRequested:
		b.S.runBuild(ctx, t)
	case twin.StateImaging, twin.StateProvisioning, twin.StateApplying, twin.StateVerifying:
		if _, err := b.S.repo.UpdateState(ctx, t.WorkspaceID, t.ID, twin.StateFailed); err != nil {
			return err
		}
		b.S.recordEvent(ctx, t.WorkspaceID, t.ID, twin.StateFailed,
			"the build was interrupted (the worker building it stopped); delete this twin and build a new one")
	}
	return nil
}

func (s *Service) recordEvent(ctx context.Context, workspaceID, twinID uuid.UUID, state twin.State, message string) {
	ev, err := s.repo.AppendEvent(ctx, workspaceID, twin.Event{TwinID: twinID, State: state, Message: message})
	if err != nil {
		return
	}
	s.publish(ev)
}

func (s *Service) Get(ctx context.Context, workspaceID, twinID uuid.UUID) (twin.Twin, error) {
	return s.repo.Get(ctx, workspaceID, twinID)
}

func (s *Service) List(ctx context.Context, workspaceID uuid.UUID) ([]twin.Twin, error) {
	return s.repo.List(ctx, workspaceID)
}

// Events returns everything recorded for twinID after afterSequence, for a
// reconnecting SSE client to catch up before it starts live-streaming.
func (s *Service) Events(ctx context.Context, workspaceID, twinID uuid.UUID, afterSequence int) ([]twin.Event, error) {
	return s.repo.ListEvents(ctx, workspaceID, twinID, afterSequence)
}

func (s *Service) Start(ctx context.Context, actorID, workspaceID, twinID uuid.UUID) (twin.Twin, error) {
	return s.transition(ctx, actorID, workspaceID, twinID, twin.StateRunning, s.provider.Start, "twin.start")
}

func (s *Service) Stop(ctx context.Context, actorID, workspaceID, twinID uuid.UUID) (twin.Twin, error) {
	return s.transition(ctx, actorID, workspaceID, twinID, twin.StateStopped, s.provider.Stop, "twin.stop")
}

func (s *Service) Destroy(ctx context.Context, actorID, workspaceID, twinID uuid.UUID) (twin.Twin, error) {
	return s.transition(ctx, actorID, workspaceID, twinID, twin.StateDestroyed, s.provider.Destroy, "twin.destroy")
}

func (s *Service) transition(ctx context.Context, actorID, workspaceID, twinID uuid.UUID, to twin.State, op func(context.Context, uuid.UUID) error, action string) (twin.Twin, error) {
	current, err := s.repo.Get(ctx, workspaceID, twinID)
	if err != nil {
		return twin.Twin{}, err
	}
	if !twin.CanTransition(current.State, to) {
		return twin.Twin{}, fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, current.State, to)
	}
	if err := op(ctx, twinID); err != nil {
		return twin.Twin{}, err
	}
	updated, err := s.repo.UpdateState(ctx, workspaceID, twinID, to)
	if err != nil {
		return twin.Twin{}, err
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, action, "twin", twinID.String(), nil); err != nil {
		return twin.Twin{}, err
	}
	s.recordEvent(ctx, workspaceID, twinID, to, action)
	return updated, nil
}

// Subscribe registers a channel that receives every future event for
// twinID until cancel is called. publish never blocks on a slow reader: a
// dropped event is recoverable (the client resumes from its last sequence
// via Events), a stalled build is not.
func (s *Service) Subscribe(twinID uuid.UUID) (ch <-chan twin.Event, cancel func()) {
	c := make(chan twin.Event, 16)
	s.mu.Lock()
	if s.subs[twinID] == nil {
		s.subs[twinID] = map[chan twin.Event]struct{}{}
	}
	s.subs[twinID][c] = struct{}{}
	s.mu.Unlock()

	return c, func() {
		s.mu.Lock()
		delete(s.subs[twinID], c)
		if len(s.subs[twinID]) == 0 {
			delete(s.subs, twinID)
		}
		s.mu.Unlock()
	}
}

func (s *Service) publish(e twin.Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.subs[e.TwinID] {
		select {
		case c <- e:
		default:
		}
	}
}
