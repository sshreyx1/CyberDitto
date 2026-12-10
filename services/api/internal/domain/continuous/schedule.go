// Package continuous holds the pure rules behind continuous validation
// (docs/adr/0026): when a machine's scheduled read-only scan is next due,
// what a standing authorisation may and may not allow, which fixes a twin
// has proved and by which tests, and which of them a new scan undid.
package continuous

import (
	"errors"
	"fmt"
	"strings"
	"time"
	// Schedules are kept in the machine owner's time zone; the zone
	// database is embedded so a container without /usr/share/zoneinfo
	// still resolves it.
	_ "time/tzdata"

	"github.com/google/uuid"
)

// Cadence is how often a scheduled scan runs.
type Cadence string

const (
	Daily  Cadence = "daily"
	Weekly Cadence = "weekly"
)

// ScanSchedule is a machine's read-only re-collection schedule.
type ScanSchedule struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	AssetID     uuid.UUID
	Cadence     Cadence
	// Weekday is only set for weekly schedules.
	Weekday *time.Weekday
	// MinuteOfDay is the local time of day the scan is due, in minutes
	// after midnight in Timezone.
	MinuteOfDay int
	Timezone    string
	Enabled     bool
	NextRunAt   time.Time
	LastRunAt   *time.Time
	// LastResult is what happened the last time it was due: "queued", or
	// why no scan was queued.
	LastResult string
	CreatedBy  uuid.UUID
	UpdatedBy  uuid.UUID
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ErrInvalidSchedule wraps every reason a schedule is refused.
var ErrInvalidSchedule = errors.New("invalid schedule")

// ParseTimeOfDay reads "HH:MM" (24-hour) as minutes after midnight.
func ParseTimeOfDay(s string) (int, error) {
	t, err := time.Parse("15:04", strings.TrimSpace(s))
	if err != nil {
		return 0, fmt.Errorf("%w: time must be HH:MM (24-hour)", ErrInvalidSchedule)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// FormatTimeOfDay is the inverse of ParseTimeOfDay.
func FormatTimeOfDay(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

// Validate checks the schedule's own fields and returns its location.
func (s ScanSchedule) Validate() (*time.Location, error) {
	switch s.Cadence {
	case Daily:
		if s.Weekday != nil {
			return nil, fmt.Errorf("%w: a daily schedule has no weekday", ErrInvalidSchedule)
		}
	case Weekly:
		if s.Weekday == nil || *s.Weekday < time.Sunday || *s.Weekday > time.Saturday {
			return nil, fmt.Errorf("%w: a weekly schedule needs a weekday", ErrInvalidSchedule)
		}
	default:
		return nil, fmt.Errorf("%w: cadence must be daily or weekly", ErrInvalidSchedule)
	}
	if s.MinuteOfDay < 0 || s.MinuteOfDay >= 24*60 {
		return nil, fmt.Errorf("%w: time of day out of range", ErrInvalidSchedule)
	}
	tz := s.Timezone
	if tz == "" {
		tz = "UTC"
	}
	if len(tz) > 64 || strings.ContainsAny(tz, " \t\r\n") {
		return nil, fmt.Errorf("%w: unknown time zone", ErrInvalidSchedule)
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		return nil, fmt.Errorf("%w: unknown time zone %q", ErrInvalidSchedule, tz)
	}
	return loc, nil
}

// Next is the first time strictly after `after` the schedule is due. A
// local time that a daylight-saving change skips is moved forward by the
// gap, as time.Date does.
func (s ScanSchedule) Next(after time.Time) (time.Time, error) {
	loc, err := s.Validate()
	if err != nil {
		return time.Time{}, err
	}
	local := after.In(loc)
	h, m := s.MinuteOfDay/60, s.MinuteOfDay%60
	// Eight days covers every weekly slot, with room for the slot today
	// having already passed.
	for d := 0; d <= 8; d++ {
		day := local.AddDate(0, 0, d)
		cand := time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, loc)
		if !cand.After(after) {
			continue
		}
		if s.Cadence == Weekly && cand.Weekday() != *s.Weekday {
			continue
		}
		return cand.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("%w: no next run found", ErrInvalidSchedule)
}
