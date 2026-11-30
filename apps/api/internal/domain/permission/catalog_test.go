package permission

import (
	"reflect"
	"sort"
	"testing"
)

// TestAllActionsMatchesScopeTable is the completeness guard: the catalog is
// derived from actionScope, so an action with no scope is not an org permission
// and must not appear, while every scoped action must appear exactly once.
func TestAllActionsMatchesScopeTable(t *testing.T) {
	want := make([]string, 0, len(actionScope))
	for action := range actionScope {
		want = append(want, string(action))
	}
	sort.Strings(want)

	got := make([]string, 0, len(AllActions()))
	for _, action := range AllActions() {
		got = append(got, string(action))
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("AllActions() = %v, want %v", got, want)
	}
}

func TestEveryCatalogActionIsClassified(t *testing.T) {
	for _, action := range AllActions() {
		if _, ok := actionAccess[action]; !ok {
			t.Errorf("%s has no access classification", action)
		}
		if RequiredScope(action) == "" {
			t.Errorf("%s has no scope", action)
		}
		if !ValidScope(WildcardScope(RequiredScope(action))) {
			t.Errorf("%s produces an invalid wildcard scope", action)
		}
	}
}

func TestRoleDefaultsReferenceCatalogActions(t *testing.T) {
	catalogActions := make(map[Action]struct{}, len(actionScope))
	for _, action := range AllActions() {
		catalogActions[action] = struct{}{}
	}

	for _, defaults := range BuildCatalog().RoleDefaults {
		for _, grant := range defaults.Grants {
			if _, ok := catalogActions[grant.Action]; !ok {
				t.Errorf("role %s grants %s, which is not an org-scoped catalog action", defaults.Role, grant.Action)
			}
			if !ValidScope(grant.Scope) {
				t.Errorf("role %s grants %s on invalid scope %q", defaults.Role, grant.Action, grant.Scope)
			}
			if grant.Scope != WildcardScope(RequiredScope(grant.Action)) {
				t.Errorf("role %s grants %s on %q, want wildcard %q",
					defaults.Role, grant.Action, grant.Scope, WildcardScope(RequiredScope(grant.Action)))
			}
		}
	}
}

func TestActionSetsReferenceCatalogActions(t *testing.T) {
	catalogActions := make(map[Action]struct{}, len(actionScope))
	for _, action := range AllActions() {
		catalogActions[action] = struct{}{}
	}

	for _, set := range BuildCatalog().ActionSets {
		if len(set.Members) == 0 {
			t.Errorf("action set %s has no members", set.Action)
		}
		for _, member := range set.Members {
			if _, ok := catalogActions[member]; !ok {
				t.Errorf("action set %s contains %s, which is not a catalog action", set.Action, member)
			}
		}
	}
}

func TestActionSetCoverage(t *testing.T) {
	cases := map[Action][]string{
		ActionSetDeviceManage:  {"admin", "super_admin"},
		ActionSetUpdateManage:  {"admin", "super_admin"},
		ActionSetMembersManage: {"admin", "super_admin"},
		ActionSetSettingsManage: {
			"admin", "super_admin",
		},
		ActionSetCommandManage: {"operator", "admin", "super_admin"},
		ActionSetShellManage:   {"admin", "super_admin"},
		ActionSetUsbManage:     {"admin", "super_admin"},
		ActionSetAppsManage:    {"operator", "admin", "super_admin"},
		ActionSetTelemetryManage: {
			"admin", "super_admin",
		},
		ActionSetObservability: {"viewer", "operator", "admin", "super_admin"},
		ActionSetInboxManage:   {"operator", "admin", "super_admin"},
	}

	got := make(map[Action][]string, len(cases))
	for _, set := range BuildCatalog().ActionSets {
		got[set.Action] = set.Roles
	}

	for action, want := range cases {
		if !reflect.DeepEqual(got[action], want) {
			t.Errorf("%s covered by %v, want %v", action, got[action], want)
		}
	}
}

func TestRoleLadderIsCumulative(t *testing.T) {
	for i := 1; i < len(roleLadder); i++ {
		higher := NewEvaluator(roleLadder[i], nil)
		for _, grant := range DefaultScopesForRole(roleLadder[i-1]) {
			if !higher.Grants(grant.Action, grant.Scope) {
				t.Errorf("%s does not include %s granted by %s",
					roleLadder[i], string(grant.Action)+"@"+grant.Scope, roleLadder[i-1])
			}
		}
	}
}
