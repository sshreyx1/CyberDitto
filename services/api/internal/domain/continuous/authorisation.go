package continuous

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Bounds on a standing authorisation. They are code, not configuration
// (like the destructive-test denylist): widening them is a reviewed change.
const (
	// MaxAuthorisationDays is the longest an authorisation can last.
	MaxAuthorisationDays = 90
	// MaxRunsPerPeriod caps the approver's chosen run limit.
	MaxRunsPerPeriod = 10
	// MaxControls caps how many proven fixes one authorisation covers.
	MaxControls = 50
)

// Period is the window a run limit counts over, and the "keep validating"
// interval.
type Period string

const (
	PerDay  Period = "day"
	PerWeek Period = "week"
)

// Duration of the period.
func (p Period) Duration() time.Duration {
	if p == PerDay {
		return 24 * time.Hour
	}
	return 7 * 24 * time.Hour
}

func (p Period) valid() bool { return p == PerDay || p == PerWeek }

// StandingStatement is what the approver confirms when signing a standing
// authorisation. It is stored with the authorisation, and each run the
// server starts under it carries the ordinary run statement as well.
const StandingStatement = "I am an approver for this workspace. I authorise CyberDitto to re-run, without asking me again, only the listed catalog tests that proved these fixes, only on the named twin in its isolated lab, through the normal preflight, at most the stated number of times per period, until this authorisation expires or is revoked."

// Authorisation is an approver's standing, bounded, revocable permission
// for the server to re-run the proving tests of named proven fixes on one
// twin of one machine.
type Authorisation struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	AssetID     uuid.UUID
	TwinID      uuid.UUID
	ControlIDs  []string
	// TestGUIDs are the catalog tests that proved those fixes, pinned when
	// the authorisation was signed. A run never includes any other test.
	TestGUIDs []string
	MaxRuns   int
	Period    Period
	// ValidateEvery, when set, re-runs every pinned test on that interval
	// even without a regression ("keep validating").
	ValidateEvery    *Period
	NextValidationAt *time.Time
	Statement        string
	Note             string
	CreatedBy        uuid.UUID
	CreatedAt        time.Time
	ExpiresAt        time.Time
	RevokedAt        *time.Time
	RevokedBy        *uuid.UUID
}

// ErrInvalidAuthorisation wraps every reason a new authorisation is
// refused.
var ErrInvalidAuthorisation = errors.New("invalid standing authorisation")

// Validate checks a new authorisation's bounds as of now.
func (a Authorisation) Validate(now time.Time) error {
	bad := func(msg string) error { return fmt.Errorf("%w: %s", ErrInvalidAuthorisation, msg) }
	switch {
	case a.AssetID == uuid.Nil || a.TwinID == uuid.Nil:
		return bad("a machine and its twin are required")
	case len(a.ControlIDs) == 0:
		return bad("choose at least one proven fix")
	case len(a.ControlIDs) > MaxControls:
		return bad(fmt.Sprintf("at most %d fixes", MaxControls))
	case len(a.TestGUIDs) == 0:
		return bad("the chosen fixes have no proving tests")
	case a.MaxRuns < 1 || a.MaxRuns > MaxRunsPerPeriod:
		return bad(fmt.Sprintf("the run limit must be between 1 and %d", MaxRunsPerPeriod))
	case !a.Period.valid():
		return bad("the period must be day or week")
	case a.ValidateEvery != nil && !a.ValidateEvery.valid():
		return bad("keep validating must be off, daily or weekly")
	case !a.ExpiresAt.After(now):
		return bad("the expiry must be in the future")
	case a.ExpiresAt.After(now.Add(MaxAuthorisationDays * 24 * time.Hour)):
		return bad(fmt.Sprintf("an authorisation can last at most %d days", MaxAuthorisationDays))
	case len(a.Note) > 500:
		return bad("the note is too long")
	}
	return nil
}

// Active reports whether the authorisation still allows runs.
func (a Authorisation) Active(now time.Time) bool {
	return a.RevokedAt == nil && now.Before(a.ExpiresAt)
}

// Covers returns the controls of `controls` this authorisation names, in
// the order given.
func (a Authorisation) Covers(controls []string) []string {
	var out []string
	for _, c := range controls {
		if slices.Contains(a.ControlIDs, c) && !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// Restrict keeps only the tests the authorisation pinned, in its order.
// Whatever the caller asks for, a run never gets a test outside the pin.
func (a Authorisation) Restrict(tests []string) []string {
	var out []string
	for _, g := range a.TestGUIDs {
		if slices.Contains(tests, g) {
			out = append(out, g)
		}
	}
	return out
}

// StandingRun is one run the server started (or tried to) under an
// authorisation.
type StandingRun struct {
	ID              uuid.UUID
	WorkspaceID     uuid.UUID
	AuthorisationID uuid.UUID
	Reason          RunReason
	ControlIDs      []string
	RunID           *uuid.UUID
	Detail          string
	CreatedAt       time.Time
}

// RunReason says why the server started a run.
type RunReason string

const (
	// ReasonRegression: a scheduled scan showed a proven fix was undone.
	ReasonRegression RunReason = "regression"
	// ReasonKeepValidating: the periodic re-run of every pinned test.
	ReasonKeepValidating RunReason = "keep_validating"
)
