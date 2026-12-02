package permission

import "testing"

// TestActionAccessClassifiesEveryAction guards the table's completeness: every
// catalog action and every personal/bootstrap action must have a classification,
// so a new action cannot silently fall back to AccessAdmin.
func TestActionAccessClassifiesEveryAction(t *testing.T) {
	all := append(AllActions(), ActionOrgList, ActionOrgCreate,
		ActionAccountRead, ActionAccountWrite, ActionInvitationRead)

	for _, a := range all {
		if _, ok := LevelForAction(a); !ok {
			if _, ok := nonResourceAccess[a]; !ok {
				t.Errorf("action %q has no access classification", a)
			}
		}
	}
}

// TestUnknownActionRequiresAdmin pins the fail-closed default.
func TestUnknownActionRequiresAdmin(t *testing.T) {
	if got := RequiredAccess(Action("totally.unknown")); got != AccessAdmin {
		t.Errorf("unknown action required %v, want admin (fail closed)", got)
	}
}

// TestScopesSatisfy is the core of the coarse-scope model: read sees, write
// changes, admin destroys — and privilege is monotonic.
func TestScopesSatisfy(t *testing.T) {
	cases := []struct {
		name   string
		scopes []string
		action Action
		want   bool
	}{
		// Read.
		{"read may read devices", []string{"read"}, ActionDevicesRead, true},
		{"read may not write devices", []string{"read"}, ActionDevicesWrite, false},
		{"read may not delete devices", []string{"read"}, ActionDevicesDelete, false},

		// Write.
		{"write may read", []string{"write"}, ActionDevicesRead, true},
		{"write may write", []string{"write"}, ActionDevicesWrite, true},
		{"write may not delete", []string{"write"}, ActionDevicesDelete, false},

		// Admin.
		{"admin may read", []string{"admin"}, ActionDevicesRead, true},
		{"admin may write", []string{"admin"}, ActionDevicesWrite, true},
		{"admin may delete", []string{"admin"}, ActionDevicesDelete, true},

		// The bug this table fixes: verbs other than .read/.write were never
		// grantable by the old suffix check.
		{"write may execute a command", []string{"write"}, ActionDevicesCommandsWrite, true},
		{"write may not attach usb", []string{"write"}, ActionDevicesUSBWrite, false},
		{"admin may attach usb", []string{"admin"}, ActionDevicesUSBWrite, true},
		{"admin may open a shell", []string{"admin"}, ActionDevicesShellWrite, true},
		{"write may not open a shell", []string{"write"}, ActionDevicesShellWrite, false},
		{"admin may manage keys", []string{"admin"}, ActionSettingsWrite, true},
		{"write may not manage keys", []string{"write"}, ActionSettingsWrite, false},
		{"admin may assign devices", []string{"admin"}, ActionDevicesAssignmentWrite, true},
		{"write may not assign devices", []string{"write"}, ActionDevicesAssignmentWrite, false},

		// Multiple scopes: the strongest decides.
		{"read+admin is admin", []string{"read", "admin"}, ActionDevicesDelete, true},
		{"read+write is write", []string{"read", "write"}, ActionDevicesCommandsWrite, true},

		// Unknown or empty scopes grant nothing.
		{"unknown scope grants nothing", []string{"superuser"}, ActionDevicesRead, false},
		{"no scopes grants nothing", nil, ActionDevicesRead, false},
		{"empty scope grants nothing", []string{""}, ActionDevicesRead, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ScopesSatisfy(tc.scopes, tc.action); got != tc.want {
				t.Errorf("ScopesSatisfy(%v, %s) = %v, want %v", tc.scopes, tc.action, got, tc.want)
			}
		})
	}
}

// TestServiceAccountActionLevels records a deliberate split: listing accounts is
// read-level, but writing them is admin, because minting or deleting a
// credential must never be something automation can do to itself.
func TestServiceAccountActionLevels(t *testing.T) {
	if RequiredAccess(ActionServiceAccountsRead) != AccessRead {
		t.Error("service_accounts.read should be read-level")
	}
	if RequiredAccess(ActionServiceAccountsWrite) != AccessAdmin {
		t.Error("service_accounts.write should require admin")
	}
	if !ScopesSatisfy([]string{"read"}, ActionServiceAccountsRead) {
		t.Error("a read token should be able to list service accounts")
	}
	if ScopesSatisfy([]string{"read"}, ActionServiceAccountsWrite) {
		t.Error("a read token must not mint a service account")
	}
	if ScopesSatisfy([]string{"write"}, ActionServiceAccountsWrite) {
		t.Error("even a write token must not mint a service account")
	}
}

// TestAccessLevelSatisfies pins the ordering and the invalid-input behaviour.
func TestAccessLevelSatisfies(t *testing.T) {
	if !AccessAdmin.Satisfies(AccessWrite) || !AccessAdmin.Satisfies(AccessRead) {
		t.Error("admin must satisfy write and read")
	}
	if !AccessWrite.Satisfies(AccessRead) {
		t.Error("write must satisfy read")
	}
	if AccessRead.Satisfies(AccessWrite) || AccessRead.Satisfies(AccessAdmin) {
		t.Error("read must not satisfy write or admin")
	}
	if (AccessLevel(0)).Satisfies(AccessRead) {
		t.Error("an unset level must satisfy nothing")
	}
}
