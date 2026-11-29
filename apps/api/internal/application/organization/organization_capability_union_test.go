package organization

import (
	"testing"
	"time"

	"github.com/VinnsEdesigner/vyzorix/apps/api/internal/domain/policy"
)

// TestDisabledCapabilitiesFromIsAUnion proves the rule the guard and the
// capability report both rely on: a capability is off when the permanent list says
// so, or when its schedule is active at the given instant.
func TestDisabledCapabilitiesFromIsAUnion(t *testing.T) {
	resolved := map[string]Resolved{
		policy.KeyDisabledCapabilities: {Value: []any{"command.execute"}},
		policy.KeyCapabilitySchedules: {Value: map[string]any{
			"usb.attach": map[string]any{"mode": "forever"},
			"shell.execute": map[string]any{
				"mode": "windowed",
				"windows": []any{
					map[string]any{"days": []any{1}, "startMinute": 180, "endMinute": 240},
				},
			},
		}},
	}

	mondayAt3 := time.Date(2026, 3, 2, 3, 30, 0, 0, time.UTC)
	mondayAtNoon := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)

	at3 := DisabledCapabilitiesFrom(resolved, mondayAt3)
	for _, want := range []string{"command.execute", "usb.attach", "shell.execute"} {
		if !hasAction(at3, want) {
			t.Errorf("at 03:30 Monday, %s should be off; got %v", want, at3)
		}
	}

	atNoon := DisabledCapabilitiesFrom(resolved, mondayAtNoon)
	if hasAction(atNoon, "shell.execute") {
		t.Errorf("shell.execute should be available at noon; got %v", atNoon)
	}
	if !hasAction(atNoon, "usb.attach") {
		t.Errorf("a forever schedule must stay off; got %v", atNoon)
	}
	if !hasAction(atNoon, "command.execute") {
		t.Errorf("the permanent list must stay off; got %v", atNoon)
	}
}

// TestDisabledCapabilitiesFromEmptyIsEmpty keeps the common case honest: nothing
// configured means nothing disabled, so the console advertises the full set.
func TestDisabledCapabilitiesFromEmptyIsEmpty(t *testing.T) {
	if got := DisabledCapabilitiesFrom(map[string]Resolved{}, time.Now()); len(got) != 0 {
		t.Fatalf("expected nothing disabled, got %v", got)
	}
}

func hasAction(list []string, action string) bool {
	for _, item := range list {
		if item == action {
			return true
		}
	}

	return false
}
