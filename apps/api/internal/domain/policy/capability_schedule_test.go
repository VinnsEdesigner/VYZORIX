package policy

import (
	"testing"
	"time"
)

func at(y int, m time.Month, d, hour, min int) time.Time {
	return time.Date(y, m, d, hour, min, 0, 0, time.UTC)
}

// TestScheduleForeverIsAlwaysActive is the "disable forever" case.
func TestScheduleForeverIsAlwaysActive(t *testing.T) {
	s := CapabilitySchedule{Mode: ScheduleForever}

	for _, now := range []time.Time{at(2026, 3, 1, 0, 0), at(2026, 3, 1, 12, 0), at(2026, 7, 4, 23, 59)} {
		if !s.Active(now) {
			t.Errorf("a forever schedule must be active at %v", now)
		}
	}
}

// TestScheduleSameDayWindow covers a plain 09:00–17:00 window on a weekday.
func TestScheduleSameDayWindow(t *testing.T) {
	// Monday 2026-03-02.
	s := CapabilitySchedule{
		Mode:    ScheduleWindowed,
		Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 9 * 60, EndMinute: 17 * 60}},
	}

	tests := []struct {
		now  time.Time
		name string
		want bool
	}{
		{name: "before the window", now: at(2026, 3, 2, 8, 59), want: false},
		{name: "at the start", now: at(2026, 3, 2, 9, 0), want: true},
		{name: "inside", now: at(2026, 3, 2, 12, 0), want: true},
		{name: "just before the end", now: at(2026, 3, 2, 16, 59), want: true},
		{name: "at the end is already outside", now: at(2026, 3, 2, 17, 0), want: false},
		{name: "another weekday", now: at(2026, 3, 3, 12, 0), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.Active(tc.now); got != tc.want {
				t.Errorf("Active(%v) = %v, want %v", tc.now, got, tc.want)
			}
		})
	}
}

// TestScheduleWindowWrapsPastMidnight is the case that is easy to get wrong: a
// 22:00–06:00 Monday window also covers Tuesday's early hours.
func TestScheduleWindowWrapsPastMidnight(t *testing.T) {
	// Monday 2026-03-02; window opens Monday 22:00 and closes Tuesday 06:00.
	s := CapabilitySchedule{
		Mode:    ScheduleWindowed,
		Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 22 * 60, EndMinute: 6 * 60}},
	}

	tests := []struct {
		now  time.Time
		name string
		want bool
	}{
		{name: "Monday before it opens", now: at(2026, 3, 2, 21, 59), want: false},
		{name: "Monday after it opens", now: at(2026, 3, 2, 22, 0), want: true},
		{name: "Monday late", now: at(2026, 3, 2, 23, 59), want: true},
		{name: "Tuesday early, still inside", now: at(2026, 3, 3, 5, 59), want: true},
		{name: "Tuesday at the close", now: at(2026, 3, 3, 6, 0), want: false},
		{name: "Tuesday evening, not reopened", now: at(2026, 3, 3, 22, 0), want: false},
		{name: "Sunday early is not Monday's window", now: at(2026, 3, 1, 5, 0), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := s.Active(tc.now); got != tc.want {
				t.Errorf("Active(%v) = %v, want %v", tc.now, got, tc.want)
			}
		})
	}
}

// TestScheduleHonoursZone proves a window is read in the organisation's own clock,
// not the server's: 22:00 in Berlin is 21:00 UTC in winter.
func TestScheduleHonoursZone(t *testing.T) {
	s := CapabilitySchedule{
		Mode:    ScheduleWindowed,
		Zone:    "Europe/Berlin",
		Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 22 * 60, EndMinute: 23 * 60}},
	}

	// 20:30 UTC is 21:30 Berlin (CET, +1) — before the window.
	if s.Active(at(2026, 3, 2, 20, 30)) {
		t.Error("21:30 Berlin is before a 22:00 window")
	}

	// 21:30 UTC is 22:30 Berlin — inside.
	if !s.Active(at(2026, 3, 2, 21, 30)) {
		t.Error("22:30 Berlin is inside a 22:00–23:00 window")
	}
}

// TestValidateSchedule is the write-time guard: a malformed schedule is refused
// rather than becoming a capability nobody can explain.
func TestValidateSchedule(t *testing.T) {
	tests := []struct {
		name    string
		sched   CapabilitySchedule
		wantErr bool
	}{
		{name: "forever is valid", sched: CapabilitySchedule{Mode: ScheduleForever}},
		{
			name:  "a windowed schedule with a window is valid",
			sched: CapabilitySchedule{Mode: ScheduleWindowed, Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 540, EndMinute: 1020}}},
		},
		{name: "unknown mode", sched: CapabilitySchedule{Mode: "sometimes"}, wantErr: true},
		{name: "windowed with no windows", sched: CapabilitySchedule{Mode: ScheduleWindowed}, wantErr: true},
		{
			name:    "zero-length window",
			sched:   CapabilitySchedule{Mode: ScheduleWindowed, Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 600, EndMinute: 600}}},
			wantErr: true,
		},
		{
			name:    "weekday out of range",
			sched:   CapabilitySchedule{Mode: ScheduleWindowed, Windows: []ScheduleWindow{{Days: []int{7}, StartMinute: 0, EndMinute: 60}}},
			wantErr: true,
		},
		{
			name:    "window with no days",
			sched:   CapabilitySchedule{Mode: ScheduleWindowed, Windows: []ScheduleWindow{{StartMinute: 0, EndMinute: 60}}},
			wantErr: true,
		},
		{
			name:    "unknown zone",
			sched:   CapabilitySchedule{Mode: ScheduleWindowed, Zone: "Mars/Olympus", Windows: []ScheduleWindow{{Days: []int{1}, StartMinute: 0, EndMinute: 60}}},
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateSchedule(tc.sched)
			if tc.wantErr && err == nil {
				t.Fatal("expected the schedule to be refused")
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected the schedule to be valid: %v", err)
			}
		})
	}
}
