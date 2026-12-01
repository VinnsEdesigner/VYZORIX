package organization

import (
	"testing"

	orgdomain "github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/organization"
)

func TestSettingsPreferenceChanges(t *testing.T) {
	before := &orgdomain.OrganizationSettings{
		Theme:      "dark",
		Timezone:   "UTC",
		DateFormat: "YYYY-MM-DD",
		WeekStart:  "monday",
	}

	t.Run("reports only the fields that changed", func(t *testing.T) {
		after := *before
		after.Timezone = "Europe/Berlin"

		changes := settingsPreferenceChanges(before, &after)
		if len(changes) != 1 {
			t.Fatalf("got %d changes, want 1: %+v", len(changes), changes)
		}
		change := changes[0]
		if change.Key != "timezone" || change.Old != "UTC" || change.New != "Europe/Berlin" {
			t.Fatalf("unexpected change: %+v", change)
		}
	})

	t.Run("an untouched form reports nothing", func(t *testing.T) {
		if changes := settingsPreferenceChanges(before, before); len(changes) != 0 {
			t.Fatalf("got %d changes, want 0", len(changes))
		}
	})

	t.Run("a missing snapshot reports nothing", func(t *testing.T) {
		if changes := settingsPreferenceChanges(nil, before); len(changes) != 0 {
			t.Fatalf("got %d changes, want 0", len(changes))
		}
	})
}
