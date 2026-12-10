package continuous

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/compliance"
	"github.com/sshreyx1/cyberditto/services/api/internal/domain/emulation"
)

func weekday(d time.Weekday) *time.Weekday { return &d }

func TestNext_Daily(t *testing.T) {
	s := ScanSchedule{Cadence: Daily, MinuteOfDay: 9*60 + 30, Timezone: "Europe/London"}
	// 08:00 London in winter is 08:00 UTC: due the same day at 09:30.
	got, err := s.Next(time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC))
	if err != nil || !got.Equal(time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("Next = %v, %v", got, err)
	}
	// Exactly at the slot: strictly after, so tomorrow.
	got, _ = s.Next(time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC))
	if !got.Equal(time.Date(2026, 12, 12, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("Next at the slot = %v", got)
	}
	// Summer time: 09:30 London is 08:30 UTC.
	got, _ = s.Next(time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	if !got.Equal(time.Date(2026, 7, 1, 8, 30, 0, 0, time.UTC)) {
		t.Fatalf("Next in summer = %v", got)
	}
}

func TestNext_Weekly(t *testing.T) {
	s := ScanSchedule{Cadence: Weekly, Weekday: weekday(time.Monday), MinuteOfDay: 2 * 60, Timezone: "Asia/Singapore"}
	// Friday 2026-12-11 12:00 UTC is Friday 20:00 in Singapore; next is
	// Monday 02:00 there, Sunday 18:00 UTC.
	got, err := s.Next(time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil || !got.Equal(time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)) {
		t.Fatalf("Next = %v, %v", got, err)
	}
	if got.In(time.FixedZone("SGT", 8*3600)).Weekday() != time.Monday {
		t.Fatal("not a Monday locally")
	}
}

func TestScheduleValidate(t *testing.T) {
	bad := []ScanSchedule{
		{Cadence: "hourly", MinuteOfDay: 0},
		{Cadence: Weekly, MinuteOfDay: 0},
		{Cadence: Daily, Weekday: weekday(time.Monday)},
		{Cadence: Daily, MinuteOfDay: 24 * 60},
		{Cadence: Daily, Timezone: "Mars/Olympus"},
		{Cadence: Daily, Timezone: "Local"},
	}
	for _, s := range bad {
		if _, err := s.Validate(); !errors.Is(err, ErrInvalidSchedule) {
			t.Errorf("%+v accepted", s)
		}
	}
	if _, err := (ScanSchedule{Cadence: Daily}).Validate(); err != nil {
		t.Fatalf("UTC default refused: %v", err)
	}
}

func TestParseTimeOfDay(t *testing.T) {
	if m, err := ParseTimeOfDay("07:05"); err != nil || m != 425 || FormatTimeOfDay(m) != "07:05" {
		t.Fatalf("got %d, %v", m, err)
	}
	for _, s := range []string{"7", "25:00", "12:60", "noon"} {
		if _, err := ParseTimeOfDay(s); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func validAuth(now time.Time) Authorisation {
	return Authorisation{
		AssetID: uuid.New(), TwinID: uuid.New(), ControlIDs: []string{"CD-A"}, TestGUIDs: []string{"g1"},
		MaxRuns: 2, Period: PerWeek, ExpiresAt: now.Add(30 * 24 * time.Hour),
	}
}

func TestAuthorisationBounds(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if err := validAuth(now).Validate(now); err != nil {
		t.Fatalf("valid refused: %v", err)
	}
	day := PerDay
	monthly := Period("month")
	cases := map[string]func(*Authorisation){
		"no fixes":        func(a *Authorisation) { a.ControlIDs = nil },
		"no tests":        func(a *Authorisation) { a.TestGUIDs = nil },
		"zero runs":       func(a *Authorisation) { a.MaxRuns = 0 },
		"too many runs":   func(a *Authorisation) { a.MaxRuns = MaxRunsPerPeriod + 1 },
		"bad period":      func(a *Authorisation) { a.Period = "month" },
		"bad validation":  func(a *Authorisation) { a.ValidateEvery = &monthly },
		"past expiry":     func(a *Authorisation) { a.ExpiresAt = now },
		"over 90 days":    func(a *Authorisation) { a.ExpiresAt = now.Add(91 * 24 * time.Hour) },
		"no twin":         func(a *Authorisation) { a.TwinID = uuid.Nil },
		"note too long":   func(a *Authorisation) { a.Note = string(make([]byte, 501)) },
		"too many fixes:": func(a *Authorisation) { a.ControlIDs = make([]string, MaxControls+1) },
	}
	for name, mut := range cases {
		a := validAuth(now)
		mut(&a)
		if err := a.Validate(now); !errors.Is(err, ErrInvalidAuthorisation) {
			t.Errorf("%s: accepted", name)
		}
	}
	a := validAuth(now)
	a.ValidateEvery = &day
	a.ExpiresAt = now.Add(90 * 24 * time.Hour)
	if err := a.Validate(now); err != nil {
		t.Fatalf("90 days with daily validation refused: %v", err)
	}
}

func TestAuthorisationActiveCoversRestrict(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	a := validAuth(now)
	a.ControlIDs = []string{"CD-A", "CD-B"}
	a.TestGUIDs = []string{"g1", "g2"}
	if !a.Active(now) || a.Active(a.ExpiresAt) {
		t.Fatal("expiry not honoured")
	}
	revoked := now
	a.RevokedAt = &revoked
	if a.Active(now) {
		t.Fatal("revoked but active")
	}
	if got := a.Covers([]string{"CD-C", "CD-B", "CD-B"}); !slices.Equal(got, []string{"CD-B"}) {
		t.Fatalf("Covers = %v", got)
	}
	// A test outside the pin is dropped whatever the caller asks for.
	if got := a.Restrict([]string{"g9", "g2", "g1"}); !slices.Equal(got, []string{"g1", "g2"}) {
		t.Fatalf("Restrict = %v", got)
	}
}

func verifiedRun(twinID uuid.UUID, at time.Time, tests []emulation.TestChange, controls []emulation.ControlChange) emulation.Run {
	return emulation.Run{
		ID: uuid.New(), TwinID: twinID, CreatedAt: at, FinishedAt: &at,
		Verification: &emulation.Verification{Status: emulation.VerifyCompleted, Tests: tests, Controls: controls},
	}
}

func TestProvenFixes(t *testing.T) {
	tw := uuid.New()
	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	first := verifiedRun(tw, t0,
		[]emulation.TestChange{
			{TestGUID: "g1", TestName: "Dump LSASS", TechniqueID: "T1003", Before: emulation.OutcomeMissed, After: emulation.OutcomeBlocked, Improved: true, Fixes: []string{"CD-A"}},
			{TestGUID: "g2", TestName: "Still missed", Before: emulation.OutcomeMissed, After: emulation.OutcomeMissed, Fixes: []string{"CD-B"}},
			{TestGUID: "g3", TestName: "Now logged", Before: emulation.OutcomeMissed, After: emulation.OutcomeLogged, NowLogged: true, Fixes: []string{"CD-C"}},
		},
		[]emulation.ControlChange{
			{ControlID: "CD-A", Title: "LSA protection", Automated: true, Before: "fail", After: "pass"},
			{ControlID: "CD-D", Title: "Twin only", Automated: true, Before: "fail", After: "pass"},
		})
	// A later run re-ran g1 and the fix did not hold.
	second := verifiedRun(tw, t0.Add(48*time.Hour),
		[]emulation.TestChange{{TestGUID: "g1", Before: emulation.OutcomeMissed, After: emulation.OutcomeMissed, Fixes: []string{"CD-A"}}}, nil)
	// An incomplete verification proves nothing.
	broken := verifiedRun(tw, t0.Add(72*time.Hour),
		[]emulation.TestChange{{TestGUID: "g9", Improved: true, After: emulation.OutcomeBlocked, Fixes: []string{"CD-Z"}}}, nil)
	broken.Verification.Status = emulation.VerifyFailed

	got := ProvenFixes([]emulation.Run{second, first, broken})
	ids := []string{}
	for _, p := range got {
		ids = append(ids, p.ControlID)
	}
	if !slices.Equal(ids, []string{"CD-A", "CD-C", "CD-D"}) {
		t.Fatalf("proven = %v", ids)
	}
	a := got[0]
	if a.Proof != "attack" || !slices.Equal(a.TestGUIDs(), []string{"g1"}) || a.Title != "LSA protection" {
		t.Fatalf("CD-A = %+v", a)
	}
	if !a.LastValidatedAt.Equal(t0) || a.LastValidatedRun != first.ID {
		t.Fatalf("last validated = %v %v", a.LastValidatedAt, a.LastValidatedRun)
	}
	if a.LastCheck == nil || a.LastCheck.RunID != second.ID || a.LastCheck.Held {
		t.Fatalf("last check = %+v, want the later run, not held", a.LastCheck)
	}
	if d := got[2]; d.Proof != "twin" || d.Retestable() {
		t.Fatalf("twin-only proof = %+v", d)
	}

	changes := []compliance.Change{
		{ControlID: "CD-A", Before: compliance.StatusPass, After: compliance.StatusFail},
		{ControlID: "CD-X", Before: compliance.StatusPass, After: compliance.StatusFail},
		{ControlID: "CD-C", Before: compliance.StatusFail, After: compliance.StatusPass},
	}
	undone := Undone(changes, got)
	if len(undone) != 1 || undone[0].ControlID != "CD-A" || Regressed(changes) != 2 {
		t.Fatalf("undone = %+v", undone)
	}
	if tests := ProvingTestsFor(got, []string{"CD-C", "CD-A", "CD-D"}); !slices.Equal(tests, []string{"g1", "g3"}) {
		t.Fatalf("ProvingTestsFor = %v", tests)
	}
}
