package organization

import "testing"

// TestEventSeverityMapping is N2: the mapping is one table, and every event type
// the product emits has a severity.
func TestEventSeverityMapping(t *testing.T) {
	tests := []struct {
		eventType string
		want      NotificationSeverity
	}{
		{"threshold_breach", SeverityCritical},
		{"device_offline", SeverityCritical},
		{"error", SeverityCritical},
		{"command_failed", SeverityCritical},
		{"update_available", SeverityWarning},
		{"registration_request", SeverityWarning},
		{"device_online", SeverityInfo},
	}

	for _, tc := range tests {
		if got := EventSeverity(tc.eventType); got != tc.want {
			t.Errorf("EventSeverity(%q) = %q, want %q", tc.eventType, got, tc.want)
		}
	}
}

// TestEventSeverityUnknownIsInfo proves an event type added later is treated as
// the least severe, so it is delivered by default rather than silently swallowed
// by a floor.
func TestEventSeverityUnknownIsInfo(t *testing.T) {
	if got := EventSeverity("some_new_event"); got != SeverityInfo {
		t.Errorf("an unknown event type must map to info, got %q", got)
	}
}

// TestMeetsSeverityFloor is N4: the floor suppresses and never escalates.
func TestMeetsSeverityFloor(t *testing.T) {
	tests := []struct {
		name  string
		event NotificationSeverity
		floor string
		want  bool
	}{
		{name: "no floor delivers everything", event: SeverityInfo, floor: "", want: true},
		{name: "critical floor drops info", event: SeverityInfo, floor: "critical", want: false},
		{name: "critical floor drops warning", event: SeverityWarning, floor: "critical", want: false},
		{name: "critical floor delivers critical", event: SeverityCritical, floor: "critical", want: true},
		{name: "warning floor delivers critical", event: SeverityCritical, floor: "warning", want: true},
		{name: "warning floor drops info", event: SeverityInfo, floor: "warning", want: false},
		{name: "info floor delivers everything", event: SeverityInfo, floor: "info", want: true},
		{name: "case is ignored", event: SeverityCritical, floor: "CRITICAL", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MeetsSeverityFloor(tc.event, tc.floor); got != tc.want {
				t.Errorf("MeetsSeverityFloor(%q, %q) = %v, want %v", tc.event, tc.floor, got, tc.want)
			}
		})
	}
}

// TestIsKnownNotificationSeverity backs the policy schema enum: the setting and
// this package must not disagree about what a severity is.
func TestIsKnownNotificationSeverity(t *testing.T) {
	for _, s := range []string{"info", "warning", "critical", "Warning", " CRITICAL "} {
		if !IsKnownNotificationSeverity(s) {
			t.Errorf("%q should be a known severity", s)
		}
	}
	for _, s := range []string{"", "debug", "fatal", "high"} {
		if IsKnownNotificationSeverity(s) {
			t.Errorf("%q must not be a known severity", s)
		}
	}
}
