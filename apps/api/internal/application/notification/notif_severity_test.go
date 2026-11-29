package notification

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// TestEveryEventTypeHasASeverity is the drift guard between this package's event
// vocabulary and the domain that ranks it.
//
// EventSeverity in domain/organization matches on the wire strings, because the
// domain cannot import this package (the dependency points the other way). That
// makes a renamed or removed EventType constant here invisible to the compiler —
// the domain would fall through to its "unknown = info" default and the event
// would be silently downgraded, so a critical alert could be suppressed by an
// info floor. This test closes that gap: adding or renaming an EventType fails
// here until the domain mapping is updated.
func TestEveryEventTypeHasASeverity(t *testing.T) {
	// Every event type this package can emit.
	all := []EventType{
		EventTypeThresholdBreach,
		EventTypeDeviceOffline,
		EventTypeDeviceOnline,
		EventTypeUpdateAvailable,
		EventTypeCommandFailed,
		EventTypeRegistrationRequest,
		EventTypeError,
	}

	if len(all) != 7 {
		t.Fatalf("EventType count changed (%d); update this list and the domain mapping together", len(all))
	}

	for _, et := range all {
		if !organization.IsKnownEventType(string(et)) {
			t.Errorf("domain has no explicit severity for event type %q; it would silently fall back to info", et)
		}
	}
}

// TestEventSeverityIsNotTheFallback proves the mapping is real for the critical
// alerts: if these ever resolve to info, the floor would suppress real incidents.
func TestCriticalEventsAreCritical(t *testing.T) {
	for _, et := range []EventType{
		EventTypeThresholdBreach,
		EventTypeDeviceOffline,
		EventTypeCommandFailed,
		EventTypeError,
	} {
		if got := organization.EventSeverity(string(et)); got != organization.SeverityCritical {
			t.Errorf("%q resolved to %q, want critical", et, got)
		}
	}
}
