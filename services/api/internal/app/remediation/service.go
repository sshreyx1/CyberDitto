// Package remediation exports reviewed fix bundles for an assessment's
// failed controls (docs/MASTER_PLAN.md §5.14 "Prod path: export bundle...
// never auto-applied by CyberDitto").
package remediation

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/remediation"
	"github.com/sshreyx1/cyberditto/services/api/internal/ports"
)

type Service struct {
	assessments ports.AssessmentRepository
	audit       ports.AuditRepository
	twins       ports.TwinRepository
	runs        ports.RunRepository
	now         func() time.Time
}

func NewService(assessments ports.AssessmentRepository, audit ports.AuditRepository) *Service {
	return &Service{assessments: assessments, audit: audit, now: time.Now}
}

// WithEvidence lets bundles say which fixes a twin of the machine proved:
// the latest completed fix-verifying run on a twin built from the assessed
// snapshot.
func (s *Service) WithEvidence(twins ports.TwinRepository, runs ports.RunRepository) *Service {
	s.twins, s.runs = twins, runs
	return s
}

// maxRunsConsidered bounds how much run history is read per request.
const maxRunsConsidered = 200

// Plan returns what a bundle for this assessment would contain.
func (s *Service) Plan(ctx context.Context, workspaceID, assessmentID uuid.UUID) (remediation.Bundle, error) {
	return s.PlanScoped(ctx, workspaceID, assessmentID, false)
}

// PlanScoped is Plan, optionally keeping only the fixes the twin confirmed.
func (s *Service) PlanScoped(ctx context.Context, workspaceID, assessmentID uuid.UUID, onlyProven bool) (remediation.Bundle, error) {
	a, err := s.assessments.Get(ctx, workspaceID, assessmentID)
	if err != nil {
		return remediation.Bundle{}, err
	}
	verified, err := s.verified(ctx, workspaceID, a)
	if err != nil {
		return remediation.Bundle{}, err
	}
	return remediation.RenderWith(remediation.Meta{
		AssessmentID: a.ID.String(), SnapshotID: a.SnapshotID.String(),
		EngineVersion: a.EngineVersion, GeneratedAt: s.now(),
	}, a.Findings, remediation.Options{Verified: verified, OnlyProven: onlyProven}), nil
}

func (s *Service) verified(ctx context.Context, workspaceID uuid.UUID, a compliance.Assessment) (*remediation.Verified, error) {
	if s.twins == nil || s.runs == nil {
		return nil, nil
	}
	twins, err := s.twins.List(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	relevant := map[uuid.UUID]bool{}
	for _, t := range twins {
		if t.SnapshotID == a.SnapshotID {
			relevant[t.ID] = true
		}
	}
	if len(relevant) == 0 {
		return nil, nil
	}
	runs, err := s.runs.List(ctx, workspaceID, maxRunsConsidered)
	if err != nil {
		return nil, err
	}
	techniques := map[string][]string{}
	for _, f := range a.Findings {
		techniques[f.ControlID] = f.Techniques
	}
	// Runs are newest first: the first completed verification wins.
	for _, r := range runs {
		v := r.Verification
		if !relevant[r.TwinID] || v == nil || v.Status != emulation.VerifyCompleted || len(v.Controls) == 0 {
			continue
		}
		at := r.CreatedAt
		if r.FinishedAt != nil {
			at = *r.FinishedAt
		}
		return &remediation.Verified{
			RunID: r.ID.String(), TwinID: r.TwinID.String(), At: at,
			ScoreBefore: v.ScoreBefore, ScoreAfter: v.ScoreAfter,
			Controls: remediation.EvidenceFrom(*v, techniques),
		}, nil
	}
	return nil, nil
}

// Export renders the bundle and records who exported it: a script that
// changes security settings leaving the system is worth an audit entry.
func (s *Service) Export(ctx context.Context, actorID, workspaceID, assessmentID uuid.UUID, onlyProven bool) (remediation.Bundle, error) {
	b, err := s.PlanScoped(ctx, workspaceID, assessmentID, onlyProven)
	if err != nil {
		return remediation.Bundle{}, err
	}
	ids := make([]string, 0, len(b.Automated))
	for _, t := range b.Automated {
		ids = append(ids, t.ControlID)
	}
	if _, err := s.audit.Record(ctx, workspaceID, &actorID, "remediation.export", "assessment", assessmentID.String(),
		map[string]any{"filename": b.Filename, "automated": ids, "manual": len(b.Manual), "only_proven": onlyProven, "skipped": len(b.Skipped)}); err != nil {
		return remediation.Bundle{}, err
	}
	return b, nil
}
