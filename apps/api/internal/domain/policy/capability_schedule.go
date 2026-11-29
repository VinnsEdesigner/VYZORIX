package policy

import (
	"fmt"
	"sort"
	"time"
)

// CapabilitySchedule says when a capability is switched off for an organisation.
//
// A capability is either disabled forever, or disabled during windows of the week.
// The schedule is evaluated at request time, so "off from 18:00 to 06:00" actually
// refuses then and allows afterwards — a stored flag with no clock would be a
// setting that lies.
type CapabilitySchedule struct {
	Mode    string           `json:"mode"`
	Zone    string           `json:"zone,omitempty"`
	Windows []ScheduleWindow `json:"windows"`
}

// ScheduleWindow is a recurring daily period, in minutes from midnight, on one or
// more weekdays. Start > End means it wraps past midnight (22:00–06:00).
type ScheduleWindow struct {
	// Days are the weekdays the window begins on, 0=Sunday .. 6=Saturday.
	Days []int `json:"days"`
	// StartMinute and EndMinute are minutes from midnight, 0..1440.
	StartMinute int `json:"startMinute"`
	EndMinute   int `json:"endMinute"`
}

// Schedule mode values.
const (
	ScheduleForever  = "forever"
	ScheduleWindowed = "windowed"
)

// IsKnownScheduleMode reports whether mode is accepted.
func IsKnownScheduleMode(mode string) bool {
	return mode == ScheduleForever || mode == ScheduleWindowed
}

// ValidateSchedule rejects a schedule that cannot be evaluated. It is the guard
// the policy write path runs, so a malformed window is refused at the edge rather
// than becoming a capability nobody can explain.
func ValidateSchedule(s CapabilitySchedule) error {
	if !IsKnownScheduleMode(s.Mode) {
		return fmt.Errorf("%w: schedule mode must be forever or windowed", ErrValidation)
	}

	if s.Mode == ScheduleForever {
		return nil
	}

	if len(s.Windows) == 0 {
		return fmt.Errorf("%w: a windowed schedule needs at least one window", ErrValidation)
	}

	if s.Zone != "" {
		if _, err := time.LoadLocation(s.Zone); err != nil {
			return fmt.Errorf("%w: unknown time zone %q", ErrValidation, s.Zone)
		}
	}

	for _, w := range s.Windows {
		if err := w.validate(); err != nil {
			return err
		}
	}

	return nil
}

func (w ScheduleWindow) validate() error {
	if len(w.Days) == 0 {
		return fmt.Errorf("%w: a window needs at least one day", ErrValidation)
	}

	for _, day := range w.Days {
		if day < 0 || day > 6 {
			return fmt.Errorf("%w: weekday must be 0..6", ErrValidation)
		}
	}

	if w.StartMinute < 0 || w.StartMinute > 1440 || w.EndMinute < 0 || w.EndMinute > 1440 {
		return fmt.Errorf("%w: window minutes must be 0..1440", ErrValidation)
	}

	if w.StartMinute == w.EndMinute {
		return fmt.Errorf("%w: a window must have a start different from its end", ErrValidation)
	}

	return nil
}

// Active reports whether the capability is switched off at instant now.
//
// "forever" is always active. A windowed schedule is active when any window
// covers now, in the schedule's own time zone. A window whose start is after its
// end wraps past midnight, so it also covers the early hours of the following day
// for the days it was opened on.
func (s CapabilitySchedule) Active(now time.Time) bool {
	if s.Mode == ScheduleForever {
		return true
	}

	if s.Mode != ScheduleWindowed {
		return false
	}

	loc := time.UTC
	if s.Zone != "" {
		if loaded, err := time.LoadLocation(s.Zone); err == nil {
			loc = loaded
		}
	}

	local := now.In(loc)
	weekday := int(local.Weekday())
	minute := local.Hour()*60 + local.Minute()

	for _, w := range s.Windows {
		if w.covers(weekday, minute) {
			return true
		}
	}

	return false
}

// covers reports whether the window covers the given weekday and minute.
func (w ScheduleWindow) covers(weekday, minute int) bool {
	if w.StartMinute < w.EndMinute {
		// Same-day window, e.g. 09:00–17:00.
		return containsDay(w.Days, weekday) && minute >= w.StartMinute && minute < w.EndMinute
	}

	// Window wraps past midnight, e.g. 22:00–06:00. The evening half belongs to
	// the day it opened on; the morning half belongs to the day after.
	if minute >= w.StartMinute {
		return containsDay(w.Days, weekday)
	}

	if minute < w.EndMinute {
		return containsDay(w.Days, (weekday+6)%7)
	}

	return false
}

func containsDay(days []int, day int) bool {
	for _, d := range days {
		if d == day {
			return true
		}
	}

	return false
}

// CapabilitySchedules is the organisation's per-capability schedule map, keyed by
// permission action.
type CapabilitySchedules map[string]CapabilitySchedule

// DisabledAt returns the subset of scheduled actions that are switched off at now.
func (m CapabilitySchedules) DisabledAt(now time.Time) []string {
	out := make([]string, 0, len(m))

	for action, schedule := range m {
		if schedule.Active(now) {
			out = append(out, action)
		}
	}

	sort.Strings(out)

	return out
}
