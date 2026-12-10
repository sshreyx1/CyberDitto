// Package detections answers "which public detection rules would have
// fired on this run's twin, and how fast did the twin alert?" from the
// run's stored evidence (docs/adr/0025).
package detections

import (
	"context"

	"github.com/google/uuid"
	appemulation "github.com/sshreyx1/cyberditto/services/api/internal/app/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/detection"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/sigma/sigmahq"
)

// Service reads runs through the emulation service, so workspace scoping
// and not-found handling are the same as GET /runs/{id}.
type Service struct {
	runs *appemulation.Service
	set  func() *sigmahq.Set
}

// New uses the pinned, embedded SigmaHQ rules.
func New(runs *appemulation.Service) *Service {
	return &Service{runs: runs, set: sigmahq.Load}
}

// ForRun replays the rules on one run.
func (s *Service) ForRun(ctx context.Context, workspaceID, runID uuid.UUID) (detection.Report, error) {
	run, err := s.runs.Get(ctx, workspaceID, runID)
	if err != nil {
		return detection.Report{}, err
	}
	return detection.Replay(s.set(), run), nil
}
