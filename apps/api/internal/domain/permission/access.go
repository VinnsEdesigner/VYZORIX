package permission

import "sort"

// AccessLevel is the privilege an action requires, compared against a bearer
// credential's coarse scope.
//
// The table is explicit rather than derived from the action name: a suffix check
// silently made command.execute, shell.execute, usb.attach, keys.manage and
// device.assign un-grantable. An unclassified action is AccessAdmin (fail
// closed).
type AccessLevel int

const (
	// AccessRead observes state; AccessWrite changes it; AccessAdmin is
	// destructive or privileged. Privilege is monotonic.
	AccessRead AccessLevel = iota + 1
	AccessWrite
	AccessAdmin
)

func (a AccessLevel) String() string {
	switch a {
	case AccessRead:
		return "read"
	case AccessWrite:
		return "write"
	case AccessAdmin:
		return "admin"
	default:
		return "unknown"
	}
}

// Satisfies reports whether this level permits an action requiring need.
func (a AccessLevel) Satisfies(need AccessLevel) bool {
	if a < AccessRead || need < AccessRead {
		return false
	}
	return a >= need
}

// nonResourceAccess classifies the personal and bootstrap actions, which are not
// organisation resources and therefore have no entry in resourceByAction.
var nonResourceAccess = map[Action]AccessLevel{
	ActionOrgList:        AccessAdmin,
	ActionOrgCreate:      AccessAdmin,
	ActionAccountRead:    AccessRead,
	ActionAccountWrite:   AccessWrite,
	ActionInvitationRead: AccessRead,
}

// nonResourceScope gives the personal and bootstrap actions their scope prefix.
var nonResourceScope = map[Action]string{
	ActionOrgList:        ScopeInstance,
	ActionOrgCreate:      ScopeInstance,
	ActionAccountRead:    ScopePersonal,
	ActionAccountWrite:   ScopePersonal,
	ActionInvitationRead: ScopePersonal,
}

// RequiredScope returns the resource scope prefix an action acts on. An unknown
// action returns "" — callers must treat that as unmatchable (fail closed).
func RequiredScope(a Action) string {
	if resource, ok := ResourceForAction(a); ok {
		return resourceScope[resource]
	}
	return nonResourceScope[a]
}

// RequiredAccess returns the level an action requires; unknown is AccessAdmin.
func RequiredAccess(a Action) AccessLevel {
	if level, ok := LevelForAction(a); ok {
		if override, ok := actionAccessOverrides[a]; ok {
			return override
		}
		switch level {
		case LevelRead:
			return AccessRead
		case LevelWrite:
			return AccessWrite
		case LevelDelete:
			return AccessAdmin
		}
	}
	if level, ok := nonResourceAccess[a]; ok {
		return level
	}
	return AccessAdmin
}

// SatisfiedBy reports whether a coarse scope (read/write/admin) permits a.
func SatisfiedBy(scope string, a Action) bool {
	have, ok := parseAccess(scope)
	if !ok {
		return false
	}
	return have.Satisfies(RequiredAccess(a))
}

// parseAccess maps a coarse scope name to its access level.
func parseAccess(scope string) (AccessLevel, bool) {
	switch scope {
	case "read":
		return AccessRead, true
	case "write":
		return AccessWrite, true
	case "admin":
		return AccessAdmin, true
	default:
		return 0, false
	}
}

// HighestAccess returns the strongest level among the given scopes, and whether
// any scope was recognised.
func HighestAccess(scopes []string) (AccessLevel, bool) {
	var highest AccessLevel
	recognised := false
	for _, s := range scopes {
		if level, ok := parseAccess(s); ok {
			recognised = true
			if level > highest {
				highest = level
			}
		}
	}
	return highest, recognised
}

// ScopesSatisfy reports whether any of the scopes permits a; the strongest wins.
func ScopesSatisfy(scopes []string, a Action) bool {
	have, ok := HighestAccess(scopes)
	if !ok {
		return false
	}
	return have.Satisfies(RequiredAccess(a))
}

// OrgScopedActions lists every action whose resource is organisation-scoped.
// It is the set a coarse read/write/admin grant may address.
func OrgScopedActions() []Action {
	out := make([]Action, 0, 16)
	for _, spec := range ResourceSpecs() {
		if spec.Scope != ScopeOrg {
			continue
		}
		for _, level := range spec.Levels {
			out = append(out, Action(string(spec.Resource)+"."+string(level)))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
