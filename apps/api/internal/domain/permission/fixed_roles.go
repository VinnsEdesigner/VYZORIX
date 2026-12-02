package permission

import "sort"

// FixedRoleScope is the breadth a fixed role is granted at.
type FixedRoleScope string

const (
	// ScopeOrgFixed covers the caller's organization only ("organizational" in
	// Grafana's UI). It never reaches beyond the org the credential is pinned to.
	ScopeOrgFixed FixedRoleScope = "organization"
	// ScopeAllFixed covers every resource the action can address. For a
	// single-org credential the reachable set is the same, but the grant is
	// expressed without the org narrowing, so it survives acting in another org.
	ScopeAllFixed FixedRoleScope = "all"
)

// FixedRole is a named bundle of scoped actions, in a Reader and Writer variant.
//
// Field order is fieldalignment-optimal (strings and the slice first, the
// 8-byte enum last), as elsewhere in the domain; the tags, not the order, define
// the meaning.
type FixedRole struct {
	// ID is the stable identifier stored on a token, e.g. "devices:writer".
	ID string
	// Group is the human grouping shown in the picker, e.g. "Devices".
	Group string
	// Actions are the concrete actions the role grants.
	Actions []Action
	// Access is the level this role grants: read for Reader, write for Writer.
	Access AccessLevel
}

// FixedRoleIDs is the catalog of fixed roles. Each group declares its reader
// actions once; the writer variant is the same set plus the write actions, so a
// Writer always supersedes its Reader (Grafana's ConcatPermissions pattern).
var fixedRoleCatalog = []FixedRole{
	{
		ID: "devices:reader", Group: "Devices", Access: AccessRead,
		Actions: []Action{
			ActionDevicesRead, ActionDevicesLogsRead, ActionDevicesTelemetryRead,
			ActionDevicesDiagnosticsRead, ActionDevicesCommandsRead,
			ActionDevicesNotificationsRead, ActionHostedAppsRead,
		},
	},
	{
		ID: "devices:writer", Group: "Devices", Access: AccessWrite,
		Actions: []Action{
			ActionDevicesRead, ActionDevicesLogsRead, ActionDevicesTelemetryRead,
			ActionDevicesDiagnosticsRead, ActionDevicesCommandsRead,
			ActionDevicesNotificationsRead, ActionHostedAppsRead,
			ActionDevicesWrite, ActionDevicesCommandsWrite,
		},
	},
	{
		ID: "telemetry:reader", Group: "Telemetry", Access: AccessRead,
		Actions: []Action{ActionDevicesTelemetryRead, ActionDevicesDiagnosticsRead},
	},
	{
		ID: "telemetry:writer", Group: "Telemetry", Access: AccessWrite,
		Actions: []Action{ActionDevicesTelemetryRead, ActionDevicesDiagnosticsRead, ActionDevicesTelemetryWrite},
	},
	{
		ID: "alerting:reader", Group: "Alerting", Access: AccessRead,
		Actions: []Action{ActionAlertsRead},
	},
	{
		ID: "alerting:writer", Group: "Alerting", Access: AccessWrite,
		Actions: []Action{ActionAlertsRead, ActionAlertsWrite},
	},
	{
		ID: "updates:reader", Group: "Updates", Access: AccessRead,
		Actions: []Action{ActionUpdatesRead},
	},
	{
		ID: "updates:writer", Group: "Updates", Access: AccessWrite,
		Actions: []Action{ActionUpdatesRead, ActionUpdatesWrite},
	},
	{
		ID: "annotations:reader", Group: "Annotations", Access: AccessRead,
		Actions: []Action{ActionAnnotationsRead},
	},
	{
		ID: "annotations:writer", Group: "Annotations", Access: AccessWrite,
		Actions: []Action{ActionAnnotationsRead, ActionAnnotationsWrite},
	},
	{
		ID: "settings:reader", Group: "Settings", Access: AccessRead,
		Actions: []Action{ActionSettingsRead, ActionProvisioningRead},
	},
	{
		ID: "settings:writer", Group: "Settings", Access: AccessWrite,
		Actions: []Action{ActionSettingsRead, ActionProvisioningRead, ActionSettingsWrite, ActionProvisioningWrite},
	},
	{
		ID: "members:reader", Group: "User administration", Access: AccessRead,
		Actions: []Action{ActionMembersRead},
	},
	{
		ID: "members:writer", Group: "User administration", Access: AccessWrite,
		Actions: []Action{ActionMembersRead, ActionMembersWrite},
	},
	{
		ID: "notifications:reader", Group: "Notifications", Access: AccessRead,
		Actions: []Action{ActionDevicesNotificationsRead},
	},
	{
		ID: "notifications:writer", Group: "Notifications", Access: AccessWrite,
		Actions: []Action{ActionDevicesNotificationsRead, ActionDevicesNotificationsWrite},
	},
}

// fixedRolesByID indexes the catalog once.
var fixedRolesByID = func() map[string]FixedRole {
	m := make(map[string]FixedRole, len(fixedRoleCatalog))
	for _, r := range fixedRoleCatalog {
		m[r.ID] = r
	}
	return m
}()

// FixedRoleByID returns a fixed role and whether it exists.
func FixedRoleByID(id string) (FixedRole, bool) {
	r, ok := fixedRolesByID[id]
	return r, ok
}

// FixedRoles returns the catalog, ordered by group then id, for the role picker.
func FixedRoles() []FixedRole {
	out := append([]FixedRole(nil), fixedRoleCatalog...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Group != out[j].Group {
			return out[i].Group < out[j].Group
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// FixedRoleGrant is one fixed role at one breadth — the unit a token stores.
type FixedRoleGrant struct {
	Role  string         `json:"role"`
	Scope FixedRoleScope `json:"scope"`
}

// IsValidFixedRoleGrant reports whether the role exists and the scope is known.
func IsValidFixedRoleGrant(g FixedRoleGrant) bool {
	if _, ok := FixedRoleByID(g.Role); !ok {
		return false
	}
	return g.Scope == ScopeOrgFixed || g.Scope == ScopeAllFixed
}

// ScopedPermissions expands a grant into concrete permissions.
//
// Each action is granted on its own resource prefix. Breadth changes which
// tenants the grant reaches, not the resource: scoping a device action to org:*
// would make it unmatchable.
func (g FixedRoleGrant) ScopedPermissions() ScopedPermissions {
	role, ok := FixedRoleByID(g.Role)
	if !ok {
		return nil
	}

	out := make(ScopedPermissions, 0, len(role.Actions))
	for _, action := range role.Actions {
		prefix := RequiredScope(action)
		if prefix == "" {
			continue
		}
		out = append(out, ScopedPermission{Action: action, Scope: WildcardScope(prefix)})
	}
	return out
}

// ValidOrgRole reports whether name is one of the organisation roles a token may
// act as. A token cannot be a super_admin: that role's extra authority is
// instance-scoped, which a bearer credential must never hold.
func ValidOrgRole(name string) bool {
	switch name {
	case "viewer", "operator", "admin":
		return true
	default:
		return false
	}
}

// OrgRoles returns the roles a token may be assigned, for the role picker.
func OrgRoles() []string {
	return []string{"viewer", "operator", "admin"}
}

// GrantableFixedRoles returns the fixed roles the evaluator may hand to a service
// account token: those whose every action it already holds.
//
// A token must never be a way to escalate. Without this, an operator who cannot
// delete devices could mint a token that can, and then use the token.
func (e *Evaluator) GrantableFixedRoles() []FixedRole {
	out := make([]FixedRole, 0, len(fixedRoleCatalog))
	for _, role := range fixedRoleCatalog {
		grantable := true
		for _, action := range role.Actions {
			// Each action is checked at the scope it acts on: devices.read is held
			// at devices:*, not org:*, so a single org wildcard would refuse every
			// device role and offer only the org-scoped readers.
			if !e.Grants(action, WildcardScope(RequiredScope(action))) {
				grantable = false
				break
			}
		}
		if grantable {
			out = append(out, role)
		}
	}

	return out
}

// GrantableOrgRoles returns the org roles the evaluator may hand to a token: the
// ones whose default permission set it already holds, so a token cannot be
// created with a role above its creator's.
func (e *Evaluator) GrantableOrgRoles() []string {
	out := make([]string, 0, len(OrgRoles()))
	for _, candidate := range OrgRoles() {
		grantable := true
		for _, perm := range DefaultScopesForRole(candidate) {
			if !e.Grants(perm.Action, perm.Scope) {
				grantable = false
				break
			}
		}
		if grantable {
			out = append(out, candidate)
		}
	}

	return out
}

// CanGrantFixedRole reports whether the evaluator may hand out the fixed role with
// this ID. Unknown IDs are refused: the catalog is the allow-list.
func (e *Evaluator) CanGrantFixedRole(id string) bool {
	for _, role := range e.GrantableFixedRoles() {
		if role.ID == id {
			return true
		}
	}

	return false
}
