package permission

import "sort"

// ActionInfo describes one base org-scoped action for the permission catalog.
type ActionInfo struct {
	Action Action
	Scope  string
	Access AccessLevel
}

// ActionSetInfo describes one aggregate action and the roles whose defaults
// cover every member action.
type ActionSetInfo struct {
	Action  Action
	Members []Action
	Roles   []string
}

// RoleDefaults is the cumulative default grant set for one role.
type RoleDefaults struct {
	Role   string
	Grants ScopedPermissions
}

// Catalog is the server-derived description of org permissions. The client
// renders it; it must never reconstruct the same table from role names.
type Catalog struct {
	Roles        []string
	Actions      []ActionInfo
	ActionSets   []ActionSetInfo
	RoleDefaults []RoleDefaults
}

var roleLadder = []string{"viewer", "operator", "admin", "super_admin"}

// RoleLadder returns the org roles in increasing authority order.
func RoleLadder() []string {
	out := make([]string, len(roleLadder))
	copy(out, roleLadder)
	return out
}

// AllActions returns every base org-scoped action, sorted by name. Instance and
// personal actions are excluded because they are not org permissions.
func AllActions() []Action {
	out := make([]Action, 0, len(actionScope))
	for action := range actionScope {
		out = append(out, action)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// AllActionSets returns every aggregate action, sorted by name.
func AllActionSets() []Action {
	out := make([]Action, 0, len(actionSets))
	for action := range actionSets {
		out = append(out, action)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

// BuildCatalog assembles the org permission catalog from the same tables the
// evaluator uses.
func BuildCatalog() Catalog {
	roles := RoleLadder()

	actions := make([]ActionInfo, 0, len(actionScope))
	for _, action := range AllActions() {
		actions = append(actions, ActionInfo{
			Action: action,
			Scope:  RequiredScope(action),
			Access: RequiredAccess(action),
		})
	}

	actionSetsOut := make([]ActionSetInfo, 0, len(actionSets))
	for _, aggregate := range AllActionSets() {
		members := ExpandAction(aggregate)
		actionSetsOut = append(actionSetsOut, ActionSetInfo{
			Action:  aggregate,
			Members: members,
			Roles:   rolesCovering(members, roles),
		})
	}

	defaults := make([]RoleDefaults, 0, len(roles))
	for _, role := range roles {
		grants := DefaultScopesForRole(role)
		sort.Slice(grants, func(i, j int) bool {
			if grants[i].Action != grants[j].Action {
				return grants[i].Action < grants[j].Action
			}
			return grants[i].Scope < grants[j].Scope
		})
		defaults = append(defaults, RoleDefaults{Role: role, Grants: grants})
	}

	return Catalog{
		Roles:        roles,
		Actions:      actions,
		ActionSets:   actionSetsOut,
		RoleDefaults: defaults,
	}
}

// rolesCovering reports which roles grant every member action at that action's
// own wildcard scope.
func rolesCovering(members []Action, roles []string) []string {
	out := make([]string, 0, len(roles))
	for _, role := range roles {
		eval := NewEvaluator(role, nil)
		covered := true
		for _, action := range members {
			prefix := RequiredScope(action)
			if prefix == "" || !eval.Grants(action, WildcardScope(prefix)) {
				covered = false
				break
			}
		}
		if covered {
			out = append(out, role)
		}
	}
	return out
}
