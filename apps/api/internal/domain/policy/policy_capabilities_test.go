package policy

import (
	"slices"
	"testing"
)

// TestEverySwitchableCapabilityIsAKnownAction is the guard against a switch that
// silently does nothing. A capability an organisation can turn off must be an
// action the permission engine actually defines, or the guard would never match
// it and the setting would be a lie.
func TestEverySwitchableCapabilityIsAKnownAction(t *testing.T) {
	known := map[string]bool{
		"devices.shell.write":        true,
		"devices.usb.write":          true,
		"devices.commands.write":     true,
		"devices.notifications.read": true,
	}

	for _, cap := range SwitchableCapabilities {
		if !known[cap] {
			t.Errorf("switchable capability %q is not a known permission action", cap)
		}
	}

	// pty is not an action: the terminal and its recordings are gated on
	// devices.shell.write. Including it would create a switch that never fires.
	if slices.Contains(SwitchableCapabilities, "pty") {
		t.Error("pty must not be switchable: it is not a permission action")
	}
}
