package permission

// DefaultScopesForRole returns the scoped permissions a role grants by default.
// Mapping is by role name so this package stays dependency-free; the caller
// passes membership.Role (or another role string). Custom grants are added on
// top of these defaults by the user's permission evaluator.
func DefaultScopesForRole(roleName string) ScopedPermissions {
	viewer := grantsOf(
		ActionDevicesRead,
		ActionDevicesCommandsRead,
		ActionDevicesLogsRead,
		ActionDevicesTelemetryRead,
		ActionDevicesDiagnosticsRead,
		ActionDevicesNotificationsRead,
		ActionHostedAppsRead,
		ActionAlertsRead,
		ActionServiceAccountsRead,
		ActionAnnotationsRead,
		ActionUpdatesRead,
		ActionSettingsRead,
	)

	operator := grantsOf(
		ActionDevicesWrite,
		ActionDevicesCommandsWrite,
	)

	admin := grantsOf(
		ActionDevicesDelete,
		ActionDevicesAssignmentRead,
		ActionDevicesAssignmentWrite,
		ActionDevicesAssignmentDelete,
		ActionDevicesCommandsDelete,
		ActionDevicesShellRead,
		ActionDevicesShellWrite,
		ActionDevicesShellDelete,
		ActionDevicesUSBRead,
		ActionDevicesUSBWrite,
		ActionDevicesUSBDelete,
		ActionDevicesLogsWrite,
		ActionDevicesLogsDelete,
		ActionDevicesTelemetryWrite,
		ActionDevicesTelemetryDelete,
		ActionDevicesDiagnosticsWrite,
		ActionDevicesDiagnosticsDelete,
		ActionDevicesNotificationsWrite,
		ActionDevicesNotificationsDelete,
		ActionAlertsWrite,
		ActionAlertsDelete,
		ActionServiceAccountsWrite,
		ActionServiceAccountsDelete,
		ActionAnnotationsWrite,
		ActionAnnotationsDelete,
		ActionProvisioningRead,
		ActionProvisioningWrite,
		ActionProvisioningDelete,
		ActionUpdatesWrite,
		ActionUpdatesDelete,
		ActionMembersRead,
		ActionMembersWrite,
		ActionMembersDelete,
		ActionAuditRead,
		ActionSettingsWrite,
		ActionSettingsDelete,
	)

	switch roleName {
	case "viewer":
		return viewer
	case "operator":
		return append(copyPermissions(viewer), operator...)
	case "admin":
		return append(append(copyPermissions(viewer), operator...), admin...)
	case "super_admin":
		// The org owner holds every org action. Hosted app management and
		// deployment are deliberately not a separate grant: shell already gives
		// arbitrary device access.
		return append(append(copyPermissions(viewer), operator...), admin...)
	default:
		// Unknown role: fall back to viewer-only (fail to the least privilege).
		return viewer
	}
}

// grantsOf builds a permission set at each action's own wildcard scope. The
// scope comes from the resource table, so a grant can never be attached to the
// wrong resource prefix.
func grantsOf(actions ...Action) ScopedPermissions {
	out := make(ScopedPermissions, 0, len(actions))
	for _, action := range actions {
		out = append(out, ScopedPermission{
			Action: action,
			Scope:  WildcardScope(RequiredScope(action)),
		})
	}
	return out
}

func copyPermissions(in ScopedPermissions) ScopedPermissions {
	out := make(ScopedPermissions, len(in))
	copy(out, in)
	return out
}

// DefaultTagsForRole returns the capability tags a role holds by default. It is
// the tag-axis counterpart of DefaultScopesForRole: the scoped permissions answer
// "on which resource may this role act", the tags answer "does this role hold the
// capability an API requires". Both are consulted; neither implies the other.
//
// The role ladder is the same four roles, each a strict superset of the one
// below, so a viewer can never satisfy a requirement a user cannot.
//
// Fail-closed: an unknown role falls back to the viewer set, mirroring
// DefaultScopesForRole.
func DefaultTagsForRole(roleName string) TagSet {
	viewer := TagSet{
		DataPublic,
		OpRead,
		ProtectionNormal,
		VisibilityPublic,
	}

	user := append(append(TagSet{}, viewer...),
		DataApp,
		DataPrivate,
		VisibilityPrivate,
	)

	admin := append(append(TagSet{}, user...),
		OpWrite,
		ProtectionDangerous,
		ProtectionSignature,
		DataHardware,
		HwUsb,
		HwBluetooth,
	)

	// super_admin holds the same tags as admin. That is not an oversight: the tag
	// axis carries capability dimensions (data, op, protection, visibility,
	// hardware), and super_admin's extra authority is org-admin *actions*
	// (admin.lockout, admin.impersonate), which the scoped engine grants and this
	// axis does not model.

	switch roleName {
	case "viewer":
		return viewer
	case "operator":
		return user
	case "admin":
		return admin
	case "super_admin":
		return admin
	default:
		return viewer
	}
}
