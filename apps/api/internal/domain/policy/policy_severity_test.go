package policy

import (
	"testing"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

// TestSeverityFloorEnumMatchesDomain is the guard against drift: every value the
// policy accepts must be one the severity code can rank, and vice versa. If this
// fails, an organisation could set a floor the notifier does not understand, or a
// severity the notifier emits could never be selected.
func TestSeverityFloorEnumMatchesDomain(t *testing.T) {
	for _, allowed := range Schema[KeyNotifySeverityFloor].Allowed {
		if !organization.IsKnownNotificationSeverity(allowed) {
			t.Errorf("policy accepts severity %q that the notifier cannot rank", allowed)
		}
	}

	for _, severity := range NotificationSeverities {
		if !organization.IsKnownNotificationSeverity(severity) {
			t.Errorf("policy lists %q which the notifier does not know", severity)
		}
	}

	// Every severity the notifier defines must be selectable as a floor.
	for _, s := range []organization.NotificationSeverity{
		organization.SeverityInfo,
		organization.SeverityWarning,
		organization.SeverityCritical,
	} {
		found := false
		for _, allowed := range Schema[KeyNotifySeverityFloor].Allowed {
			if allowed == string(s) {
				found = true

				break
			}
		}
		if !found {
			t.Errorf("severity %q is not accepted as a floor", s)
		}
	}
}

// TestSeverityFloorDefaultIsValid proves the schema default itself passes the
// policy's own validator — the same invariant every other key is held to.
func TestSeverityFloorDefaultIsValid(t *testing.T) {
	if err := Validate(KeyNotifySeverityFloor, Schema[KeyNotifySeverityFloor].Default); err != nil {
		t.Fatalf("default for notify_severity_floor is not valid: %v", err)
	}
}
